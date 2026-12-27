package backend

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// A third engine with no VK credentials, captcha, DNS or system tunnel.
type testEngine struct {
	startErr      error
	starts, stops atomic.Int32
	exited        chan struct{}
	finish        chan struct{}
}

func (e *testEngine) start(*Bridge) error {
	e.starts.Add(1)
	return e.startErr
}
func (e *testEngine) run(ctx context.Context, _ *Bridge, _ uint64) error {
	defer close(e.exited)
	select {
	case <-ctx.Done():
	case <-e.finish:
	}
	return nil
}
func (e *testEngine) stop() { e.stops.Add(1) }

func TestEngineLifecycle(t *testing.T) {
	var disconnected atomic.Int32
	b := NewBridge(context.Background(), NewTestStore(t), func(event string, args ...any) {
		if event == "state_changed" && args[0] == "disconnected" {
			disconnected.Add(1)
		}
	})
	t.Cleanup(func() { b.Disconnect() })
	fail := &testEngine{startErr: errors.New("startup failed")}
	if err := b.connectEngine(fail); !errors.Is(err, fail.startErr) || b.IsRunning() {
		t.Fatal("failed startup left a session", err)
	}
	e := &testEngine{exited: make(chan struct{})}
	if err := b.connectEngine(e); err != nil {
		t.Fatal(err)
	}
	b.SendCaptchaResult("ignored")
	if err := b.connectEngine(fail); err == nil || fail.starts.Load() != 1 {
		t.Fatal("second engine started")
	}
	if err := b.Connect(ConnectParams{}); err == nil || err.Error() != "already running" {
		t.Fatal(err)
	}
	if err := b.ConnectXray("vless://11111111-2222-3333-4444-555555555555@192.0.2.1:443", "test"); err == nil || err.Error() != "already running" {
		t.Fatal(err)
	}
	for range 2 {
		if err := b.Disconnect(); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-e.exited:
	default:
		t.Fatal("Disconnect returned before run exited")
	}
	if b.IsRunning() || e.stops.Load() != 1 || disconnected.Load() != 1 {
		t.Fatal("incorrect shutdown")
	}
}

func TestEngineNaturalExitAndStaleCompletion(t *testing.T) {
	b := NewBridge(context.Background(), NewTestStore(t), func(string, ...any) {})
	t.Cleanup(func() { b.Disconnect() })
	e := &testEngine{exited: make(chan struct{}), finish: make(chan struct{})}
	if err := b.connectEngine(e); err != nil {
		t.Fatal(err)
	}
	old := b.session
	close(e.finish)
	select {
	case <-b.sessionWorkDone:
	case <-time.After(3 * time.Second):
		t.Fatal("session did not finish")
	}
	if b.IsRunning() || b.engine != nil || b.logFile != nil {
		t.Fatal("leaked session")
	}
	next := &testEngine{exited: make(chan struct{})}
	if err := b.connectEngine(next); err != nil {
		t.Fatal(err)
	}
	b.finishSession(old)
	if !b.IsRunning() || b.engine != next {
		t.Fatal("old session cleared new engine")
	}
}

func TestConcurrentDisconnectCleanupFailure(t *testing.T) {
	var calls, events atomic.Int32
	fault := errors.New("simulated cleanup failure")
	b := NewBridge(context.Background(), NewTestStore(t), func(name string, args ...any) {
		if name == "state_changed" && args[0] == "disconnected" {
			if calls.Load() != 1 {
				t.Error("early disconnect event")
			}
			events.Add(1)
		}
	})
	b.teardown = func() error { calls.Add(1); return fault }
	t.Cleanup(func() { wg.setRuleStatus("") })
	e := &testEngine{exited: make(chan struct{})}
	if err := b.connectEngine(e); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 64)
	for range cap(results) {
		go func() { results <- b.Disconnect() }()
	}
	for range cap(results) {
		select {
		case err := <-results:
			if !errors.Is(err, fault) {
				t.Fatal(err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("blocked disconnect")
		}
	}
	if events.Load() != 1 || calls.Load() != 1 || e.stops.Load() != 1 {
		t.Fatal("duplicate teardown")
	}
}

func TestXrayCancelledDuringApply(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var cleanup, connected atomic.Int32
	b := NewBridge(ctx, NewTestStore(t), func(name string, args ...any) {
		if name == "state_changed" && args[0] == "connected" {
			connected.Add(1)
		}
	})
	b.teardown = func() error { cleanup.Add(1); return nil }
	b.applyXray = func(context.Context, string, []string, wgLogFunc) error { cancel(); return nil }
	if err := b.ConnectXray("vless://11111111-2222-3333-4444-555555555555@192.0.2.1:443", "synthetic"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-b.sessionWorkDone:
	case <-time.After(time.Second):
		t.Fatal("no cleanup")
	}
	if connected.Load() != 0 || cleanup.Load() != 1 || b.IsRunning() {
		t.Fatal("invalid transition after cancellation")
	}
	if !errors.Is(b.connectEngine(&testEngine{}), context.Canceled) {
		t.Fatal("started after shutdown")
	}
}

func TestHelperLossStopsCurrentEngineOnly(t *testing.T) {
	b := NewBridge(context.Background(), NewTestStore(t), func(string, ...any) {})
	e := &testEngine{}
	b.session, b.running, b.engine = 2, true, e
	b.helperAlive = func() bool { return false }
	if b.checkHelper(1) || e.stops.Load() != 0 {
		t.Fatal("stale stop")
	}
	if b.checkHelper(2) || e.stops.Load() != 1 {
		t.Fatal("missed loss")
	}
}

func TestDisconnectCancelsPendingXraySetup(t *testing.T) {
	b := NewBridge(context.Background(), NewTestStore(t), func(string, ...any) {})
	started := make(chan struct{})
	b.applyXray = func(ctx context.Context, _ string, _ []string, _ wgLogFunc) error {
		close(started)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
			t.Error("setup not cancelled")
			return nil
		}
	}
	b.teardown = func() error { return nil }
	if err := b.ConnectXray("vless://11111111-2222-3333-4444-555555555555@192.0.2.1:443", "synthetic"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("setup not started")
	}
	if err := b.Disconnect(); err != nil || b.IsRunning() {
		t.Fatal("disconnect", err)
	}
}
