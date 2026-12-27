package backend

import (
	"context"
	"fmt"
	"net"
	"time"
)

type xrayEngine struct {
	link, name string
	server     *VLESS
}

// ConnectXray подключает к серверу из подписки (ссылка vless://) через Xray.
// Ядро VK TURN при этом не запускается; маршруты и исключения — те же.
func (b *Bridge) ConnectXray(link, name string) error {
	v, err := ParseVLESS(link)
	if err != nil {
		return err
	}

	return b.connectEngine(&xrayEngine{link: link, name: name, server: v})
}

func (*xrayEngine) start(*Bridge) error { return nil }

// Отмена контекста завершает статистику. Сам туннель снимает Bridge после run.
func (*xrayEngine) stop() {}

func (e *xrayEngine) run(ctx context.Context, b *Bridge, sessID uint64) error {
	link, v := e.link, e.server
	logf := func(msg string) {
		b.mu.Lock()
		if b.session != sessID || b.stopping {
			b.mu.Unlock()
			return
		}
		file := b.logFile
		stage, moved := b.stage.feed(msg)
		b.mu.Unlock()
		b.emitSession(sessID, "log", "INFO", "[XRAY] "+msg)
		file.Write("INFO", "[XRAY] "+msg)
		if moved {
			b.emitSession(sessID, "stage", stage)
		}
	}

	logf("Подключение к серверу из подписки")
	ips := resolveServerIPv4(ctx, v.Host)
	if ctx.Err() != nil {
		return nil
	}
	if len(ips) == 0 {
		err := fmt.Errorf("[XRAY] Не удалось узнать IPv4-адрес сервера")
		b.log(sessID, err.Error())
		b.emitSession(sessID, "error", err.Error())
		return err
	}
	b.mu.Lock()
	stopping := b.stopping
	b.mu.Unlock()
	if stopping || ctx.Err() != nil {
		return nil
	}
	err := b.applyXray(ctx, link, ips, logf)

	b.mu.Lock()
	stopping = b.stopping
	b.mu.Unlock()
	switch {
	case stopping || ctx.Err() != nil:
		return rollbackFailure(err)
	case err != nil:
		b.log(sessID, "[XRAY] Ошибка запуска")
		b.emitSession(sessID, "error", fmt.Sprintf("[XRAY] Ошибка: %v", err))
		return err
	default:
		logf("Туннель активен")
		b.emitSession(sessID, "state_changed", "connected")
		b.xrayStats(ctx, sessID)
	}
	return nil
}

// xrayStats раз в 3 с шлёт трафик сервера подписки в карточку скорости (как ядро VK TURN).
func (b *Bridge) xrayStats(ctx context.Context, sessID uint64) {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		b.mu.Lock()
		current := b.session == sessID && b.running && !b.stopping
		b.mu.Unlock()
		if !current {
			return
		}
		if !b.checkHelper(sessID) {
			return
		}
		up, down, ok := wg.XrayTraffic()
		if !ok {
			return
		}
		b.emitSession(sessID, "stats", map[string]any{"active": 1, "bytes_up": up, "bytes_down": down})
	}
}

// resolveServerIPv4 — IPv4-адреса сервера (сам адрес, если это уже IP).
func resolveServerIPv4(parent context.Context, host string) []string {
	if ip := net.ParseIP(host); ip != nil {
		if ip.To4() != nil {
			return []string{ip.String()}
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil
	}
	var out []string
	for _, a := range addrs {
		if a.IP.To4() != nil {
			out = append(out, a.IP.String())
		}
	}
	return out
}
