package backend

import (
	"archive/zip"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// currentBundle — путь к .app, из которого запущены.
func currentBundle() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	idx := strings.Index(exe, ".app/Contents/MacOS/")
	if idx < 0 {
		return "", fmt.Errorf("приложение запущено не из .app — обновите вручную")
	}
	return exe[:idx+len(".app")], nil
}

// installUpdate распаковывает новую сборку и подменяет текущий .app.
func installUpdate(zipPath string) (func() error, error) {
	app, err := currentBundle()
	if err != nil {
		return nil, err
	}
	if err := validateMacArchive(zipPath); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(app), ".uwdt-update-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if out, err := exec.Command("/usr/bin/ditto", "-x", "-k", zipPath, tmp).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("распаковка: %v %s", err, strings.TrimSpace(string(out)))
	}
	matches, _ := filepath.Glob(filepath.Join(tmp, "*.app"))
	if len(matches) != 1 {
		return nil, fmt.Errorf("в архиве нет приложения")
	}
	newApp := matches[0]
	if err := verifyMacBundle(newApp); err != nil {
		return nil, err
	}

	// Stage on the same volume. A crash during extraction or verification
	// leaves the installed bundle intact. The swap is one filesystem operation.
	if err := unix.RenamexNp(newApp, app, unix.RENAME_SWAP); err != nil {
		return nil, fmt.Errorf("замена приложения: %w", err)
	}

	return func() error {
		return exec.Command("/bin/sh", "-c", "/bin/sleep 1; /usr/bin/open -n "+shellQuote(app)).Start()
	}, nil
}

// cleanupOldUpdate — остаток прерванного обновления.
func cleanupOldUpdate() {
	if app, err := currentBundle(); err == nil {
		os.RemoveAll(app + ".old-update")
	}
}

// The Wails release contains only regular files and directories (including
// optional ditto metadata). Reject links before invoking an external extractor.
func validateMacArchive(path string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	remaining := uint64(512 << 20)
	if len(z.File) > 10000 {
		return fmt.Errorf("слишком много файлов в архиве")
	}
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") || (!f.Mode().IsRegular() && !f.Mode().IsDir()) {
			return fmt.Errorf("недопустимый путь или тип файла обновления")
		}
		if f.UncompressedSize64 > remaining {
			return fmt.Errorf("слишком большой размер распакованного обновления")
		}
		remaining -= f.UncompressedSize64
	}
	return nil
}

func verifyMacBundle(app string) error {
	info, err := os.Lstat(app)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("неверный каталог приложения")
	}
	if out, err := exec.Command("/usr/bin/codesign", "--verify", "--strict", "--deep", app).CombinedOutput(); err != nil {
		return fmt.Errorf("подпись новой сборки не сходится: %s", strings.TrimSpace(string(out)))
	}
	out, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleIdentifier", "raw", "-o", "-", filepath.Join(app, "Contents", "Info.plist")).Output()
	if err != nil || strings.TrimSpace(string(out)) != "com.wails.pwdtt" {
		return fmt.Errorf("неверный идентификатор приложения UWDT")
	}
	return nil
}
