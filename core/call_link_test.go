package core

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestCallSlotRotation(t *testing.T) {
	ctx := context.Background()
	failure := errors.New("expired")
	s := callSlot{link: "old"}
	creates := 0
	create := func(context.Context) (string, error) { creates++; return "new", nil }
	lookup := func(_ context.Context, link string, stream int) (string, string, []string, error) {
		if link == "old" && stream != 0 {
			return "", "", nil, failure
		}
		return link, "", nil, nil
	}
	for _, stream := range []int{1, 2, 0, 1, 2} {
		s.credentials(ctx, stream, lookup, create)
	}
	if creates != 0 || s.failures != 2 {
		t.Fatal("success did not reset count")
	}
	var wg sync.WaitGroup
	for i := 1; i <= 12; i++ {
		wg.Add(1)
		go func(stream int) {
			defer wg.Done()
			got, _, _, err := s.credentials(ctx, stream, lookup, create)
			if got != "new" || err != nil {
				t.Errorf("stream %d got %q: %v", stream, got, err)
			}
		}(i)
	}
	wg.Wait()
	if creates != 1 || s.failures != 0 {
		t.Fatal("expected one replacement")
	}
}
func TestCallSlotCooldownAndCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := callSlot{link: "old"}
	failure := errors.New("unavailable")
	creates := 0
	create := func(context.Context) (string, error) { creates++; return "", failure }
	lookup := func(context.Context, string, int) (string, string, []string, error) { return "", "", nil, failure }
	for i := 0; i < 8; i++ {
		if _, _, _, err := s.credentials(ctx, 1, lookup, create); !errors.Is(err, failure) {
			t.Fatal(err)
		}
	}
	if creates != 1 || s.link != "old" {
		t.Fatal("failed replacement lost old link or retried too soon")
	}
	s.nextRotation = time.Time{}
	_, _, _, err := s.credentials(ctx, 1, lookup, func(context.Context) (string, error) { cancel(); return "late", nil })
	if err != context.Canceled || s.link != "old" {
		t.Fatal("accepted late replacement")
	}
}
