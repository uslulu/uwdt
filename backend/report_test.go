package backend

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateSupportReport(t *testing.T) {
	s := NewTestStore(t)
	a := App{store: s, bridge: NewBridge(context.Background(), s, nil)}
	secret := "SECRET"
	wg.setRuleStatus("Ошибка применения: DNS SECRET")
	t.Cleanup(func() { wg.setRuleStatus("") })
	if err := s.SaveSettings(AppSettings{ObfsAccepted: true, ObfsMode: secret}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"1", "2", "3", "4"} {
		path := filepath.Join(s.baseDir, "logs", name+secret+".log")
		if err := os.WriteFile(path, []byte("permission denied"+strings.Repeat("x", diagnosticTail)+"\n[XRAY] DNS https://example.invalid/?access_token=SECRET\nPrivateKey = SECRET\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for n, report := range map[int]string{1: a.GenerateReport(), 3: a.supportReport(3)} {
		for _, bad := range []string{secret, s.baseDir, "example.invalid", "PrivateKey", "Отказ в доступе"} {
			if strings.Contains(report, bad) {
				t.Fatal("private or out-of-range data")
			}
		}
		if !strings.Contains(report, "ошибка DNS") || strings.Count(report, "DNS: 1") != n || strings.Count(report, "Xray: 1") != n {
			t.Fatal(report)
		}
	}
}

func TestLargeAllowedIPsPreserveFollowingFields(t *testing.T) {
	conf := "[Interface]\r\nAddress=10.0.0.1/32\r\n[Peer]\r\nAllowedIPs=" + strings.Repeat("192.0.2.0/24,", 7000) + "198.51.100.1/32\r\nPersistentKeepalive=25"
	_, _, ips, body := parseWGConfig(conf)
	if len(ips) != 7001 || ips[7000] != "198.51.100.1/32" || strings.Contains(body, "\r") || !strings.HasSuffix(body, "PersistentKeepalive=25\n") {
		t.Fatal("truncated or malformed config")
	}
}
