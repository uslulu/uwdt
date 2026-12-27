package backend

import (
	"context"
	"errors"
	"reflect"
	"testing"

	core "wg-turn-client"
)

func TestEngineEventGeneration(t *testing.T) {
	type event struct {
		name string
		args []any
	}
	var got []event
	b := NewBridge(context.Background(), NewTestStore(t), func(name string, args ...any) {
		got = append(got, event{name, args})
	})
	b.teardown = func() error { return nil }
	a := &App{bridge: b}
	t.Cleanup(func() { b.Disconnect() })
	start := func() {
		t.Helper()
		if err := b.connectEngine(&testEngine{exited: make(chan struct{})}); err != nil {
			t.Fatal(err)
		}
	}
	start()
	oldLog := a.ruleLogger("[WG] ")
	events := make(chan core.Event, 2)
	events <- core.Event{Type: core.EventState, Status: "connecting"}
	events <- core.Event{Type: core.EventLog, Level: "INFO", Message: "synthetic"}
	close(events)
	if err := b.forwardEvents(context.Background(), events, 1); err != nil {
		t.Fatal(err)
	}
	if err := b.Disconnect(); err != nil {
		t.Fatal(err)
	}
	start()
	oldLog("old")
	a.ruleLogger("")("new")
	want := []event{
		{"state_changed", []any{"connecting", uint64(1), uint64(1)}},
		{"log", []any{"INFO", "synthetic", uint64(1)}},
		{"degraded", []any{false, uint64(1), uint64(2)}},
		{"state_changed", []any{"disconnected", uint64(1), uint64(3)}},
		{"state_changed", []any{"connecting", uint64(2), uint64(1)}},
		{"log", []any{"INFO", "[WG] old", uint64(1)}},
		{"log", []any{"INFO", "new", uint64(2)}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected payloads: %#v", got)
	}
}

func TestDisconnectReturnsGenerationWithoutEvents(t *testing.T) {
	b := NewBridge(context.Background(), NewTestStore(t), nil)
	b.teardown = func() error { return nil }
	app := &App{bridge: b}
	for expected := uint64(1); expected <= 3; expected++ {
		if err := b.connectEngine(&testEngine{exited: make(chan struct{})}); err != nil {
			t.Fatal(err)
		}
		id, err := app.Disconnect()
		if err != nil || id != expected {
			t.Fatal(id, err)
		}
	}
}

func TestTunnelViewWithoutEventDelivery(t *testing.T) {
	b := NewBridge(context.Background(), NewTestStore(t), nil)
	b.teardown = func() error { return errors.New("cleanup failed") }
	a := &App{bridge: b}
	t.Cleanup(func() { b.Disconnect() })
	if got := a.GetTunnelView(); got.State != "idle" || got.ID != 0 {
		t.Fatal(got)
	}
	if err := b.connectEngine(&testEngine{exited: make(chan struct{})}); err != nil {
		t.Fatal(err)
	}
	b.emitSession(1, "stage", "stage")
	if got := a.GetTunnelView(); got.State != "connecting" || got.Stage != "stage" || got.Revision != 2 {
		t.Fatal(got)
	}
	b.emitSession(1, "state_changed", "connected")
	b.emitSession(1, "health", "warning")
	b.emitSession(1, "degraded", true)
	if got := a.GetTunnelView(); got.ID != 1 || got.State != "connected" || got.ConnectedAt == 0 || got.Stage != "" || got.Health != "warning" || !got.Degraded || got.Revision != 5 {
		t.Fatal(got)
	}
	if _, err := a.Disconnect(); err == nil {
		t.Fatal("missing cleanup error")
	}
	if got := a.GetTunnelView(); got != (TunnelView{ID: 1, State: "idle", Revision: 7}) {
		t.Fatal(got)
	}
}
