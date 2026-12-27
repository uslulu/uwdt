package backend

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testServiceID(device, name string) (string, error) {
	if device != "en0" || name != "Wi-Fi" {
		return "", errors.New("unexpected service")
	}
	return "test-service-id", nil
}

func testJournal(t *testing.T, dir string) *dnsJournal {
	t.Helper()
	j, err := openDNSJournal(dir, testServiceID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { j.lock.Close() })
	return j
}

// Simulate abrupt process death after the DNS mutation. Only a fake command
// runner and files under the test directory are used, including in the child.
func TestDNSJournalKilledProcess(t *testing.T) {
	if os.Getenv("UWDT_JOURNAL_CHILD") == "yes" {
		dir := os.Getenv("UWDT_TEST_JOURNAL_DIR")
		j := testJournal(t, dir)
		f := &fakeDNSService{value: "192.0.2.3\n2001:db8::1"}
		d := dnsOverride{journal: j, command: f.command}
		if err := d.set(tunnelDNSDefault); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "simulated"), []byte(f.value), 0600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Second)
		return
	}
	dir := filepath.Join(t.TempDir(), "state")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDNSJournalKilledProcess$")
	cmd.Env = append(os.Environ(), "UWDT_JOURNAL_CHILD=yes", "UWDT_TEST_JOURNAL_DIR="+dir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var state []byte
	for len(state) == 0 {
		select {
		case err := <-done:
			t.Fatalf("child ended early: %v", err)
		case <-time.After(15 * time.Millisecond):
			state, _ = os.ReadFile(filepath.Join(dir, "simulated"))
		}
	}
	if string(state) != strings.Join(tunnelDNSDefault, "\n") {
		t.Fatal("snapshot not applied")
	}
	if second, err := openDNSJournal(dir, testServiceID); err == nil {
		second.lock.Close()
		t.Fatal("second helper acquired lock")
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-done
	j := testJournal(t, dir)
	f := &fakeDNSService{value: string(state)}
	for range 2 {
		if err := j.recover(f.command); err != nil {
			t.Fatal(err)
		}
	}
	if f.writes != 1 || f.value != "192.0.2.3\n2001:db8::1" {
		t.Fatal("restore failed", f)
	}
}

func TestDNSJournalOwnershipAndFailure(t *testing.T) {
	j := testJournal(t, filepath.Join(t.TempDir(), "state"))
	f := &fakeDNSService{value: noManualDNS}
	d := dnsOverride{journal: j, command: f.command}
	if err := d.set(tunnelDNSDefault); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(j.path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("journal permissions", err)
	}
	j.identify = func(string, string) (string, error) { return "replacement", nil }
	if j.recover(f.command) == nil || f.writes != 1 {
		t.Fatal("replaced service")
	}
	j.identify = testServiceID
	f.failRead = true
	if j.recover(f.command) == nil {
		t.Fatal("expected read failure")
	}
	f.failRead = false
	f.value = "192.0.2.12"
	if err := j.recover(f.command); err != nil || f.writes != 1 {
		t.Fatal("overwrote user changes", err)
	}
	if _, err := os.Stat(j.path); !os.IsNotExist(err) {
		t.Fatal("stale journal")
	}
}

func TestDNSJournalRejectsInvalidState(t *testing.T) {
	dir := t.TempDir()
	j := testJournal(t, filepath.Join(dir, "state"))
	f := &fakeDNSService{value: noManualDNS}
	for _, data := range []string{"{", "{}", strings.Repeat("x", maxDNSRecord+1)} {
		if err := os.WriteFile(j.path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if err := j.recover(f.command); err == nil {
			t.Fatal("accepted invalid record")
		}
	}
	if err := os.Remove(j.path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "missing"), j.path); err != nil {
		t.Fatal(err)
	}
	if j.recover(f.command) == nil {
		t.Fatal("accepted symlink")
	}
	j.lock.Close()
	d := dnsOverride{journal: j, command: f.command}
	if d.set(tunnelDNSDefault) == nil || f.writes != 0 {
		t.Fatal("write despite unsynced journal")
	}
}

func TestNetworkServiceIdentityReadOnly(t *testing.T) {
	d := dnsOverride{command: cmdOutputDarwin}
	dev := d.defaultIfaceDarwin()
	if !strings.HasPrefix(dev, "en") {
		t.Skip("no physical default")
	}
	svc, err := d.serviceForDevice(dev)
	if err != nil {
		t.Skip("no active service")
	}
	id, err := networkServiceID(dev, svc)
	if err != nil || id == "" {
		t.Fatal("service identity unavailable", err)
	}
	if _, err = networkServiceID("invalid-device", svc); err == nil {
		t.Fatal("accepted wrong device")
	}
}

func TestDNSDeferredRecoveryAndRename(t *testing.T) {
	j := testJournal(t, filepath.Join(t.TempDir(), "state"))
	f := &fakeDNSService{value: strings.Join(tunnelDNSDefault, "\n")}
	r := dnsRecord{Version: 1, ID: "test-service-id", Service: "Previous name", Device: "en0", Saved: nil, Applied: tunnelDNSDefault}
	if err := j.save(r); err != nil {
		t.Fatal(err)
	}
	j.identify = func(string, string) (string, error) { return "other-location", nil }
	notified := false
	if err := j.recoverAvailable(f.command, func() { notified = true }); err != nil || !notified {
		t.Fatal(err)
	}
	if j.save(r) == nil {
		t.Fatal("overwriting deferred snapshot")
	}
	j.identify = testServiceID
	if err := j.recover(f.command); err != nil || f.value != noManualDNS || f.writes != 1 {
		t.Fatal("old service was not restored", err)
	}
}

func TestDNSResumeAfterFailedVerification(t *testing.T) {
	f := &fakeDNSService{value: noManualDNS}
	d := dnsOverride{command: f.command}
	if err := d.set(tunnelDNSDefault); err != nil {
		t.Fatal(err)
	}
	f.failAfterWrite = true
	if d.restore() == nil || !d.active || f.value != noManualDNS {
		t.Fatal("expected uncertain result")
	}
	if err := d.set(tunnelDNSDefault); err != nil || f.writes != 3 {
		t.Fatal("false success on resume", err)
	}
	f.value = "192.0.2.4"
	if d.set(tunnelDNSDefault) == nil || f.writes != 3 {
		t.Fatal("replaced external change")
	}
}

func TestResumeTunnelRollback(t *testing.T) {
	for _, failRoutes := range []bool{false, true} {
		cause := errors.New("failed apply")
		cleanup := errors.New("failed rollback")
		active := false
		err := resumeTunnel(func(on bool) error {
			active = on
			if on && failRoutes {
				return cause
			}
			return nil
		}, func() error {
			if failRoutes {
				t.Fatal("changed DNS after route failure")
			}
			return cause
		}, func() error { return cleanup })
		if active || !errors.Is(err, cause) || !errors.Is(err, cleanup) {
			t.Fatal(err)
		}
	}
}

// Simulate the remaining lifetime of a child process after the helper's
// last fd closes. Only the test process runs, never networksetup.
func TestDNSJournalWriterOutlivesHelper(t *testing.T) {
	if os.Getenv("UWDT_TEST_WRITER") == "yes" {
		var buf [1]byte
		_, _ = os.Stdin.Read(buf[:])
		return
	}
	dir := filepath.Join(t.TempDir(), "state")
	j := testJournal(t, dir)
	other := exec.Command("/usr/sbin/networksetup", "-getdnsservers", "Wi-Fi")
	j.protectWriter(other)
	if len(other.ExtraFiles) != 0 {
		t.Fatal("passed lock to reader")
	}
	writer := exec.Command("/usr/sbin/networksetup", "-setdnsservers", "Wi-Fi", "empty")
	j.protectWriter(writer)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDNSJournalWriterOutlivesHelper$")
	child.Env = append(os.Environ(), "UWDT_TEST_WRITER=yes")
	child.ExtraFiles = writer.ExtraFiles
	pipe, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	if err := j.lock.Close(); err != nil {
		t.Fatal(err)
	}
	if raced, err := openDNSJournal(dir, testServiceID); err == nil {
		raced.lock.Close()
		t.Error("recovery raced surviving writer")
	}
	pipe.Close()
	if err := child.Wait(); err != nil {
		t.Fatal(err)
	}
	testJournal(t, dir)
}

func TestDNSJournalLocationChangeDuringRead(t *testing.T) {
	for _, onRestore := range []bool{false, true} {
		j := testJournal(t, filepath.Join(t.TempDir(), "state"))
		f := &fakeDNSService{value: noManualDNS}
		reads := 0
		d := dnsOverride{journal: j, command: func(name string, args ...string) (string, error) {
			if name == "networksetup" && args[0] == "-getdnsservers" {
				reads++
				if (!onRestore && reads == 2) || (onRestore && reads == 4) {
					j.identify = func(string, string) (string, error) { return "other-location", nil }
					if onRestore {
						f.value = "192.0.2.15"
					}
				}
			}
			return f.command(name, args...)
		}}
		err := d.set(tunnelDNSDefault)
		want := 0
		if onRestore {
			if err != nil {
				t.Fatal(err)
			}
			err = d.restore()
			want = 1
		}
		if err == nil || f.writes != want {
			t.Fatal("unverified service change", err, f.writes)
		}
		if _, err := os.Stat(j.path); err != nil {
			t.Fatal("lost recovery state", err)
		}
		j.identify = testServiceID
		if onRestore {
			f.value = strings.Join(tunnelDNSDefault, "\n")
		}
		if err := j.recover(f.command); err != nil || f.value != noManualDNS {
			t.Fatal("recovery failed", err)
		}
	}
}
