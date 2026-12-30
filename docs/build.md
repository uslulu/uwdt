# Сборка из исходников

Выберите тег нужного выпуска. Команды ниже приведены для 1.11.0. Для Android Beta 4 см. [отдельную инструкцию](https://github.com/uslulu/uwdt/tree/befa9a977bd3a621d841acd6b02d8dca33bb2128/android#сборка).

**Зависимости:** Go 1.26+, Node.js 22+, [Wails v2](https://wails.io) (v2.14.0)

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.14.0

git clone --branch v1.11.0 https://github.com/uslulu/uwdt
cd uwdt
```

```bash
# macOS (только на macOS)
wails build -platform darwin/arm64
# → build/bin/PWDTT.app (имя бандла из wails.json; в релизах переименован в UWDT.app)
```

```bash
# Windows (кросс-компиляция с Linux/macOS)
# Собираем обычным go build: у wails build конфликт .rsrc с нашим манифестом UAC.
cd frontend && npm ci && npm run build && cd ..
go install github.com/tc-hib/go-winres@latest
go-winres make --in scripts/windows-resources.json --out rsrc --arch amd64 \
  --product-version 1.11.0.0 --file-version 1.11.0.0
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui" -o build/bin.noindex/UWDT.exe .
# → build/bin.noindex/UWDT.exe
# Установщик: LC_ALL=en_US.UTF-8 makensis -INPUTCHARSET UTF8 -DVERSION=1.11.0 build/windows/installer/uwdt.nsi
```

```bash
# Linux (на Linux)
sudo apt install libayatana-appindicator3-dev pkg-config gcc libwebkit2gtk-4.1-dev
wails build -platform linux/amd64 -tags webkit2_41 -o uwdt-linux-amd64
# → build/bin/uwdt-linux-amd64
```

## Проверка интерфейса при ручной сборке

Для ручной сборки Go используйте `scripts/build.sh` вместо прямого `go build`
с теми же аргументами и переменными окружения. Скрипт проверяет отпечатки
исходников frontend, зависимостей, среды Node и файлов `dist`. Проверенный
интерфейс используется повторно; устаревший, изменённый или неизвестный —
пересобирается через `npm ci` и `npm run build`. Wails также создаёт отпечаток
при выполнении настроенной команды `npm run build`. Прямой `go build` эту
проверку не выполняет.
