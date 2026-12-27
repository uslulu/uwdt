package backend

import (
	"fmt"
	"testing"
)

func BenchmarkRouteWatchMissingHosts(b *testing.B) {
	rows := map[string]rtEntry{"0.0.0.0/1": {iface: "utun-test"}}
	hosts := map[string]int{}
	for i := range 256 {
		hosts[fmt.Sprintf("10.0.0.%d/32", i)] = 0
	}
	g := &helperGuard{tunName: "utun-test", gw: "192.0.2.1", iface: "en0", rt: &mockRoutes{}, ours: map[string]rtEntry{}, foreign: hosts, table: func() (map[string]rtEntry, error) { return rows, nil }}
	for b.Loop() {
		g.check(g.gw, g.iface)
	}
}

func TestGatewayObservationRequiresConsecutivePath(t *testing.T) {
	g := helperGuard{gw: "192.0.2.1", iface: "en0"}
	if !g.stableGateway(g.gw, g.iface) {
		t.Fatal("existing gateway rejected")
	}
	for _, p := range []rtEntry{{g.gw, "en1"}, {g.gw, "en2"}, {}, {g.gw, "en2"}, {"192.0.2.2", "en2"}} {
		if g.stableGateway(p.gw, p.iface) {
			t.Fatal("accepted transient change", p)
		}
	}
	if !g.stableGateway("192.0.2.2", "en2") {
		t.Fatal("stable path rejected")
	}
}

func TestNetworkCommandAllowlist(t *testing.T) {
	if _, err := cmdOutputDarwin("echo", "unexpected"); err == nil {
		t.Fatal("unknown command was executed")
	}
}

func TestFullTunnelDNSRouteOwnership(t *testing.T) {
	f := &fakeDNSService{value: noManualDNS}
	d := dnsOverride{command: f.command}
	g := helperGuard{gw: "192.0.2.1", iface: "en0", tunName: "utun7", foreign: map[string]int{"1.0.0.1/32": 1}}
	if err := g.setDNS(&d, tunnelDNSDefault, func(ip string) string {
		if ip == "8.8.4.4" {
			return "en0"
		}
		return g.tunName
	}); err == nil || f.writes != 0 {
		t.Fatal("DNS set despite a bypass route")
	}
	if err := g.setDNS(&d, tunnelDNSDefault, func(string) string { return g.tunName }); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"1.0.0.0/8", "8.8.4.4/32"} {
		if err := g.apply("add", c); err == nil {
			t.Fatal("accepted bypass", c)
		}
	}
	g.learnForeign(map[string]rtEntry{"8.8.4.4/32": {gw: g.gw, iface: g.iface}})
	if len(g.foreign) != 0 {
		t.Fatal("route watcher could restore DNS bypass", g.foreign)
	}
}

func TestDNSExclusionPreflight(t *testing.T) {
	f := &fakeDNSService{value: noManualDNS}
	d := dnsOverride{command: f.command}
	g := helperGuard{tunName: "utun7", ours: map[string]rtEntry{"8.0.0.0/8": {iface: "en0"}}}
	batch := []string{"192.0.2.0/24", "8.0.0.0/8"}
	if err := g.validateDNSExclusions(batch); err != nil {
		t.Fatal("split tunnel impacted", err)
	}
	own := func(string) string { return g.tunName }
	if err := g.setDNS(&d, tunnelDNSDefault, own); err == nil || f.writes != 0 {
		t.Fatal("watcher could restore overlapping route")
	}
	delete(g.ours, "8.0.0.0/8")
	if err := g.setDNS(&d, tunnelDNSDefault, own); err != nil {
		t.Fatal(err)
	}
	if err := g.validateDNSExclusions(batch); err == nil {
		t.Fatal("overlapping batch accepted")
	}
	if err := g.validateDNSExclusions([]string{"8.8.8.0/24", "1.1.1.0/24"}); err != nil {
		t.Fatal(err)
	}
}
