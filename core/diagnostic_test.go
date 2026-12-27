package core

import (
	"context"
	"errors"
	"log"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"time"
)

type privateStringer struct{}

func (privateStringer) String() string { panic("should never be formatted") }
func TestPrivateDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{syscall.ENETUNREACH, "network is unreachable"},
		{context.DeadlineExceeded, "timeout"},
		{errors.New("SECRET\n[WG] forged line"), "ошибка операции"},
	} {
		err := &url.Error{Op: "POST", URL: "https://example.invalid/?access_token=SECRET", Err: tc.err}
		got := formatDiagnostic("worker %d %v %v %s %v %v %s", 4, err, privateStringer{}, "SECRET", []string{"SECRET"}, time.Second, SessionErrorNetwork)
		if !strings.Contains(got, "worker 4 "+tc.want) || !strings.HasSuffix(got, "1s NETWORK") || strings.Contains(got, "SECRET") || strings.Contains(got, "PANIC") {
			t.Fatal(got)
		}
	}
}
func TestCoreLogIsolation(t *testing.T) {
	old, flags := log.Writer(), log.Flags()
	c := New(Config{})
	if _, err := c.Start(); err == nil {
		t.Fatal("empty config started")
	}
	if log.Writer() != old || log.Flags() != flags {
		t.Fatal("host logger changed")
	}
	setActiveCore(c)
	defer releaseActiveCore(c)
	diagnosticf("[ДИСП] Воркер #%d зарегистрирован (всего: %d)", 3, 5)
	select {
	case ev := <-c.events:
		if ev.Type != EventLog || !strings.Contains(ev.Message, "зарегистрирован (всего: 5)") {
			t.Fatal(ev)
		}
	default:
		t.Fatal("no event")
	}
}
