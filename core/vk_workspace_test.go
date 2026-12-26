package core

import (
	"context"
	"reflect"
	"testing"
)

func TestParseHashesKeepsWorkspaceProvider(t *testing.T) {
	workspace := "https://calls.myteam.mail.ru/join/WorkSpace_1-2"
	input := workspace + "?source=web,https://vk.ru/call/join/Classic#fragment," + workspace +
		",https://calls.myteam.mail.ru/join/invalid/code,https://calls.myteam.mail.ru.evil/join/Other,Legacy"
	want := []string{workspace, "Classic", "Legacy"}
	if got := ParseHashes(input); !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseHashes() = %q, want %q", got, want)
	}
}

func TestEnsureCallLink(t *testing.T) {
	ctx := context.Background()
	link := workspaceLinkPrefix + "example"
	calls := 0
	create := func(context.Context) (string, error) {
		calls++
		return link, nil
	}
	for _, hashes := range [][]string{nil, {}, {"manual"}} {
		tp := TurnParams{Hashes: hashes}
		want := hashes
		if len(want) == 0 {
			want = []string{link}
		}
		for i := 0; i < 2; i++ {
			if err := tp.ensureCallLink(ctx, create); err != nil || !reflect.DeepEqual(tp.Hashes, want) {
				t.Fatalf("hashes %v, error %v", tp.Hashes, err)
			}
		}
	}
	if calls != 2 {
		t.Fatalf("created %d calls, want 2", calls)
	}
	tp := TurnParams{}
	fail := func(context.Context) (string, error) { return "", context.DeadlineExceeded }
	if err := tp.ensureCallLink(ctx, fail); err != context.DeadlineExceeded || len(tp.Hashes) != 0 {
		t.Fatal("failed generation must leave hashes empty")
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if err := tp.ensureCallLink(cancelCtx, create); err != context.Canceled || len(tp.Hashes) != 0 {
		t.Fatal("accepted link after cancellation")
	}
}
