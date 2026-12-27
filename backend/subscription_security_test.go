package backend

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSubscriptionLimitsAndPrivacy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/large":
			w.Write([]byte("vless://11111111-2222-3333-4444-555555555555@192.0.2.1:443\n" + strings.Repeat(" ", 4<<20)))
		default:
			http.Redirect(w, r, "/SECRET", http.StatusFound)
		}
	}))
	defer srv.Close()
	if sub, err := FetchSubscription(srv.URL + "/large"); err == nil || sub != nil {
		t.Fatal("partial subscription accepted")
	}
	if _, err := FetchSubscription(srv.URL + "/SECRET"); err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatal("redirect error leaked URL")
	}
	a, _ := http.NewRequest("GET", "https://example.invalid/SECRET", nil)
	b, _ := http.NewRequest("GET", "http://example.invalid/", nil)
	if subscriptionRedirect(b, []*http.Request{a}) == nil {
		t.Fatal("accepted downgrade")
	}
	b.URL.Scheme = "https"
	b.Header.Set("Referer", a.URL.String())
	if subscriptionRedirect(b, []*http.Request{a}) != nil || b.Referer() != "" {
		t.Fatal("leaked original URL")
	}
}
func TestStoreSkipsProfileSymlink(t *testing.T) {
	s := NewTestStore(t)
	path := filepath.Join(t.TempDir(), "unrelated")
	if err := os.WriteFile(path, []byte("not json"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, filepath.Join(s.baseDir, "servers", "link.json")); err != nil {
		t.Skip(err)
	}
	if paths, err := s.profiles(); err != nil || len(paths) != 0 {
		t.Fatal("followed link", err)
	}
}
