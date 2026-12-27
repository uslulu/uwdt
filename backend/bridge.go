package backend

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
)

// Bridge — мост между App.go и ядром.
type Bridge struct {
	helperAlive       func() bool
	teardown          func() error
	sessionCleanupErr error // read only after sessionWorkDone closes
	applyXray         func(context.Context, string, []string, wgLogFunc) error
	ctx               context.Context
	store             *Store
	onEvent           func(name string, args ...any)
	lifecycle         sync.Mutex
	mu                sync.Mutex
	stopping          bool
	sessionWorkDone   <-chan struct{}
	cancelSession     context.CancelFunc
	engine            networkEngine
	running           bool
	logFile           *LogFile // полный лог сессии
	stage             stageTracker
	health            sessionHealth
	view              TunnelView
	session           uint64 // номер сессии; stale forwardEvents не должен трогать новую
}

func NewBridge(ctx context.Context, store *Store, onEvent func(string, ...any)) *Bridge {
	return &Bridge{helperAlive: wg.helperAlive, teardown: wg.Teardown, applyXray: wg.applyXrayContext, ctx: ctx, store: store, onEvent: onEvent}
}

// TunnelView contains only UI state. A WebView reload must not restart the engine.
type TunnelView struct {
	ID          uint64 `json:"id"`
	Revision    uint64 `json:"revision"`
	State       string `json:"state"`
	ConnectedAt int64  `json:"connectedAt"`
	Health      string `json:"health"`
	Stage       string `json:"stage"`
	Degraded    bool   `json:"degraded"`
}

// Keep the original payload and session ID in place. Stateful events also
// carry a revision so delayed delivery cannot overwrite a newer snapshot.
func (b *Bridge) emitSession(id uint64, name string, payload ...any) {
	if id == 0 {
		return
	}
	args := append(payload, id)
	switch name {
	case "state_changed", "health", "stage", "degraded", "stats":
		b.mu.Lock()
		if id != b.session {
			b.mu.Unlock()
			return
		}
		v := &b.view
		v.Revision++
		args = append(args, v.Revision)
		switch name {
		case "state_changed":
			switch payload[0] {
			case "connected", "running":
				v.State = "connected"
				v.Stage = ""
				if v.ConnectedAt == 0 {
					v.ConnectedAt = time.Now().UnixMilli()
				}
			}
		case "health":
			v.Health, _ = payload[0].(string)
		case "stage":
			if v.State == "connecting" {
				v.Stage, _ = payload[0].(string)
			}
		case "degraded":
			v.Degraded, _ = payload[0].(bool)
		}
		b.mu.Unlock()
	}
	if b.onEvent != nil {
		b.onEvent(name, args...)
	}
}

// networkEngine обслуживает одну сессию. start синхронно проверяет параметры
// и освобождает ресурсы при ошибке. run блокируется до завершения работы.
// stop должен быть идемпотентным и допускать вызов параллельно с run.
type networkEngine interface {
	start(*Bridge) error
	run(context.Context, *Bridge, uint64) error
	stop()
}

// Капча нужна только движкам, поддерживающим проверку VK.
type captchaSolver interface{ SolveCaptcha(string) }

func (b *Bridge) connectEngine(engine networkEngine) error {
	b.lifecycle.Lock()
	defer b.lifecycle.Unlock()

	if err := b.ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	if b.running {
		b.mu.Unlock()
		log.Printf("[BRIDGE] Connect rejected: already running")
		return fmt.Errorf("already running")
	}
	b.mu.Unlock()
	// Предыдущая сессия могла завершиться сама. Дожидаемся закрытия
	// журнала и отправки disconnected до начала следующей сессии.
	if b.sessionWorkDone != nil {
		<-b.sessionWorkDone
		b.sessionWorkDone = nil
		b.cancelSession = nil
	}

	b.mu.Lock()
	b.running = true
	b.session++
	b.view = TunnelView{ID: b.session, State: "connecting"}
	b.sessionCleanupErr = nil
	b.stage = stageTracker{}
	b.health = sessionHealth{}
	sessID := b.session
	b.mu.Unlock()

	if err := engine.start(b); err != nil {
		b.mu.Lock()
		b.running = false
		b.mu.Unlock()
		return err
	}
	b.mu.Lock()
	b.engine = engine
	b.logFile = b.store.OpenLogFile()
	b.mu.Unlock()

	b.emitSession(sessID, "state_changed", "connecting")
	ctx, cancel := context.WithCancel(b.ctx)
	b.cancelSession = cancel
	done := make(chan struct{})
	b.sessionWorkDone = done
	go func() {
		defer close(done)
		defer cancel()
		runErr := engine.run(ctx, b, sessID)
		// One owner for both natural exits and explicit cancellation.
		// No next session can start before this goroutine closes done.
		b.sessionCleanupErr = errors.Join(rollbackFailure(runErr), b.teardown())
		if err := b.sessionCleanupErr; err != nil {
			wg.setRuleStatus("Ошибка восстановления сети: " + err.Error())
			b.emitSession(sessID, "error", "Ошибка восстановления сети: "+err.Error())
		} else if runErr != nil {
			wg.setRuleStatus("Ошибка подключения: " + runErr.Error())
		}
		b.finishSession(sessID)
	}()
	return nil
}

// При явном отключении событие disconnected отправляем после снятия маршрутов.
func (b *Bridge) finishSession(id uint64) {
	b.mu.Lock()
	if b.session != id || !b.running || b.stopping {
		b.mu.Unlock()
		return
	}
	b.running = false
	b.health = sessionHealth{}
	b.engine = nil
	file := b.logFile
	b.logFile = nil
	b.mu.Unlock()
	file.Close()
	b.emitSession(id, "state_changed", "disconnected")
}

func (b *Bridge) Disconnect() error {
	_, err := b.disconnectSession()
	return err
}

// Return the ID under the lifecycle lock. The RPC can reach the WebView
// before any event from the cancelled session.
func (b *Bridge) disconnectSession() (uint64, error) {
	b.lifecycle.Lock()
	defer b.lifecycle.Unlock()

	b.mu.Lock()
	c, sess := b.engine, b.session
	b.stopping = true
	b.health = sessionHealth{}
	b.mu.Unlock()
	b.emitSession(sess, "degraded", false)
	if b.cancelSession != nil {
		b.cancelSession()
		b.cancelSession = nil
	}

	if c != nil {
		c.stop()
	}
	// Завершаем обработчики сессии до снятия туннеля: они ещё могут применять конфиг.
	if b.sessionWorkDone != nil {
		<-b.sessionWorkDone
		b.sessionWorkDone = nil
	}
	cleanupErr := b.sessionCleanupErr

	b.mu.Lock()
	b.stopping = false
	b.mu.Unlock()
	b.finishSession(sess)
	return sess, cleanupErr
}

func (b *Bridge) IsRunning() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.running
}

func (b *Bridge) SendCaptchaResult(token string) {
	b.mu.Lock()
	c, _ := b.engine.(captchaSolver)
	if b.stopping {
		c = nil
	}
	b.mu.Unlock()
	if c != nil {
		c.SolveCaptcha(token)
	}
}

func (b *Bridge) flushLog() error {
	b.mu.Lock()
	file := b.logFile
	b.mu.Unlock()
	return file.Flush()
}
