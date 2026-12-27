package backend

import "strings"

// Helper messages can contain raw route snapshots, command output and DNS
// details. Keep only fixed categories before invoking any UI, file or stderr
// callback. Stage tracking relies on the permission and tunnel-up markers.
func helperLog(sink wgLogFunc) wgLogFunc {
	return func(msg string) {
		switch msg {
		case "Ошибка WireGuard", "Применение WireGuard конфига (uapi)", "Запуск Xray…",
			"Предупреждение Xray", "Ошибка Xray", "DNS обслуживает другой VPN",
			"Запрос прав администратора для настройки туннеля…",
			"Отложено восстановление DNS недоступной сетевой службы",
			"Список российских сетей не обновлён":
			sink(msg)
		default:
			switch {
			case strings.HasPrefix(msg, "[МАРШРУТЫ]"):
				return
			case strings.HasPrefix(msg, "Туннель ") && strings.Contains(msg, "поднят"):
				sink("Туннель поднят")
			case strings.HasPrefix(msg, "Создан интерфейс "):
				sink("Создан интерфейс utun")
			case strings.HasPrefix(msg, "Интерфейс "):
				sink("Интерфейс получен от helper")
			case strings.HasPrefix(msg, "IP установлен:"):
				sink("IP установлен")
			case strings.HasPrefix(msg, "Default gateway:"):
				sink("Шлюз определён")
			case strings.HasPrefix(msg, "DNS исключения не ответил"):
				sink("DNS исключения не ответил, использую прошлые адреса")
			case strings.HasPrefix(msg, "DNS "):
				sink("Проверка маршрута DNS")
			case strings.HasPrefix(msg, "Исключений из туннеля:"):
				sink("Проверка исключений из туннеля")
			case strings.HasPrefix(msg, "Список российских сетей обновлён:"):
				sink("Список российских сетей обновлён")
			default:
				sink("Диагностика helper: подробности скрыты")
			}
		}
	}
}
