package core

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

// A slot belongs to a connection, never to the saved profile. Groups sharing
// it serialize lookups so a late failure cannot rotate a newer link.
type callSlot struct {
	mu           sync.Mutex
	link         string
	failures     int
	nextRotation time.Time
}

type credentialLookup func(context.Context, string, int) (string, string, []string, error)

func (s *callSlot) credentials(ctx context.Context, stream int, lookup credentialLookup, create func(context.Context) (string, error)) (string, string, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", "", nil, err
	}
	u, p, urls, err := lookup(ctx, s.link, stream)
	if ctx.Err() != nil {
		return "", "", nil, ctx.Err()
	}
	if err == nil {
		s.failures = 0
		return u, p, urls, nil
	}
	s.failures++
	if s.failures < 3 || time.Now().Before(s.nextRotation) {
		return "", "", nil, err
	}
	s.nextRotation = time.Now().Add(time.Minute)
	log.Print("[VK] Три ошибки получения данных TURN подряд. Создаём новую ссылку VK WorkSpace")
	link, err := create(ctx)
	if ctx.Err() != nil {
		return "", "", nil, ctx.Err()
	}
	if err != nil {
		return "", "", nil, fmt.Errorf("замена ссылки VK WorkSpace: %w", err)
	}
	s.link = link
	s.failures = 0
	log.Print("[VK] Ссылка заменена для текущего подключения")
	u, p, urls, err = lookup(ctx, link, stream)
	if err != nil && ctx.Err() == nil {
		s.failures++
	}
	return u, p, urls, err
}
