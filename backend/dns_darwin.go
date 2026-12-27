package backend

// DNS через туннель на macOS в полнотуннельных режимах WireGuard и Xray. Иначе адреса сайтов мак
// спрашивает у роутера, то есть у провайдера, а тот подменяет ответы для
// заблокированных доменов. Пока туннель поднят, root-помощник ставит основной
// сети DNS туннеля (как «networksetup -setdnsservers») и возвращает прежний
// при отключении — и при падении приложения, когда рвётся связь с помощником.

import (
	"bufio"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// dnsOverride — подменённый DNS сетевой службы (helper, root).
type dnsOverride struct {
	journal        *dnsJournal
	device, id     string
	expectedDevice string // physical path confirmed by the route watcher during migration
	service        string
	applied        []string
	saved          []string // прежние серверы; пусто — DNS выдавал DHCP
	active         bool
	restored       bool // last rollback confirmed the original settings
	command        func(string, ...string) (string, error)
}

var serviceDeviceRe = regexp.MustCompile(`^\(Hardware Port: .*, Device: (\S+)\)$`)

// serviceForDevice — имя сетевой службы («Wi-Fi») по устройству («en0»).
func (d *dnsOverride) serviceForDevice(dev string) (string, error) {
	out, err := d.command("networksetup", "-listnetworkserviceorder")
	if err != nil {
		return "", err
	}
	return parseServiceForDevice(out, dev)
}

func parseServiceForDevice(out, dev string) (string, error) {
	var name string
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "(") && !strings.HasPrefix(line, "(Hardware Port:") {
			if i := strings.Index(line, ") "); i > 0 {
				name = ""
				if line[:i] != "(*" && !strings.HasPrefix(line[i+2:], "*") {
					name = line[i+2:]
				}
			}
			continue
		}
		if m := serviceDeviceRe.FindStringSubmatch(line); m != nil && m[1] == dev && name != "" {
			return name, nil
		}
	}
	return "", fmt.Errorf("нет сетевой службы для %s", dev)
}

// A diagnostic from networksetup must never be treated as DHCP. Losing a
// single address in the snapshot would also make rollback destructive.
func (d *dnsOverride) read(service string) ([]string, error) {
	out, err := d.command("networksetup", "-getdnsservers", service)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(out) == "There aren't any DNS Servers set on "+service+"." {
		return nil, nil
	}
	return validatedDNS(strings.Fields(out))
}

func validatedDNS(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("пустой ответ DNS")
	}
	servers := make([]string, len(values))
	for i, value := range values {
		addr, err := netip.ParseAddr(value)
		if err != nil {
			return nil, fmt.Errorf("не удалось распознать адрес DNS")
		}
		servers[i] = addr.String()
	}
	return servers, nil
}

func (d *dnsOverride) set(servers []string) error {
	if d.command == nil {
		d.command = cmdOutputDarwin
	}
	servers, err := validatedDNS(servers)
	if err != nil {
		return err
	}
	dev := d.defaultIfaceDarwin()
	if d.expectedDevice != "" && d.expectedDevice != dev {
		return errors.New("основной интерфейс изменился во время переноса DNS")
	}
	if !strings.HasPrefix(dev, "en") {
		return fmt.Errorf("основная сеть %q — не физическая, DNS не трогаю", dev)
	}
	svc, err := d.serviceForDevice(dev)
	if err != nil {
		return err
	}
	var id string
	if d.journal != nil {
		id, err = d.journal.identify(dev, svc)
		if err != nil {
			return err
		}
	}
	if d.active {
		if d.service != svc || d.id != id || d.device != dev || !slices.Equal(d.applied, servers) {
			return errors.New("прежняя подмена DNS ещё активна")
		}
		current, err := d.read(svc)
		if err != nil {
			return err
		}
		if slices.Equal(current, d.applied) {
			return nil
		}
		if !slices.Equal(current, d.saved) {
			return errors.New("DNS изменён другой службой")
		}
		if err := d.restore(); err != nil {
			return err
		}
	}
	saved, err := d.read(svc)
	if err != nil {
		return err
	}
	if slices.Equal(saved, servers) {
		d.device, d.service, d.id, d.applied = dev, svc, id, servers
		d.restored = false
		return nil
	}
	if d.device == dev && (!d.restored || d.id != id || !slices.Equal(saved, d.saved)) {
		return errors.New("DNS или служба изменились после приостановки")
	}
	// A timeout may happen after networksetup changed the service. Retain
	// the snapshot until restore confirms ownership or observes a new owner.
	if d.journal != nil {
		if err := d.journal.save(dnsRecord{Version: 1, ID: id, Device: dev, Service: svc, Saved: saved, Applied: servers}); err != nil {
			return fmt.Errorf("не удалось сохранить исходный DNS: %w", err)
		}
	}
	d.device, d.id = dev, id
	d.restored = false
	d.service, d.saved, d.applied, d.active = svc, saved, servers, true
	if err := d.write(servers, saved); err != nil {
		return errors.Join(err, d.restore())
	}
	return nil
}

func (d *dnsOverride) write(servers, expected []string) error {
	if err := d.confirmService(); err != nil {
		return err
	}
	before, err := d.read(d.service)
	if err != nil {
		return err
	}
	if !slices.Equal(before, expected) {
		return errors.New("DNS изменился перед записью")
	}
	if slices.Equal(servers, d.applied) && d.defaultIfaceDarwin() != d.device {
		return errors.New("основной интерфейс изменился перед записью DNS")
	}
	if err := d.confirmService(); err != nil {
		return err
	}
	args := []string{"-setdnsservers", d.service}
	if len(servers) == 0 {
		args = append(args, "empty")
	} else {
		args = append(args, servers...)
	}
	if _, err := d.command("networksetup", args...); err != nil {
		return err
	}
	current, err := d.read(d.service)
	if err != nil {
		return err
	}
	if err := d.confirmService(); err != nil {
		return err
	}
	if !slices.Equal(current, servers) {
		return fmt.Errorf("система не подтвердила изменение DNS")
	}
	_, _ = d.command("dscacheutil", "-flushcache")
	_, _ = d.command("killall", "-HUP", "mDNSResponder")
	return nil
}

func (d *dnsOverride) confirmService() error {
	if d.journal == nil {
		return nil
	}
	id, err := d.journal.identify(d.device, d.service)
	if err != nil {
		return err
	}
	if id != d.id {
		return errors.New("идентификатор службы изменился, DNS оставлен без изменений")
	}
	return nil
}

func (d *dnsOverride) restore() error {
	if !d.active {
		return nil
	}
	if err := d.confirmService(); err != nil {
		return err
	}
	current, err := d.read(d.service)
	if err != nil {
		return err
	}
	if slices.Equal(current, d.applied) {
		if err := d.write(d.saved, d.applied); err != nil {
			return err
		}
		current = d.saved
	}
	// A location switch during read must not discard the old service's journal.
	if err := d.confirmService(); err != nil {
		return err
	}
	if d.journal != nil {
		if err := d.journal.clear(); err != nil {
			return err
		}
	}
	d.active = false
	d.restored = slices.Equal(current, d.saved)
	return nil
}

// defaultIfaceDarwin — интерфейс маршрута по умолчанию (en0, utun3…).
func (d *dnsOverride) defaultIfaceDarwin() string {
	out, err := d.command("route", "-n", "get", "default")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "interface:"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func resumeTunnel(toggle func(bool) error, applyDNS, restoreDNS func() error) error {
	err := toggle(true)
	if err == nil {
		err = applyDNS()
	}
	if err == nil {
		return nil
	}
	return errors.Join(err, toggle(false), restoreDNS())
}

// Only the IPC owner runs this method. A queued path change may already be
// stale. Never act on it without checking the current physical default.
func (d *dnsOverride) follow(device string, servers []string, viaTunnel func(string) bool, apply func() error) error {
	if !strings.HasPrefix(device, "en") || d.defaultIfaceDarwin() != device {
		return errors.New("основной интерфейс изменился")
	}
	d.expectedDevice = device
	defer func() { d.expectedDevice = "" }()
	if d.device == device {
		if err := d.confirmService(); err != nil {
			return err
		}
		current, err := d.read(d.service)
		if err != nil {
			return err
		}
		if d.restored && slices.Equal(current, d.saved) {
			// A failed migration can leave us on a service we restored earlier.
			// Retry only while the saved state and service ID still match.
			return apply()
		}
		if !slices.Equal(current, servers) {
			return errors.New("DNS изменён другой службой")
		}
		for _, ip := range servers {
			if !viaTunnel(ip) {
				return errors.New("маршрут DNS изменился")
			}
		}
		return nil
	}
	if err := d.restore(); err != nil {
		return err
	}
	if d.defaultIfaceDarwin() != device {
		return errors.New("основной интерфейс изменился при восстановлении DNS")
	}
	return apply()
}
