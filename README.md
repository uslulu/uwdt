<p align="center"><img src="assets/icons/icon.png" width="92" alt="Логотип UWDT"></p>
<h1 align="center">UWDT</h1>

<p align="center">VPN-клиент для Windows, macOS, Linux и Android (бета)</p>
<p align="center"><a href="https://github.com/uslulu/uwdt/releases/latest">Последний релиз</a> · <a href="docs/guide.md">Руководство</a> · <a href="docs/build.md">Сборка</a></p>

UWDT подключается к вашему серверу WDTT через VK TURN. На компьютере также доступны профили VLESS и исключения из туннеля.

## Первое подключение

1. Получите у администратора ссылку `wdtt://` или `qwdtt://config?`. Она содержит пароль. Не публикуйте её.
2. На компьютере нажмите **+**, вставьте ссылку и выберите **«Добавить сервер»**. На Android вставьте её в поле **«Ссылка сервера»**.
3. Нажмите кнопку питания на компьютере или **«Подключить»** на Android. Если система запросит разрешение на создание VPN, подтвердите его.

Если оставить ссылки на звонки пустыми, UWDT сам создаст ссылку VK WorkSpace.

## Лицензия

UWDT основан на PWDTT (luminescq) и распространяется по [GPL-3.0](LICENSE).

Сторонние компоненты:
- [Xray-core](https://github.com/XTLS/Xray-core) — MPL-2.0 (подключение по подпискам VLESS).
- Шрифт флагов стран из [country-flag-emoji-polyfill](https://github.com/talkjs/country-flag-emoji-polyfill) (MIT); изображения флагов — [Twemoji](https://github.com/jdecked/twemoji), CC-BY 4.0.
