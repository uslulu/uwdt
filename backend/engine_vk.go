package backend

import (
	"context"
	"fmt"
	"strings"
	"sync"

	core "wg-turn-client"
)

type vkEngine struct {
	params ConnectParams
	client *core.Core
	events <-chan core.Event
}

func (b *Bridge) Connect(params ConnectParams) error {
	return b.connectEngine(&vkEngine{params: params})
}

func (e *vkEngine) start(b *Bridge) error {
	params := e.params
	e.params = ConnectParams{}
	hashes := core.ParseHashes(strings.Join(params.Hashes, "\n"))
	if len(hashes) == 0 && strings.TrimSpace(strings.Join(params.Hashes, "")) != "" {
		return fmt.Errorf("нет ссылок на звонки VK или VK WorkSpace")
	}

	workers := params.Workers
	if workers <= 0 {
		workers = 24
	}

	deviceID := params.DeviceID
	if deviceID == "" {
		deviceID = b.store.DeviceID()
	}

	cookies, err := loadVKAccountSession()
	if err != nil {
		return err
	}

	cfg := core.Config{
		VKAccountCookies: cookies,
		PeerAddr:         params.PeerAddr,
		Password:         params.Password,
		Hashes:           hashes,
		DeviceID:         deviceID,
		Workers:          workers,
		CaptchaMode:      params.CaptchaMode,
		ObfsMode:         params.ObfsMode,
		Fingerprint:      params.Fingerprint,
		TurnTCP:          params.TurnTCP,
	}

	// Новое подключение — с чистого листа: без прошлых банов TURN и протухших кредов
	core.ResetSessionState()
	e.client = core.New(cfg)
	e.events, err = e.client.Start()
	if err != nil {
		e.client.Stop()
		return fmt.Errorf("core start: %w", err)
	}
	return nil
}

func (e *vkEngine) stop()                     { e.client.Stop() }
func (e *vkEngine) SolveCaptcha(token string) { e.client.SolveCaptcha(token) }

func (e *vkEngine) run(ctx context.Context, b *Bridge, id uint64) error {
	stopOnCancel := context.AfterFunc(ctx, e.stop)
	defer stopOnCancel()
	var runErr error
	eventsDone := make(chan struct{})
	go func() {
		defer close(eventsDone)
		runErr = b.forwardEvents(ctx, e.events, id)
	}()
	b.watchdog(id, eventsDone)
	<-eventsDone
	return runErr
}

// forwardEvents читает канал событий ядра и пробрасывает в Wails.
// sessID — поколение сессии, на которую запущен этот горутин: если к моменту
// его завершения уже начата новая сессия (быстрый Disconnect → Connect),
// устаревший горутин не имеет права трогать состояние Bridge.
func (b *Bridge) forwardEvents(parent context.Context, events <-chan core.Event, sessID uint64) error {
	ctx, cancel := context.WithCancel(parent)
	var captcha sync.WaitGroup
	defer func() { cancel(); captcha.Wait() }()
	var applyErr error
	for ev := range events {
		b.mu.Lock()
		stale := b.session != sessID || b.stopping || ctx.Err() != nil || applyErr != nil
		b.mu.Unlock()
		if stale {
			continue // только осушаем канал, без побочных эффектов
		}

		switch ev.Type {
		case core.EventState:
			// Bridge emits connecting once, before either backend starts forwarding.
			if ev.Status != "connecting" {
				b.emitSession(sessID, "state_changed", ev.Status)
			}

		case core.EventLog:
			// Пишем ВСЁ в файл (включая отфильтрованное для UI)
			b.mu.Lock()
			file := b.logFile
			stage, moved := b.stage.feed(ev.Message)
			b.mu.Unlock()
			file.Write(ev.Level, ev.Message)
			if moved {
				b.emitSession(sessID, "stage", stage)
			}
			// В UI — только отфильтрованное
			if ev.Level != "SKIP" {
				b.emitSession(sessID, "log", ev.Level, ev.Message)
			}

		case core.EventStats:
			b.noteStats(ev.Active)
			b.emitSession(sessID, "stats", map[string]any{
				"active":     ev.Active,
				"bytes_up":   ev.BytesUp,
				"bytes_down": ev.BytesDown,
			})

		case core.EventError:
			b.emitSession(sessID, "error", ev.Message)

		case core.EventEvent:
			switch ev.Name {
			case "wg_config":
				b.emitSession(sessID, "log", "INFO", "[WG] Применение конфига...")
				wgLogf := func(msg string) {
					b.mu.Lock()
					if b.session != sessID || b.stopping {
						b.mu.Unlock()
						return
					}
					file := b.logFile
					stage, moved := b.stage.feed(msg)
					b.mu.Unlock()
					b.emitSession(sessID, "log", "INFO", "[WG] "+msg)
					file.Write("INFO", "[WG] "+msg)
					if moved {
						b.emitSession(sessID, "stage", stage)
					}
				}
				if err := wg.applyContext(ctx, ev.Data, ev.TurnIPs, wgLogf); err != nil {
					if ctx.Err() != nil {
						applyErr = rollbackFailure(err)
						continue
					}
					applyErr = err
					b.log(sessID, "[WG] Ошибка настройки туннеля")
					b.emitSession(sessID, "error", fmt.Sprintf("[WG] Ошибка: %v", err))
					b.mu.Lock()
					c := b.engine
					b.mu.Unlock()
					if c != nil {
						c.stop()
					}
				} else {
					if ctx.Err() != nil {
						continue
					}
					b.noteTunnelUp()
					b.emitSession(sessID, "log", "INFO", "[WG] Конфиг применён, туннель активен")
					b.emitSession(sessID, "state_changed", "connected")
				}
			case "captcha_required":
				b.emitSession(sessID, "captcha_required", ev.Data)
				data := ev.Data
				captcha.Go(func() { b.handleCaptchaRequest(ctx, sessID, data) })
			case "ready":
				b.emitSession(sessID, "log", "INFO", "[ЯДРО] Туннель готов к работе")
			default:
				b.emitSession(sessID, "event", ev.Name)
			}
		}
	}

	return applyErr
}
