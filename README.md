<p align="center">
  <img src="assets/icons/icon.png" width="96" />
</p>

<h1 align="center">UWDT</h1>

<p align="center">
  Десктопный VPN-клиент для macOS и Windows: трафик идёт через TURN-серверы VK<br>
  и выглядит как зашифрованный медиатрафик звонка.<br>
  <sub>Сборка на основе <a href="https://github.com/luminescq/PWDTT">PWDTT</a> (luminescq), GPL-3.0</sub>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/Wails-v2-red?style=for-the-badge&logo=wails&logoColor=white" alt="Wails">
  <img src="https://img.shields.io/badge/Windows-amd64-0078D4?style=for-the-badge&logo=windows&logoColor=white" alt="Windows">
  <img src="https://img.shields.io/badge/macOS-arm64-000000?style=for-the-badge&logo=apple&logoColor=white" alt="macOS">
</p>

## Чем UWDT отличается от PWDTT

- **Исключения из туннеля.** В настройках — список подсетей, адресов и доменов, которые идут напрямую, мимо туннеля. Изменения применяются сразу, без переподключения.
- **«Россия напрямую».** Одним переключателем все российские IP-сети (по реестру RIPE, ~8,6 тыс. сетей) идут мимо туннеля. Список вшит и обновляется раз в неделю.
- **Совместимость с корпоративным VPN.** Маршрут Cisco к его серверу и маршруты, которые другой VPN ведёт через свой интерфейс, не перехватываются; DNS, обслуживаемый другим VPN, не уводится мимо него.
- **Ручная капча.** Если ВК просит проверку, открывается окно со страницей капчи; после решения подключение продолжается.
- **Пинг серверов** в списке, **скорость туннеля** (скачивание, отдача, каналы) на главном экране.
- **Новый интерфейс:** минималистичный, «пузырь» вместо кнопки, светлая и тёмная тема.

## Установка

- **macOS (Apple Silicon):** скачайте `UWDT-macos-arm64.zip` из [релизов](../../releases), распакуйте и перенесите `UWDT.app` в «Программы». Сборка подписана локально — при первом запуске откройте через правый клик → «Открыть».
- **macOS (Intel, macOS 13+):** скачайте `UWDT-macos-amd64.zip` из [релизов](../../releases).
- **Windows 10/11 (x64):** скачайте `UWDT-windows-amd64.zip`, распакуйте и запустите `UWDT.exe` (попросит права администратора — без них туннель не поднять).

Обновления приходят сами: приложение проверяет релизы этого репозитория и ставит новую версию по кнопке «Обновить», сверив контрольную сумму файла.

Сервер — тот же `wdtt-server`, что и для PWDTT.

---

## Как это работает

Приложение поднимает локальный WireGuard-интерфейс и передаёт его трафик через TURN/DTLS серверы VK, оборачивая пакеты в RTP с шифрованием ChaCha20-Poly1305. С точки зрения провайдера — это обычный зашифрованный VK-звонок.

```
Приложение → WireGuard → ChaCha20/RTP → VK TURN/DTLS → wdtt-server (VPS) → интернет
```

---

## Запуск на Linux

Скачайте `UWDT-linux-amd64.tar.gz` из [релизов](../../releases) и распакуйте архив. Для запуска нужны WebKitGTK 4.1 и `wireguard-tools`:

```bash
# Ubuntu/Debian
sudo apt install wireguard-tools libwebkit2gtk-4.1-0

# Arch
sudo pacman -S wireguard-tools webkit2gtk-4.1
```

Приложению нужны права root для управления сетевым интерфейсом. Установите sudoers-правило:

```bash
# Одной командой (скачает и запустит):
sudo bash <(curl -s https://raw.githubusercontent.com/uslulu/uwdt/main/assets/install-sudoers.sh)
```

Или вручную через `visudo` — добавьте в `/etc/sudoers`:
```
your_user ALL=(ALL) NOPASSWD: /usr/bin/ip, /usr/bin/wg
```

Скрипт автоматически определит текущего пользователя и создаст файл `/etc/sudoers.d/pwdtt`.

---

## Быстрый старт

1. **Добавьте сервер** — кнопка `+` → вставьте `wdtt://`-ссылку или введите вручную
2. **Ссылки на звонки** — оставьте поля пустыми, чтобы UWDT при каждом подключении создавал одну ссылку VK WorkSpace без сохранения в профиле. После трёх ошибок получения данных TURN подряд UWDT заменяет проблемную ссылку на новую ссылку VK WorkSpace в текущем сеансе. Все группы, использующие эту ссылку, получат новую при следующем запросе. Повторная замена возможна через минуту. Для постоянной ссылки вставьте ссылку VK WorkSpace вида `https://calls.myteam.mail.ru/join/<код>` или нажмите «Создать ссылку VK WorkSpace» и сохраните профиль. Для обычных звонков VK используйте ссылку `vk.com/call/join/<hash>` и войдите в VK через настройки UWDT на macOS или Windows.
3. **Подключение** — кнопка питания

---

## Ссылки

```
wdtt://<IP>:<DTLS_PORT>:<WG_PORT>:<PROXY_PORT>:<PASSWORD>[:<HASH1>,<HASH2>,...][#название]
```

- Поля 1–5 обязательны
- Хеши — опциональны, через запятую, до 4 штук
- `#название` — опциональный псевдоним сервера

Пример:
```
wdtt://1.2.3.4:56000:56001:0:mypassword:AbCdEfGh,XyZ12345#Мой сервер
```

Вставить ссылку можно через кнопку `+` или просто **Ctrl+V** в любом месте окна.

> Также принимаются ссылки qwdtt.

---

## Сборка из исходников

[Локальные проверки UWDT 1.11.0 и открытые задачи P0 и P1](P0-P1.md) · [Сравнение DNS и маршрутов на macOS](diagnostics/README.md)

**Зависимости:** Go 1.26+, Node.js 22+, [Wails v2](https://wails.io) (v2.14.0)

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.14.0

git clone https://github.com/uslulu/uwdt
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
  --product-version 1.9.1.0 --file-version 1.9.1.0
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui" -o build/bin.noindex/UWDT.exe .
# → build/bin.noindex/UWDT.exe
# Установщик: LC_ALL=en_US.UTF-8 makensis -INPUTCHARSET UTF8 -DVERSION=1.9.1 build/windows/installer/uwdt.nsi
```

```bash
# Linux (на Linux)
sudo apt install libayatana-appindicator3-dev pkg-config gcc libwebkit2gtk-4.1-dev
wails build -platform linux/amd64 -tags webkit2_41 -o uwdt-linux-amd64
# → build/bin/uwdt-linux-amd64
```

> Релизы собираются автоматически: пуш тега `v*` запускает GitHub Actions,
> который собирает все платформы и публикует релиз (см. `.github/workflows/release.yml`).

---

## Отчёт об ошибках

В **Настройках** нажмите **Копировать сводку**. В журнале можно сохранить сводку до трёх последних сессий в файл. Перед отправкой проверьте текст и добавьте шаги воспроизведения.

Сводка показывает версии UWDT и Go, платформу, движок, состояние правил и счётчики совпадений по последним 256 КиБ каждого журнала. Исходные строки, имя компьютера и путь к профилю в неё не входят. Локальные журналы и снимки экрана могут содержать адреса и другие личные данные.

На macOS исключения действуют для IPv4. IPv6 может идти напрямую. При длительной потере каналов VK TURN сторож пытается снять туннельные маршруты. UWDT не гарантирует блокировку прямого трафика. См. [проверки и ограничения](MODERNIZATION.md) и [эксперимент с правилами для приложений](experiments/perapp/README.md).

---

> [!IMPORTANT]
> UWDT является техническим инструментом для защищённого туннелирования собственного трафика через ваш сервер. Автор не призывает использовать UWDT для противоправных целей или нарушения правил сторонних сервисов. UWDT создан на основе PWDTT (luminescq) и распространяется по лицензии GPL-3.0.

---

## Лицензия

Этот проект распространяется под лицензией GNU General Public License v3.0.

Сторонние компоненты:
- [Xray-core](https://github.com/XTLS/Xray-core) — MPL-2.0 (подключение по подпискам VLESS).
- Шрифт флагов стран из [country-flag-emoji-polyfill](https://github.com/talkjs/country-flag-emoji-polyfill) (MIT); изображения флагов — [Twemoji](https://github.com/jdecked/twemoji), CC-BY 4.0.

### Проверка интерфейса при ручной сборке

Для ручной сборки Go используйте `scripts/build.sh` вместо прямого `go build`
с теми же аргументами и переменными окружения. Скрипт проверяет отпечатки
исходников frontend, зависимостей, среды Node и файлов `dist`. Проверенный
интерфейс используется повторно; устаревший, изменённый или неизвестный —
пересобирается через `npm ci` и `npm run build`. Wails также создаёт отпечаток
при выполнении настроенной команды `npm run build`. Прямой `go build` эту
проверку не выполняет.
