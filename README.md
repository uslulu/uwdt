<p align="center"><img src="assets/icons/icon.png" width="92" alt="Логотип UWDT"></p>
<h1 align="center">UWDT</h1>
<p align="center">VPN-клиент для Windows, macOS, Linux и Android</p>
<p align="center"><a href="https://github.com/uslulu/uwdt/releases/tag/v1.11.0">Релиз 1.11.0</a> · <a href="#подключение">Подключение</a> · <a href="#если-не-получается">Помощь</a> · <a href="LICENSE">GPL-3.0</a></p>

UWDT соединяет устройство с вашим сервером WDTT через VK TURN. Для первого подключения нужна **ссылка сервера** от администратора. Она начинается с `wdtt://` или `qwdtt://config?` и содержит пароль. Храните её так же, как пароль.

Если в профиле нет ссылок на звонки, UWDT сам создаст ссылку VK WorkSpace при подключении. Входить в VK для этого не нужно.

## Скачать UWDT

| Система | Установка |
| --- | --- |
| Windows 10 и 11, x64 | [Установщик EXE](https://github.com/uslulu/uwdt/releases/download/v1.11.0/UWDT-setup-windows-amd64.exe) или [архив ZIP](https://github.com/uslulu/uwdt/releases/download/v1.11.0/UWDT-windows-amd64.zip). Для управления туннелем нужны права администратора. |
| Android 8 и новее, arm64-v8a или x86_64 | [Установить APK · Beta 1](https://github.com/uslulu/uwdt/releases/download/v1.11.0/UWDT-1.11.0-beta1-android.apk). Откройте скачанный файл на телефоне. |
| macOS 13 и новее | [Apple Silicon](https://github.com/uslulu/uwdt/releases/download/v1.11.0/UWDT-macos-arm64.zip) или [Intel](https://github.com/uslulu/uwdt/releases/download/v1.11.0/UWDT-macos-amd64.zip). Распакуйте архив и перенесите UWDT в «Программы». |
| Linux, x64 | [Скачать архив](https://github.com/uslulu/uwdt/releases/download/v1.11.0/UWDT-linux-amd64.tar.gz). Перед запуском установите [зависимости](#запуск-на-linux). |

## Подключение

Если вам прислали веб-страницу с одной строкой `qwdtt://…`, откройте её и скопируйте **всю строку на странице**. Адрес из строки браузера для такого профиля не подходит.

### На компьютере

1. Нажмите **+** в правом верхнем углу. Вставьте ссылку в поле **«Ссылка на сервер или подписку»**.
2. Проверьте название и адрес. Оставьте ссылки на звонки пустыми для автоматического режима. Нажмите **«Добавить сервер»**.
3. Выберите профиль внизу окна и нажмите круглую кнопку питания. Откройте сайт в браузере, чтобы проверить соединение.

| Добавление сервера | Выбор профиля | Активное соединение |
| :---: | :---: | :---: |
| ![Импорт ссылки сервера](docs/screenshots/add.png) | ![Профиль Demo и кнопка подключения](docs/screenshots/profile.png) | ![Статус и скорость передачи данных](docs/screenshots/connected.png) |

Снимки настольного интерфейса сделаны в демонстрационном режиме. Профиль Demo и показатели скорости приведены для примера.

### На Android

1. Откройте UWDT и вставьте ссылку в поле **«Ссылка сервера»**. Символы скрыты, поскольку в ссылке есть пароль.
2. Нажмите **«Подключить»**. Подтвердите создание VPN в системном окне Android.
3. Проверьте интернет в браузере. Для завершения сеанса нажмите **«Отключить»**.

В Beta 1 профиль не сохраняется на диске. Сохраните исходное сообщение со ссылкой на случай повторного ввода. Подписки по HTTPS, VLESS, вход в VK и исключения из туннеля доступны только в отдельных настольных сборках. [Возможности и ограничения Android](https://github.com/uslulu/uwdt/tree/25b5421b24b925530d0795cacdf9e6c1bc75b751/android).

## Если не получается

- **Поля сервера не заполнились.** Проверьте, что скопировали строку целиком, включая параметры после `?`. Не добавляйте кавычки.
- **Значок VPN появился, но сайты не открываются.** Проверьте доступность интернета без VPN и уточните у администратора, актуален ли профиль. На Android значок подтверждает создание интерфейса VPN.
- **Нужно сообщить об ошибке.** Укажите версию UWDT, систему и шаги для воспроизведения в [Issues](https://github.com/uslulu/uwdt/issues/new). На компьютере откройте «Настройки» → «Отчёт». Перед публикацией удалите пароли, ссылки доступа, имя устройства и личные данные.

## Как это работает

В режиме WDTT приложение передаёт трафик WireGuard через VK TURN на ваш VPS с `wdtt-server`. В интернет трафик выходит с VPS. На компьютере можно настроить исключения для адресов и доменов, включить «Россия напрямую» и импортировать профили VLESS через Xray.

После трёх последовательных ошибок получения данных TURN UWDT пробует новую ссылку VK WorkSpace в текущем сеансе. Сохранённые в профиле ссылки не меняются. [Подробности релиза](https://github.com/uslulu/uwdt/releases/tag/v1.11.0).

## Запуск на Linux

Скачайте `UWDT-linux-amd64.tar.gz` из [релизов](https://github.com/uslulu/uwdt/releases) и распакуйте архив. Для запуска нужны WebKitGTK 4.1 и `wireguard-tools`:

```bash
# Ubuntu/Debian
sudo apt install wireguard-tools libwebkit2gtk-4.1-0

# Arch
sudo pacman -S wireguard-tools webkit2gtk-4.1
```

Для настройки прав на управление интерфейсом изучите [скрипт настройки sudoers](assets/install-sudoers.sh) и согласуйте разрешения с администратором системы.

## Формат ссылки WDTT

```
wdtt://<IP>:<DTLS_PORT>:<WG_PORT>:<PROXY_PORT>:<PASSWORD>[:<HASH1>,<HASH2>,...][#название]
```

- Поля 1–5 обязательны
- Хеши — опциональны, через запятую, до 4 штук
- `#название` — опциональный псевдоним сервера

Пример:
```
wdtt://192.0.2.1:56000:56001:0:mypassword:AbCdEfGh,XyZ12345#Мой сервер
```

Вставить ссылку можно через кнопку `+` или просто **Ctrl+V** в любом месте окна.



---

## Сборка из исходников

Для настольной версии 1.11.0 используйте тег [v1.11.0](https://github.com/uslulu/uwdt/tree/v1.11.0). Для Android Beta 1 см. [отдельную инструкцию](https://github.com/uslulu/uwdt/tree/25b5421b24b925530d0795cacdf9e6c1bc75b751/android#сборка).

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
