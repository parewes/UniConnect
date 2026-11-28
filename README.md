# UniConnect

**One app for everything VPN on Windows**: Xray and sing-box cores, TUN mode, Zapret (Discord/YouTube unblocking without a server), Cloudflare WARP, a built-in traffic panel and per-app routing.

[Русский ниже](#русский)

<p align="center">
  <img src="docs/screenshots/home.png" width="49%" alt="Home">
  <img src="docs/screenshots/settings.png" width="49%" alt="Settings">
</p>

> ⚠️ Early test version. It works for the author, but it has had little testing on other computers. Bug reports are welcome in [Issues](../../issues).

## Download

1. Open **[Releases](../../releases)** and download `UniConnect-setup-<version>.zip`.
2. Unpack it and run `UniConnect-windows-setup.exe`.
3. Windows SmartScreen may say *“Windows protected your PC”*: the installer is not code-signed. Click **More info → Run anyway**.
4. In the app: **Settings → Cores → Download / update all** (once).
5. Paste your subscription link or a `vless://` / `hysteria2://` / … link and press the connect button.

The installer puts the app into `%LOCALAPPDATA%\Programs\UniConnect`, downloads the app window (Electron, ~110 MB) and creates Start menu and desktop shortcuts. Uninstall via *Settings → Apps* or `Uninstall UniConnect.exe`.

## Features

- **Protocols**: VLESS (REALITY, XHTTP, WS, gRPC), VMess, Trojan, Shadowsocks, Hysteria2, TUIC, WireGuard, AmneziaWG.
- **Subscriptions**: plain link lists, base64, and **JSON subscriptions** (full Xray / sing-box configs, like v2rayN, Happ, INCY). Routing rules from a JSON subscription are saved as a separate profile.
- **TUN** (all traffic, own `tun_uniconnect` adapter) or **system proxy**; LAN sharing.
- **Routing profiles**: Standard, Russia direct, Poland direct, Blocked only, Games direct, No ads — plus your own saved profiles.
- **Apps and games** (like INCY): pick installed apps and games, send each one through VPN, proxy or direct.
- **Zapret tab**: bypass Discord/YouTube blocking locally, with automatic strategy selection.
- **Cloudflare WARP**: on/off button, “over your server” or “WARP only”.
- **Built-in panel**: live speed chart, connections, rules, logs. Also a **web panel** (zashboard / MetaCubeXD / Yacd) in the browser, like Karing.
- **Auto-connect** with server selection and failover, **start with Windows** to the tray.
- **Kill switch**: blocks traffic through Windows Firewall if the VPN drops on its own.
- **Real ping** for UDP servers (Hysteria2, TUIC, WireGuard).
- **Settings backup**: export and import everything to one file.
- **8 languages** (English, Русский, Українська, Polski, Deutsch, Español, Türkçe, 中文), 9 app icons, themes.

<p align="center"><img src="docs/screenshots/panel.png" width="80%" alt="Panel"></p>

## Privacy

- No accounts, no telemetry, no analytics. UniConnect talks only to the servers you add, to GitHub (core and Zapret downloads) and, if you turn on WARP, to Cloudflare.
- Your servers, subscriptions and settings are stored only on your computer, in the `config` folder next to the app. They are never part of this repository (see `.gitignore`).
- The “settings backup” file can contain your server keys if you tick “Include servers”. Don't share that file.

## Build from source

Requirements: Node.js 20+ (tests), Go 1.22+ (installer and launcher), Python 3.

```bash
cd app && node --test          # tests
./installer/build.sh           # → dist/UniConnect-windows-setup.exe
```

The installer can be built on Linux or Windows (Git Bash). For a full build put the Zapret bundle into `zapret/` first (see [zapret/README.md](zapret/README.md)). A GitHub Actions workflow builds and publishes the installer automatically when you push a tag like `v0.7.4`.

Portable run without installing: `Запустить.bat` (asks for admin rights and downloads the app window once).

## Project structure

```
app/          Node.js backend (cores, routing, Zapret, WARP, stats) and the UI (renderer/)
launcher/     Electron shell and its download script
installer/    Go sources: UniConnect-windows-setup.exe and the UniConnect.exe launcher
zapret/       Zapret bundle (downloaded, not in git)
config/       your settings and servers (created on first run, not in git)
runtime/      downloaded cores, geo databases, Electron (not in git)
```

## Credits

[Xray-core](https://github.com/XTLS/Xray-core) · [sing-box](https://github.com/SagerNet/sing-box) · [Zapret](https://github.com/bol-van/zapret) and the [Flowseal bundle](https://github.com/Flowseal/zapret-discord-youtube) · [Wintun](https://www.wintun.net/) · [Electron](https://www.electronjs.org/) · [zashboard](https://github.com/Zephyruso/zashboard) · [MetaCubeXD](https://github.com/MetaCubeX/metacubexd) · flag images rendered from [Noto Color Emoji](https://github.com/googlefonts/noto-emoji) (OFL).

Cores and Zapret are downloaded from their official releases and keep their own licenses.

## Disclaimer

UniConnect is a client: it doesn't provide VPN servers. Use it in line with the laws of your country and the rules of your server provider.

## License

[MIT](LICENSE)

---

## Русский

**UniConnect — одно приложение для VPN в Windows**: ядра Xray и sing-box, режим TUN, Zapret (обход блокировок Discord и YouTube без сервера), Cloudflare WARP, встроенная панель трафика и маршрутизация по приложениям.

> ⚠️ Ранняя тестовая версия. О найденных ошибках пишите в [Issues](../../issues): что делали, что ожидали, и журнал из программы (вкладка «Логи» → «Копировать»).

### Как установить

1. Откройте **[Releases](../../releases)** и скачайте `UniConnect-setup-<версия>.zip`.
2. Распакуйте и запустите `UniConnect-windows-setup.exe`.
3. Если Windows покажет «Windows защитил ваш компьютер»: у установщика нет платной подписи. Нажмите **Подробнее → Выполнить в любом случае**.
4. В программе один раз: **Настройки → Ядра → «Скачать / обновить всё»**.
5. Вставьте ссылку подписки или ссылку `vless://`, `hysteria2://` и т. п. и нажмите кнопку подключения.

Язык меняется в **Настройки → Оформление** (по умолчанию английский).

### Что умеет

- Протоколы VLESS (REALITY, XHTTP, WS, gRPC), VMess, Trojan, Shadowsocks, Hysteria2, TUIC, WireGuard, AmneziaWG.
- Подписки: списки ссылок, base64 и **JSON-подписки** (готовые конфиги Xray или sing-box, как в v2rayN, Happ, INCY).
- TUN или системный прокси, раздача по локальной сети.
- Готовые профили маршрутизации и свои профили; правила для отдельных программ и игр.
- Вкладка Zapret с автоподбором стратегии, кнопка WARP, автоподключение, запуск вместе с Windows в трей.
- Встроенная панель (скорость, соединения, правила, журнал) и веб-панель в браузере.
- Аварийное отключение (kill switch), честный пинг UDP-серверов, резервная копия настроек.

### Конфиденциальность

Нет аккаунтов, телеметрии и аналитики. Ваши серверы, подписки и настройки хранятся только у вас в папке `config` и в репозиторий не попадают.
