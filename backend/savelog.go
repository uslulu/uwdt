package backend

import (
	wails "github.com/wailsapp/wails/v2/pkg/runtime"
	"time"
)

// SaveLogs exports only fixed diagnostic categories from recent sessions.
func (a *App) SaveLogs() (string, error) {
	path, err := wails.SaveFileDialog(a.ctx, wails.SaveDialogOptions{
		Title:           "Сохранить диагностику UWDT",
		DefaultFilename: "uwdt-report-" + time.Now().Format("2006-01-02_15-04") + ".txt",
		Filters:         []wails.FileFilter{{DisplayName: "Текст", Pattern: "*.txt"}},
	})
	if err != nil || path == "" {
		return "", err
	}

	if err := atomicWrite(path, []byte(a.supportReport(3))); err != nil {
		return "", err
	}
	return path, nil
}
