# UniConnect

**One app for everything VPN on Windows, macOS, Linux and Android.** Its own core **UniConnect Core** (sing-box + Xray + mihomo in one process) runs every popular protocol and subscription format, with TUN mode, per-app and per-service routing, Zapret, Cloudflare WARP and a built-in traffic panel.

[Русский ниже](#русский)

<p align="center">
  <img src="docs/screenshots/home.png" width="49%" alt="Home">
  <img src="docs/screenshots/settings.png" width="49%" alt="Settings">
</p>

> Bug reports and ideas are welcome in [Issues](../../issues): what you did, what you expected, and the log from the app (Logs tab → Copy).

## Download

| System | Download |
|---|---|
| **Windows 10/11** | [uniconnect-windows-setup.exe](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-setup.exe) |
| **macOS** Apple Silicon (M1–M4) | [uniconnect-macos-arm64.dmg](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-macos-arm64.dmg) |
| **macOS** Intel | [uniconnect-macos-intel.dmg](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-macos-intel.dmg) |
| **Ubuntu / Debian / Mint** x64 | [uniconnect-linux-x64.deb](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-x64.deb) |
| **Ubuntu / Debian** ARM64 | [uniconnect-linux-arm64.deb](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-arm64.deb) |
| **Any Linux** x64 | [uniconnect-linux-x64.AppImage](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-x64.AppImage) |
| **Android** 7+ / **Meta Quest** (arm64) — beta | [uniconnect-android-arm64.apk](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-android-arm64.apk) |

The core is already inside every installer — nothing else to download.

### UniConnect Core on its own

The core is a separate project: **[parewes/uniconnect-core](https://github.com/parewes/uniconnect-core)** — sing-box + Xray + mihomo in one binary for Windows, macOS, Linux and OpenWrt (servers, routers, scripts). Downloads, usage and config format are there.

### Windows

1. Download and run `uniconnect-windows-setup.exe`.
2. Windows SmartScreen may say *“Windows protected your PC”*: the installer is not code-signed. Click **More info → Run anyway**.
3. On the first start a short setup asks your country and which services should go through VPN.
4. Paste your subscription link or a key (`vless://`, `hysteria2://`, `vpn://`, a WireGuard/AmneziaWG config, …) and press the connect button.

The installer puts the app into `%LOCALAPPDATA%\Programs\UniConnect` and creates Start menu and desktop shortcuts. Uninstall via *Settings → Apps* or `Uninstall UniConnect.exe`.

### macOS (Apple Silicon and Intel)

1. Download `uniconnect-macos-arm64.dmg` (M1–M4) or `uniconnect-macos-intel.dmg` (Intel), open it and drag **UniConnect** to **Applications**.
2. The app is not notarized by Apple, so macOS says it *“is damaged”* or *“can't be opened”*. Run once in Terminal: `xattr -cr /Applications/UniConnect.app`, then open it normally.
3. For TUN mode press **Allow TUN** on the home screen and enter your Mac password once.

### Linux (x64 and arm64)

- **.deb** (Ubuntu, Debian, Mint): double-click it or `sudo apt install ./uniconnect-linux-x64.deb`.
- **AppImage** (x64, any distro): `chmod +x uniconnect-linux-x64.AppImage && ./uniconnect-linux-x64.AppImage` (needs `libfuse2`).
- **portable.tar.gz**: unpack anywhere and run `./uniconnect`.
- System proxy is set for GNOME and KDE; on other desktops use TUN. **Allow TUN** asks for your password via `pkexec` and gives the core `cap_net_admin`.

Zapret and the kill switch are Windows-only for now. Settings are stored in `~/Library/Application Support/UniConnect` (macOS) or `~/.config/uniconnect` (Linux).

### Android and Meta Quest (beta)

A simpler app with the same core: subscriptions and keys (also QR from an image), all protocols, server ping, routing presets («Russia direct» and others), and choosing which apps go through the VPN. No Zapret and WARP. **Beta: not yet tested on a real device** — reports are welcome.

- Phone: open `uniconnect-android-arm64.apk` and allow installing from this source.
- Meta Quest 3: enable developer mode in the Meta Horizon app, connect the headset to a PC and install with SideQuest or `adb install -r uniconnect-android-arm64.apk`. The app is in **Library → Unknown sources**.

## What's new in 1.0

- **UniConnect Core**: sing-box, Xray and mihomo in one process — one connect button for every server, no bridges between programs.
- **All protocols**: VLESS (REALITY, Vision, XHTTP, mKCP, WebSocket, gRPC, HTTPUpgrade, XDRIVE, VLESS Encryption), VMess, Trojan, Shadowsocks (+ ShadowTLS, obfs, v2ray-plugin), Hysteria v1/v2, TUIC v4/v5, WireGuard, **AmneziaWG on every OS**, AnyTLS, SSR, Snell, Mieru, Sudoku, SSH, MASQUE, TrustTunnel, OpenVPN (`.ovpn`), SOCKS/HTTP.
- **One subscription field for every format**: link lists, base64, Clash/mihomo YAML, Xray and sing-box JSON, WireGuard/AmneziaWG configs, Amnezia `vpn://` keys. Missing servers (e.g. AmneziaWG) are fetched from the Clash format automatically.
- **Service sets** in Routing: AI (ChatGPT, Claude, Gemini, … or all at once), games, video, social, messengers, countries (RU, PL, US, …), ads — each one direct, via VPN, via a specific server, or blocked.
- **Per-app server**: any app or app folder (Valorant + Riot, Discord, Roblox, …) through its own server.
- **Telegram**: add the UniConnect proxy to Telegram in one click; MTProto links from subscriptions.
- Honest ping and auto-select (real request through each server), TLS fingerprint of your default browser, subscription auto-update with expiry warnings and HWID, geo database auto-update, first-run setup, exit-IP tile, customizable home screen, app icons that also change the shortcut.

## Features

- **Windows, macOS, Linux** from one code base.
- **TUN** (all traffic, own adapter) or **system proxy**, or local proxy only; LAN sharing.
- **Routing profiles** (Standard, Russia direct, Poland direct, Blocked only, Games direct, No ads, your own) and **service sets**.
- **Apps and games**: send each program or folder through VPN, proxy, direct or its own server; remote-access tools (SSH, RDP, AnyDesk, …) go direct.
- **Zapret tab**: bypass Discord/YouTube blocking locally, with automatic strategy selection (Windows).
- **Cloudflare WARP**, bridges (server chains), auto-connect with failover, start with the system to the tray.
- **Built-in panel**: live speed, connections, rules, logs; plus a web panel (zashboard / MetaCubeXD / Yacd).
- **Kill switch** (Windows Firewall), settings backup, full app reset, in-app updates.
- **8 languages** (system language by default), themes, 9 app icons.

<p align="center"><img src="docs/screenshots/panel.png" width="80%" alt="Panel"></p>

## Privacy

- No accounts, no telemetry, no analytics. UniConnect talks only to the servers you add, to GitHub (core and Zapret downloads) and, if you turn on WARP, to Cloudflare.
- Your servers, subscriptions and settings are stored only on your computer, in the `config` folder next to the app. They are never part of this repository (see `.gitignore`).
- The “settings backup” file can contain your server keys if you tick “Include servers”. Don't share that file.

## Build from source

Requirements: Node.js 20+ (tests), Go 1.24+ (installer and launcher), Python 3. The core is built in its own repository, [uniconnect-core](https://github.com/parewes/uniconnect-core).

```bash
cd app && node --test          # tests
# core: download uniconnect-core-<system> from github.com/parewes/uniconnect-core/releases into app/bin/uniconnect-core(.exe)
./installer/build.sh           # → dist/UniConnect-windows-setup.exe
```

The installer can be built on Linux or Windows (Git Bash). For a full build put the Zapret bundle into `zapret/` first (see [zapret/README.md](zapret/README.md)). A GitHub Actions workflow builds everything when you push a tag like `v1.0.0`: it takes UniConnect Core from the latest [uniconnect-core](https://github.com/parewes/uniconnect-core/releases/latest) release and builds the Windows installer, macOS `.dmg` (arm64, x64) and Linux `.deb` / AppImage / `.tar.gz` (x64, arm64) with the core inside.

macOS / Linux packages: `./packaging/package-unix.sh <darwin|linux> <arm64|x64>` (the `.dmg` has to be built on a Mac). For development you can also run `cd app && node server.js` and open http://127.0.0.1:17890 in a browser.

Portable run without installing: `Запустить.bat` (asks for admin rights and downloads the app window once).

## Project structure

```
app/          Node.js backend (routing, subscriptions, Zapret, WARP, stats) and the UI (renderer/)
launcher/     Electron shell and its download script
packaging/    macOS and Linux packaging script
installer/    Go sources: UniConnect-windows-setup.exe and the UniConnect.exe launcher
zapret/       Zapret bundle (downloaded, not in git)
config/       your settings and servers (created on first run, not in git)
runtime/      downloaded cores, geo databases, Electron (not in git)
```

## Credits

[sing-box](https://github.com/SagerNet/sing-box) · [Xray-core](https://github.com/XTLS/Xray-core) · [mihomo](https://github.com/MetaCubeX/mihomo) · [Zapret](https://github.com/bol-van/zapret) and the [Flowseal bundle](https://github.com/Flowseal/zapret-discord-youtube) · [Wintun](https://www.wintun.net/) · [Electron](https://www.electronjs.org/) · [zashboard](https://github.com/Zephyruso/zashboard) · [MetaCubeXD](https://github.com/MetaCubeX/metacubexd) · flag images rendered from [Noto Color Emoji](https://github.com/googlefonts/noto-emoji) (OFL).

UniConnect Core is built from these projects' sources and keeps their licenses (sing-box and Xray-core: GPL-3.0, mihomo: GPL-3.0); Zapret is downloaded from its official releases.

## Disclaimer

UniConnect is a client: it doesn't provide VPN servers. Use it in line with the laws of your country and the rules of your server provider.

## License

[MIT](LICENSE)

---

## Русский

**UniConnect — одно приложение для VPN в Windows, macOS, Linux и Android.** Своё ядро **UniConnect Core** (sing-box + Xray + mihomo в одном процессе) запускает все популярные протоколы и форматы подписок: режим TUN, маршрутизация по программам и сервисам, Zapret, Cloudflare WARP и встроенная панель трафика.

> Об ошибках и идеях пишите в [Issues](../../issues): что делали, что ожидали, и журнал из программы (вкладка «Логи» → «Копировать»).

### Как установить

| Система | Скачать |
|---|---|
| **Windows 10/11** | [uniconnect-windows-setup.exe](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-setup.exe) |
| **macOS** Apple Silicon (M1–M4) | [uniconnect-macos-arm64.dmg](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-macos-arm64.dmg) |
| **macOS** Intel | [uniconnect-macos-intel.dmg](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-macos-intel.dmg) |
| **Ubuntu / Debian / Mint** x64 | [uniconnect-linux-x64.deb](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-x64.deb) |
| **Ubuntu / Debian** ARM64 | [uniconnect-linux-arm64.deb](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-arm64.deb) |
| **Любой Linux** x64 | [uniconnect-linux-x64.AppImage](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-x64.AppImage) |
| **Android** 7+ / **Meta Quest** (arm64) — бета | [uniconnect-android-arm64.apk](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-android-arm64.apk) |

Ядро уже внутри установщика, отдельно ничего скачивать не нужно. **Ядро отдельно** — это отдельный проект [parewes/uniconnect-core](https://github.com/parewes/uniconnect-core): файлы под Windows, Linux (x64, ARM64, ARMv7), macOS и OpenWrt (mips, mipsle) и инструкция там.

**Windows:**

1. Скачайте и запустите `uniconnect-windows-setup.exe`.
2. Если Windows покажет «Windows защитил ваш компьютер»: у установщика нет платной подписи. Нажмите **Подробнее → Выполнить в любом случае**.
3. При первом запуске короткий мастер спросит страну и какие сервисы пускать через VPN.
4. Вставьте ссылку подписки или ключ (`vless://`, `hysteria2://`, `vpn://`, конфиг WireGuard/AmneziaWG и т. п.) и нажмите кнопку подключения.

**macOS:** скачайте `.dmg` (`arm64` — для M1–M4, `intel` — для Intel), перетащите UniConnect в «Программы». Программа не заверена Apple, поэтому один раз выполните в Терминале `xattr -cr /Applications/UniConnect.app`. Для TUN нажмите на главной **«Разрешить TUN»** и введите пароль Mac.

**Linux:** `.deb` для Ubuntu/Debian/Mint (двойной щелчок или `sudo apt install ./uniconnect-linux-x64.deb`), AppImage для любого дистрибутива (`chmod +x` и запустить) или `portable.tar.gz` (распаковать, запустить `./uniconnect`). Системный прокси ставится в GNOME и KDE, в остальных средах используйте TUN; «Разрешить TUN» спросит пароль через `pkexec`.

**Android и Meta Quest (бета):** упрощённая версия с тем же ядром — подписки и ключи (и QR-код из картинки), все протоколы, пинг, готовые профили маршрутизации («Россия напрямую» и др.), выбор приложений, которые идут через VPN. Без Zapret и WARP. **Бета: на настоящем устройстве ещё не проверялась** — пишите, если что-то не работает. На телефоне откройте `uniconnect-android-arm64.apk` и разрешите установку. На Quest 3 включите режим разработчика в приложении Meta Horizon, подключите шлем к ПК и установите через SideQuest или `adb install -r uniconnect-android-arm64.apk`; приложение будет в **Библиотека → Неизвестные источники**.

Zapret и аварийное отключение пока только в Windows. Язык по умолчанию — как в системе, меняется в **Настройки → Оформление**.

### Что нового в 1.0

- **Своё ядро UniConnect Core**: sing-box, Xray и mihomo в одном процессе — одна кнопка для любого сервера, без мостов между программами.
- **Все протоколы**: VLESS (REALITY, Vision, XHTTP, mKCP, WebSocket, gRPC, HTTPUpgrade, XDRIVE, VLESS Encryption), VMess, Trojan, Shadowsocks (+ ShadowTLS, obfs, v2ray-plugin), Hysteria v1/v2, TUIC v4/v5, WireGuard, **AmneziaWG на всех системах**, AnyTLS, SSR, Snell, Mieru, Sudoku, SSH, MASQUE, TrustTunnel, OpenVPN (`.ovpn`), SOCKS/HTTP.
- **Любые подписки в одном поле**: списки ссылок, base64, Clash/mihomo YAML, JSON Xray и sing-box, конфиги WireGuard/AmneziaWG, ключи Amnezia `vpn://`. Чего нет в ссылках (например, AmneziaWG), программа сама берёт из формата Clash.
- **Наборы** в маршрутизации: нейросети (ChatGPT, Claude, Gemini… или все сразу), игры, видео, соцсети, мессенджеры, страны (RU, PL, US…), реклама — напрямую, через VPN, через конкретный сервер или блок.
- **Свой сервер для программ и папок** (Valorant + Riot, Discord, Roblox…).
- **Telegram**: прокси UniConnect добавляется в Telegram одной кнопкой; MTProto-ссылки из подписок.
- Честный пинг и автовыбор (настоящий запрос через каждый сервер), TLS-отпечаток вашего браузера, автообновление подписок с напоминанием об окончании и HWID, автообновление гео-баз, мастер первого запуска, плитка «Мой IP», настраиваемая главная, иконка программы меняет и ярлык.

### Конфиденциальность

Нет аккаунтов, телеметрии и аналитики. Ваши серверы, подписки и настройки хранятся только у вас и в репозиторий не попадают.
