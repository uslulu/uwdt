package backend

import (
	"encoding/json"
	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRouteNotificationsClose(t *testing.T) {
	c, closeFD := routeNotifications()
	if c == nil {
		t.Skip("no access to PF_ROUTE")
	}
	done := make(chan struct{})
	go func() { closeFD(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("route monitor blocked shutdown")
	}
}

func TestRouteNotificationsFilter(t *testing.T) {
	if relevantPathEvent(nil) || relevantPathEvent([]byte{0, 0, unix.RTM_VERSION, unix.RTM_GET}) || !relevantPathEvent([]byte{0, 0, unix.RTM_VERSION, unix.RTM_NEWADDR}) {
		t.Fatal("event filter")
	}
	for _, tc := range []struct {
		ip   [4]byte
		pid  int
		want bool
	}{
		{[4]byte{}, 0, true}, {[4]byte{8, 8, 4, 4}, 0, true}, {[4]byte{192, 0, 2, 1}, 0, false}, {[4]byte{}, os.Getpid(), false},
	} {
		m := route.RouteMessage{Version: unix.RTM_VERSION, Type: unix.RTM_CHANGE, Flags: unix.RTF_HOST | unix.RTF_UP, ID: uintptr(tc.pid), Addrs: []route.Addr{&route.Inet4Addr{IP: tc.ip}}}
		data, err := m.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		if relevantPathEvent(data) != tc.want {
			t.Fatal(tc)
		}
	}
}

func TestDNSFollowInterface(t *testing.T) {
	first := &fakeDNSService{value: noManualDNS}
	second := &fakeDNSService{value: "192.0.2.10"}
	dev := "en0"
	command := func(name string, args ...string) (string, error) {
		if name == "route" {
			return "interface: " + dev, nil
		}
		if name == "networksetup" {
			if args[0] == "-listnetworkserviceorder" {
				return "(1) Wi-Fi\n(Hardware Port: Wi-Fi, Device: en0)\n(2) LAN\n(Hardware Port: Ethernet, Device: en1)", nil
			}
			if args[1] == "LAN" {
				args[1] = "Wi-Fi"
				return second.command(name, args...)
			}
		}
		return first.command(name, args...)
	}
	d := dnsOverride{command: command}
	apply := func() error { return d.set(tunnelDNSDefault) }
	own := func(string) bool { return true }
	if err := apply(); err != nil {
		t.Fatal(err)
	}
	if d.follow("en1", tunnelDNSDefault, own, apply) == nil || first.writes != 1 {
		t.Fatal("acted on stale notification")
	}
	dev = "en1"
	if err := d.follow(dev, tunnelDNSDefault, own, apply); err != nil {
		t.Fatal(err)
	}
	if first.value != noManualDNS || second.value != strings.Join(tunnelDNSDefault, "\n") {
		t.Fatal("migration failed")
	}
	if err := d.follow(dev, tunnelDNSDefault, func(string) bool { return false }, apply); err == nil {
		t.Fatal("missed resolver route takeover")
	}
	second.value = "192.0.2.12"
	if d.follow(dev, tunnelDNSDefault, own, apply) == nil || second.writes != 1 {
		t.Fatal("overrode user DNS")
	}
	if err := d.restore(); err != nil || second.value != "192.0.2.12" {
		t.Fatal("overrode external owner")
	}
}

func TestDNSRaceBeforeWrite(t *testing.T) {
	f := &fakeDNSService{value: "192.0.2.1"}
	reads := 0
	d := dnsOverride{command: func(name string, args ...string) (string, error) {
		if name == "networksetup" && args[0] == "-getdnsservers" {
			reads++
			if reads == 2 {
				f.value = "192.0.2.12"
			}
		}
		return f.command(name, args...)
	}}
	if err := d.set(tunnelDNSDefault); err == nil || f.writes != 0 || d.active {
		t.Fatal("replaced concurrent settings", err)
	}
}

func TestDNSStatusWarning(t *testing.T) {
	a, b := unixConnPair(t)
	w := &WG{darwinSession: 3, helperConn: a}
	go func() {
		r := helperScanner(b)
		for _, msg := range []string{"route changed", ""} {
			if !r.Scan() {
				return
			}
			var req helperRequest
			if json.Unmarshal(r.Bytes(), &req) != nil || req.Op != "health" {
				return
			}
			if writeHelperFrame(b, wgHelperMsg{ID: req.ID, Error: msg}) != nil {
				return
			}
		}
	}()
	w.pollDNSStatus(2)
	if w.dnsWarning != "" {
		t.Fatal("old session")
	}
	w.pollDNSStatus(3)
	if w.dnsWarning == "" {
		t.Fatal("lost DNS error")
	}
	w.pollDNSStatus(3)
	if w.dnsWarning != "" {
		t.Fatal("stale DNS error")
	}
}

func TestDNSFollowWakeAndFailedMigration(t *testing.T) {
	for _, changed := range []bool{false, true} {
		f := &fakeDNSService{value: noManualDNS}
		dev := "en0"
		d := dnsOverride{command: func(name string, args ...string) (string, error) {
			if name == "route" {
				return "interface: " + dev, nil
			}
			return f.command(name, args...)
		}}
		apply := func() error { return d.set(tunnelDNSDefault) }
		via := func(string) bool { return true }
		if err := apply(); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"", "utun9", "bridge0"} {
			dev = path
			if d.follow(dev, tunnelDNSDefault, via, apply) == nil || f.writes != 1 || !d.active {
				t.Fatal("unconfirmed path changed DNS", path)
			}
		}
		dev = "en1" // missing Ethernet service
		if d.follow(dev, tunnelDNSDefault, via, apply) == nil || f.value != noManualDNS || f.writes != 2 {
			t.Fatal("migration should fail after rollback")
		}
		dev = "en0"
		if changed {
			f.value = "192.0.2.10"
		}
		err := d.follow(dev, tunnelDNSDefault, via, apply)
		if changed {
			if err == nil || f.writes != 2 || apply() == nil || f.writes != 2 {
				t.Fatal("overrode user DNS on return")
			}
		} else if err != nil || f.writes != 3 || !d.active {
			t.Fatal("did not resume DNS", err)
		}
	}
}

func TestDNSFollowPathChangesInsideApply(t *testing.T) {
	f := &fakeDNSService{value: noManualDNS}
	dev := "en0"
	d := dnsOverride{command: func(name string, args ...string) (string, error) {
		if name == "route" {
			return "interface: " + dev, nil
		}
		return f.command(name, args...)
	}}
	if err := d.set(tunnelDNSDefault); err != nil {
		t.Fatal(err)
	}
	dev = "en1"
	err := d.follow(dev, tunnelDNSDefault, func(string) bool { return true }, func() error {
		dev = "en0"
		return d.set(tunnelDNSDefault)
	})
	if err == nil || f.value != noManualDNS || f.writes != 2 {
		t.Fatal("applied DNS after unexpected path change", err)
	}
	if err := d.set(tunnelDNSDefault); err != nil {
		t.Fatal(err)
	}
}
