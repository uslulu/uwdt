package backend

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const noManualDNS = "There aren't any DNS Servers set on Wi-Fi."

type fakeDNSService struct {
	value                            string
	writes                           int
	failRead, failAfterWrite, ignore bool
}

func (f *fakeDNSService) command(name string, args ...string) (string, error) {
	switch name {
	case "route":
		return "interface: en0", nil
	case "killall", "dscacheutil":
		return "", nil
	case "networksetup":
		switch args[0] {
		case "-listnetworkserviceorder":
			return "(*) Disabled\n(Hardware Port: Wi-Fi, Device: en0)\n(1) Wi-Fi\n(Hardware Port: Wi-Fi, Device: en0)", nil
		case "-getdnsservers":
			if args[1] != "Wi-Fi" {
				panic("wrong service")
			}
			if f.failRead {
				return "", context.DeadlineExceeded
			}
			return f.value, nil
		case "-setdnsservers":
			if args[1] != "Wi-Fi" {
				panic("wrong service")
			}
			f.writes++
			if f.ignore {
				return "", nil
			}
			f.value = strings.Join(args[2:], "\n")
			if f.value == "empty" {
				f.value = noManualDNS
			}
			if f.failAfterWrite {
				f.failAfterWrite = false
				return "", context.DeadlineExceeded
			}
			return "", nil
		}
	}
	panic(name)
}

func TestDNSOverrideRollback(t *testing.T) {
	for _, initial := range []string{noManualDNS, "192.0.2.1\n2001:db8::1", "fe80::1%en0"} {
		f := &fakeDNSService{value: initial}
		d := dnsOverride{command: f.command}
		for range 2 {
			if err := d.set(tunnelDNSDefault); err != nil {
				t.Fatal(err)
			}
		}
		if f.writes != 1 || !d.active {
			t.Fatal(f)
		}
		f.failRead = true
		if !errors.Is(d.restore(), context.DeadlineExceeded) || !d.active || f.writes != 1 {
			t.Fatal("failed read discarded DNS snapshot")
		}
		f.failRead = false
		for range 2 {
			if err := d.restore(); err != nil {
				t.Fatal(err)
			}
		}
		if f.writes != 2 || f.value != initial || d.active {
			t.Fatal(f)
		}
	}
}

func TestDNSOverrideSnapshotSafety(t *testing.T) {
	for _, out := range []string{"", "networksetup failed", "192.0.2.7\ntruncated", "There aren't any DNS Servers set on Ethernet."} {
		f := &fakeDNSService{value: out}
		d := dnsOverride{command: f.command}
		if err := d.set(tunnelDNSDefault); err == nil || f.writes != 0 {
			t.Fatal(out, f)
		}
	}
	f := &fakeDNSService{value: noManualDNS}
	d := dnsOverride{command: f.command}
	for _, bad := range [][]string{nil, {"empty"}, {"192.0.2.1", "invalid"}} {
		if err := d.set(bad); err == nil || f.writes != 0 {
			t.Fatal(bad)
		}
	}
	if err := d.set(tunnelDNSDefault); err != nil {
		t.Fatal(err)
	}
	f.value = "192.0.2.9"
	if err := d.restore(); err != nil || f.writes != 1 || d.active {
		t.Fatal("overwrote user changes", err)
	}
}

func TestDNSOverrideFailedWrite(t *testing.T) {
	f := &fakeDNSService{value: noManualDNS, failAfterWrite: true}
	d := dnsOverride{command: f.command}
	if err := d.set(tunnelDNSDefault); !errors.Is(err, context.DeadlineExceeded) || f.writes != 2 || d.active || f.value != noManualDNS {
		t.Fatal(err, f)
	}
	f.ignore = true
	if err := d.set(tunnelDNSDefault); err == nil || d.active {
		t.Fatal("silent write failure reported success")
	}
}
