package backend

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Only the elevated helper opens this directory. No path is supplied by IPC.
const dnsStateDir = "/private/var/db/com.wails.pwdtt.network"
const maxDNSRecord = 32 << 10

type dnsRecord struct {
	Version             int
	Device, Service, ID string
	Saved, Applied      []string
}

type dnsJournal struct {
	lock     *os.File
	path     string
	identify func(string, string) (string, error)
}

func openDNSJournal(dir string, identify func(string, string) (string, error)) (*dnsJournal, error) {
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	lock := os.NewFile(uintptr(fd), dir)
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil || stat.Uid != uint32(os.Geteuid()) || stat.Mode&0777 != 0700 {
		lock.Close()
		return nil, errors.New("небезопасный каталог восстановления DNS")
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("не удалось заблокировать настройки сети, проверьте вторую копию UWDT: %w", err)
	}
	return &dnsJournal{lock: lock, path: filepath.Join(dir, "dns.json"), identify: identify}, nil
}

func (r dnsRecord) validate() error {
	if r.Version != 1 || r.ID == "" || !strings.HasPrefix(r.Device, "en") || r.Service == "" || strings.HasPrefix(r.Service, "-") || strings.ContainsAny(r.Service+r.Device+r.ID, "\x00\r\n") {
		return errors.New("повреждена запись восстановления DNS")
	}
	if len(r.Saved) > 0 {
		if _, err := validatedDNS(r.Saved); err != nil {
			return err
		}
	}
	_, err := validatedDNS(r.Applied)
	return err
}

func (j *dnsJournal) deferredPath(id string) string {
	return filepath.Join(filepath.Dir(j.path), fmt.Sprintf("pending-%x.json", sha256.Sum256([]byte(id))))
}

func (j *dnsJournal) save(r dnsRecord) error {
	if _, err := os.Lstat(j.deferredPath(r.ID)); !os.IsNotExist(err) {
		return errors.New("не завершено восстановление DNS для этой службы")
	}
	if err := r.validate(); err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if len(data) > maxDNSRecord {
		return errors.New("слишком большая запись восстановления DNS")
	}
	tmp, err := os.CreateTemp(filepath.Dir(j.path), ".dns-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(tmp.Name(), j.path); err != nil {
		return err
	}
	return j.lock.Sync()
}

func (j *dnsJournal) clear() error {
	if err := os.Remove(j.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return j.lock.Sync()
}

var errDNSDeferred = errors.New("служба с сохранённым DNS недоступна в текущем размещении сети")

func (j *dnsJournal) recover(command func(string, ...string) (string, error)) error {
	return j.recoverAvailable(command, nil)
}

// Retain snapshots from other network locations. Never overwrite them when
// a different service needs its own snapshot.
func (j *dnsJournal) recoverAvailable(command func(string, ...string) (string, error), notify func()) error {
	entries, err := os.ReadDir(filepath.Dir(j.path))
	if err != nil {
		return err
	}
	var deferred bool
	paths := []string{j.path}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "pending-") && strings.HasSuffix(entry.Name(), ".json") {
			paths = append(paths, filepath.Join(filepath.Dir(j.path), entry.Name()))
		}
	}
	for _, path := range paths {
		item := *j
		item.path = path
		if err := item.recoverOne(command); errors.Is(err, errDNSDeferred) {
			deferred = true
		} else if err != nil {
			return err
		}
	}
	if deferred {
		if notify == nil {
			return errDNSDeferred
		}
		notify()
	}
	return nil
}

func (j *dnsJournal) recoverOne(command func(string, ...string) (string, error)) error {
	fd, err := unix.Open(j.path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), j.path)
	defer f.Close()
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil || stat.Uid != uint32(os.Geteuid()) || stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Mode&0077 != 0 || stat.Nlink != 1 {
		return errors.New("небезопасный файл восстановления DNS")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxDNSRecord+1))
	if err != nil {
		return err
	}
	// Require an explicit saved list (null means DHCP), never infer it from
	// a missing field. The helper is the sole writer of this canonical format.
	var r dnsRecord
	if len(data) > maxDNSRecord || json.Unmarshal(data, &r) != nil {
		return errors.New("не удалось прочитать журнал DNS")
	}
	if err = r.validate(); err != nil {
		return err
	}
	canonical, _ := json.Marshal(r)
	if !bytes.Equal(data, canonical) {
		return errors.New("неполная запись восстановления DNS")
	}
	d := dnsOverride{journal: j, command: command, active: true, device: r.Device, service: r.Service, id: r.ID, saved: r.Saved, applied: r.Applied}
	if err := d.confirmService(); err != nil {
		// A rename is safe only when the stable service ID still matches.
		name, lookup := d.serviceForDevice(d.device)
		d.service = name
		if lookup != nil || d.confirmService() != nil {
			target := j.deferredPath(r.ID)
			if target != j.path {
				if _, err := os.Lstat(target); !os.IsNotExist(err) {
					return errors.New("конфликт записей DNS")
				}
				if err := os.Rename(j.path, target); err != nil {
					return err
				}
				if err := j.lock.Sync(); err != nil {
					return err
				}
			}
			return errDNSDeferred
		}
	}
	return d.restore()
}

// RecoverDNSDarwin is an explicit offline repair path if stale DNS prevents
// resolving a VPN endpoint. It never starts a tunnel or requests elevation.
func RecoverDNSDarwin() error {
	if os.Geteuid() != 0 {
		return errors.New("для восстановления DNS требуются права администратора")
	}
	j, err := openDNSJournal(dnsStateDir, networkServiceID)
	if err != nil {
		return err
	}
	defer j.lock.Close()
	return j.recover(j.command)
}
