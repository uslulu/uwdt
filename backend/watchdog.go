package backend

// Сторож сессии: после сна мака и при пропаже всех каналов туннель не должен
// забирать трафик в пустоту. Каналов нет дольше deadAfter — маршруты туннеля
// снимаются (интернет напрямую), ядро забывает протухшие креды и баны TURN и
// поднимает каналы заново; каналы вернулись — маршруты туннеля возвращаются.
// После сна пересоздаём каналы, а маршруты меняем только при длительной потере связи.

import (
	"fmt"
	"time"

	core "wg-turn-client"
)

const (
	watchTick     = 5 * time.Second
	deadAfter     = 45 * time.Second
	sleepGap      = 30 * time.Second // разрыв настенных часов между тиками — мак спал
	degradedReset = 2 * time.Minute  // пока связи нет, сбрасываем состояние ядра не чаще
)

type sessionHealth struct {
	tunnelUp     bool
	degraded     bool
	active       int32
	lastActiveAt time.Time
	lastResetAt  time.Time
}

func wallNow() time.Time { return time.Now().Round(0) } // без монотонных часов: они во сне стоят

func (b *Bridge) reportHealth(sessID uint64, message string) {
	b.emitSession(sessID, "health", message)
	b.log(sessID, "[ДИАГНОСТИКА] "+message)
}

func (b *Bridge) noteStats(active int32) {
	b.mu.Lock()
	b.health.active = active
	if active > 0 {
		b.health.lastActiveAt = wallNow()
	}
	b.mu.Unlock()
}

func (b *Bridge) noteTunnelUp() {
	b.mu.Lock()
	b.health.tunnelUp = true
	b.health.lastActiveAt = wallNow()
	b.mu.Unlock()
}

func (b *Bridge) watchdog(sessID uint64, eventsDone <-chan struct{}) {
	t := time.NewTicker(watchTick)
	defer t.Stop()
	last := wallNow()
	var lastRemovalAttempt, lastRestoreAttempt time.Time
	routeRemovalFailed := false
	for {
		select {
		case <-eventsDone:
			return
		case <-t.C:
		}
		if !b.checkHelper(sessID) {
			return
		}
		now := wallNow()
		gap := now.Sub(last)
		last = now

		b.mu.Lock()
		if b.session != sessID || !b.running || b.stopping {
			b.mu.Unlock()
			return
		}
		h := &b.health
		if gap > sleepGap {
			// Проснулись: даём сети и каналам время, ядро — с чистого листа
			h.lastActiveAt = now
			h.lastResetAt = now
			h.active = 0 // статистика до сна больше не подтверждает связь
			b.mu.Unlock()
			core.ResetSessionState()
			// TCP-соединения к TURN за время сна умерли, но выглядят живыми, пока
			// запись в них не упадёт; трафик тем временем уходит в пустоту
			dropped := core.DropSessions()
			b.log(sessID, fmt.Sprintf("[СТОРОЖ] Мак спал %s — переподключаю каналы (%d)", gap.Round(time.Minute), dropped))
			continue
		}
		up, deg, act := h.tunnelUp, h.degraded, h.active
		silent := now.Sub(h.lastActiveAt)
		needReset := deg && now.Sub(h.lastResetAt) > degradedReset
		b.mu.Unlock()

		switch {
		case up && !deg && act == 0 && silent > deadAfter && now.Sub(lastRemovalAttempt) >= deadAfter:
			if err := wg.SetTunnelRoutes(false); err != nil {
				lastRemovalAttempt = now
				routeRemovalFailed = true
				b.log(sessID, "[СТОРОЖ] Ошибка снятия маршрутов")
				b.reportHealth(sessID, "Каналы к серверу отсутствуют. Не удалось снять маршруты туннеля. Переподключите UWDT.")
				continue
			}
			routeRemovalFailed = false
			core.ResetSessionState()
			b.mu.Lock()
			h.degraded = true
			h.lastResetAt = now
			b.mu.Unlock()
			b.emitSession(sessID, "degraded", true)
			b.reportHealth(sessID, "Каналы к серверу отсутствуют. Маршруты IPv4 туннеля сняты. Восстанавливаю связь.")
			b.log(sessID, fmt.Sprintf("[СТОРОЖ] Нет каналов к серверу %s — интернет пока напрямую, восстанавливаю", silent.Round(time.Second)))
		case (deg || routeRemovalFailed) && act > 0 && now.Sub(lastRestoreAttempt) >= deadAfter:
			if err := wg.SetTunnelRoutes(true); err != nil {
				lastRestoreAttempt = now
				b.log(sessID, "[СТОРОЖ] Ошибка восстановления маршрутов")
				b.reportHealth(sessID, "Каналы вернулись, но не удалось восстановить маршруты туннеля. Переподключите UWDT.")
				continue
			}
			routeRemovalFailed = false
			lastRemovalAttempt, lastRestoreAttempt = time.Time{}, time.Time{}
			b.mu.Lock()
			h.degraded = false
			b.mu.Unlock()
			b.emitSession(sessID, "degraded", false)
			b.emitSession(sessID, "health", "")
			b.log(sessID, "[СТОРОЖ] Каналы вернулись — трафик снова через туннель")
		case needReset && act == 0:
			b.reportHealth(sessID, "Автовосстановление затянулось. Переподключите туннель; если это не поможет — перезапустите UWDT. Повторяю восстановление каналов.")
			core.ResetSessionState()
			b.mu.Lock()
			h.lastResetAt = now
			b.mu.Unlock()
		}
	}
}

// log — сообщение и в интерфейс, и в файл сессии.
func (b *Bridge) log(sessID uint64, msg string) {
	b.emitSession(sessID, "log", "INFO", msg)
	b.mu.Lock()
	file := b.logFile
	b.mu.Unlock()
	file.Write("INFO", msg)
}

// Both engines already have periodic work. Losing the privileged peer means
// that route ownership and DNS restoration are no longer assured.
func (b *Bridge) checkHelper(id uint64) bool {
	if b.helperAlive() {
		return true
	}
	b.mu.Lock()
	if id != b.session || b.stopping || !b.running {
		b.mu.Unlock()
		return false
	}
	engine := b.engine
	b.mu.Unlock()
	b.reportHealth(id, "Потеряна связь с helper. Останавливаю туннель. Проверьте DNS и маршруты.")
	if engine != nil {
		engine.stop()
	}
	return false
}
