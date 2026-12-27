package backend

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Never interpolate a log line, filename, free-form setting or error into a
// shareable report. Even backend error strings can contain credentials.
func (a *App) GenerateReport() string { return a.supportReport(1) }

const diagnosticTail = 256 << 10

var signals = []struct{ label, marker string }{
	{"Сбой помощника", "Потеряна связь с helper"}, {"Ошибка разрешения адреса", "Не удалось узнать IPv4-адрес"}, {"WireGuard", "[WG]"}, {"Xray", "[XRAY]"}, {"DNS", "DNS"}, {"utun", "utun"},
	{"Маршруты", "маршрут"}, {"Другой VPN", "другой VPN"}, {"Права", "прав администратора"},
	{"После сна", "Мак спал"}, {"Временный прямой выход", "интернет пока напрямую"},
	{"Тайм-аут", "timeout"}, {"Сеть недоступна", "network is unreachable"},
	{"Недоступен адрес", "can't assign requested address"}, {"Ошибка", "Ошибка"},
	{"Отказ в доступе", "permission denied"}, {"Пропуски журнала", "[ЖУРНАЛ]"},
}

func (a *App) supportReport(limit int) string {
	var out strings.Builder
	fmt.Fprintf(&out, "UWDT %s • %s/%s • %s\n", Version, runtime.GOOS, runtime.GOARCH, runtime.Version())
	b := a.bridge
	b.mu.Lock()
	engine := "—"
	switch b.engine.(type) {
	case *xrayEngine:
		engine = "Xray"
	case *vkEngine:
		engine = "VK TURN / WireGuard"
	}
	running, stopping, degraded := b.running, b.stopping, b.health.degraded
	b.mu.Unlock()
	fmt.Fprintf(&out, "Движок сейчас: %s • сессия запущена: %t • остановка: %t • потеря каналов: %t\n", engine, running, stopping, degraded)
	fmt.Fprintf(&out, "Состояние правил: %s\n", safeRuleSummary(a.RuleStatus()))
	if runtime.GOOS == "darwin" {
		out.WriteString("Исключения macOS охватывают IPv4. IPv6 может идти напрямую. Kill switch отсутствует.\n")
	}
	settings := a.store.LoadSettings()
	fmt.Fprintf(&out, "Россия напрямую: %t • записей исключений: %d\n", settings.RussiaDirect, len(settings.Excludes))
	out.WriteString("Совпадения в последних 256 КиБ каждого журнала. Упоминание не означает ошибку. Доступность сети и утечки не проверялись.\n")
	if err := b.flushLog(); err != nil {
		out.WriteString("Журнал может быть неполным.\n")
	}
	dir := filepath.Join(a.store.baseDir, "logs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		out.WriteString("Журналы недоступны.\n")
		return out.String()
	}
	n := 0
	for i := len(entries) - 1; i >= 0 && n < limit; i-- {
		e := entries[i]
		if !strings.HasSuffix(e.Name(), ".log") || !e.Type().IsRegular() {
			continue
		}
		n++
		fmt.Fprintf(&out, "\nСессия %d (от новых к старым)\n", n)
		if err := summarizeSegment(&out, filepath.Join(dir, e.Name())); err != nil {
			out.WriteString("Ошибка чтения журнала.\n")
		}
	}
	if n == 0 {
		out.WriteString("Нет журналов.\n")
	}
	return out.String()
}

func summarizeSegment(out *strings.Builder, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return os.ErrInvalid
	}
	size := min(info.Size(), int64(diagnosticTail))
	data := make([]byte, size)
	if _, err = f.ReadAt(data, info.Size()-size); err != nil {
		return err
	}
	if info.Size() > size {
		out.WriteString("Показан конец журнала.\n")
	}
	total := 0
	for _, s := range signals {
		count := bytes.Count(data, []byte(s.marker))
		if count > 0 {
			fmt.Fprintf(out, "%s: %d\n", s.label, count)
			total += count
		}
	}
	if total == 0 {
		out.WriteString("Нет совпадений.\n")
	}
	return nil
}

// RuleStatus can include raw errors, IPs, service names and unresolved domains.
func safeRuleSummary(status string) string {
	switch {
	case strings.HasPrefix(status, "Ошибка восстановления сети"):
		return "восстановление сети не подтверждено"
	case strings.HasPrefix(status, "Ошибка применения: helper завершился"):
		return "нет связи с помощником"
	case strings.HasPrefix(status, "Ошибка") && strings.Contains(status, "DNS"):
		return "ошибка DNS"
	case strings.HasPrefix(status, "Ошибка") && strings.Contains(status, "прав"):
		return "ошибка прав доступа"
	case strings.HasPrefix(status, "Ошибка") && strings.Contains(status, "маршрут"):
		return "ошибка маршрутизации"
	case strings.HasPrefix(status, "Ошибка"):
		return "ошибка"
	case strings.HasPrefix(status, "Нет IPv4"):
		return "часть исключений без IPv4"
	case status == "Действует", status == "Применяется", status == "При следующем подключении":
		return status
	default:
		return "нет данных"
	}
}
