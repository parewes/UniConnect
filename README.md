# UniConnect

**One app for everything VPN on Windows, macOS and Linux**: Xray and sing-box cores, TUN mode, Zapret (Discord/YouTube unblocking without a server), Cloudflare WARP, a built-in traffic panel and per-app routing.

[Русский ниже](#русский)

<p align="center">
  <img src="docs/screenshots/home.png" width="49%" alt="Home">
  <img src="docs/screenshots/settings.png" width="49%" alt="Settings">
</p>

> ⚠️ Early test version. It works for the author, but it has had little testing on other computers. Bug reports are welcome in [Issues](../../issues).

## Download

| System | Download |
|---|---|
| **Windows 10/11** | [uniconnect-windows-setup.exe](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-setup.exe) |
| **macOS** Apple Silicon (M1–M4) | [uniconnect-macos-arm64.dmg](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-macos-arm64.dmg) |
| **macOS** Intel | [uniconnect-macos-intel.dmg](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-macos-intel.dmg) |
| **Ubuntu / Debian / Mint** x64 | [uniconnect-linux-x64.deb](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-x64.deb) |
| **Ubuntu / Debian** ARM64 | [uniconnect-linux-arm64.deb](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-arm64.deb) |
| **Any Linux** x64 | [uniconnect-linux-x64.AppImage](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-x64.AppImage) |

All files: **[Releases](../../releases/latest)**.

### Windows

1. Download and run `uniconnect-windows-setup.exe`.
2. Windows SmartScreen may say *“Windows protected your PC”*: the installer is not code-signed. Click **More info → Run anyway**.
3. In the app: **Settings → Cores → Download / update all** (once).
4. Paste your subscription link or a `vless://` / `hysteria2://` / … link and press the connect button.

### macOS (Apple Silicon and Intel)

1. Download `uniconnect-macos-arm64.dmg` (M1–M4) or `uniconnect-macos-intel.dmg` (Intel), open it and drag **UniConnect** to **Applications**.
2. The app is not notarized by Apple, so macOS says it *“is damaged”* or *“can't be opened”*. Run once in Terminal: `xattr -cr /Applications/UniConnect.app`, then open it normally.
3. **Settings → Cores → Download / update all**. For TUN mode press **Allow TUN** on the home screen and enter your Mac password once (it gives the cores the rights to create the tunnel; repeat after updating cores).

### Linux (x64 and arm64)

- **.deb** (Ubuntu, Debian, Mint): double-click it or `sudo apt install ./uniconnect-linux-x64.deb`. UniConnect appears in the app menu.
- **AppImage** (x64, any distro): `chmod +x uniconnect-linux-x64.AppImage && ./uniconnect-linux-x64.AppImage` (needs `libfuse2`).
- **portable.tar.gz**: unpack anywhere and run `./uniconnect`.
- System proxy is set for GNOME and KDE; on other desktops use TUN. **Allow TUN** asks for your password via `pkexec` and gives the cores `cap_net_admin`.

On macOS and Linux the Zapret tab, kill switch and AmneziaWG are not available yet (they are Windows-only). Settings are stored in `~/Library/Application Support/UniConnect` (macOS) or `~/.config/uniconnect` (Linux).

### Windows details

The installer puts the app into `%LOCALAPPDATA%\Programs\UniConnect`, downloads the app window (Electron, ~110 MB) and creates Start menu and desktop shortcuts. Uninstall via *Settings → Apps* or `Uninstall UniConnect.exe`.

## Features

- **Windows, macOS, Linux**: one code base; the same window, panel and settings everywhere.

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
- **Reset app**: one button at the bottom of Settings returns UniConnect to a fresh install.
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

The installer can be built on Linux or Windows (Git Bash). For a full build put the Zapret bundle into `zapret/` first (see [zapret/README.md](zapret/README.md)). A GitHub Actions workflow builds and publishes the installer automatically when you push a tag like `v0.8.0`: the Windows installer, macOS `.dmg` (arm64, x64) and Linux `.deb` / AppImage / `.tar.gz` (x64, arm64).

macOS / Linux packages: `./packaging/package-unix.sh <darwin|linux> <arm64|x64>` (the `.dmg` has to be built on a Mac). For development you can also run `cd app && node server.js` and open http://127.0.0.1:17890 in a browser.

Portable run without installing: `Запустить.bat` (asks for admin rights and downloads the app window once).

## Project structure

```
app/          Node.js backend (cores, routing, Zapret, WARP, stats) and the UI (renderer/)
launcher/     Electron shell and its download script
packaging/    macOS and Linux packaging script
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

**UniConnect — одно приложение для VPN в Windows, macOS и Linux**: ядра Xray и sing-box, режим TUN, Zapret (обход блокировок Discord и YouTube без сервера), Cloudflare WARP, встроенная панель трафика и маршрутизация по приложениям.

> ⚠️ Ранняя тестовая версия. О найденных ошибках пишите в [Issues](../../issues): что делали, что ожидали, и журнал из программы (вкладка «Логи» → «Копировать»).

### Как установить

| Система | Скачать |
|---|---|
| **Windows 10/11** | [uniconnect-windows-setup.exe](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-setup.exe) |
| **macOS** Apple Silicon (M1–M4) | [uniconnect-macos-arm64.dmg](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-macos-arm64.dmg) |
| **macOS** Intel | [uniconnect-macos-intel.dmg](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-macos-intel.dmg) |
| **Ubuntu / Debian / Mint** x64 | [uniconnect-linux-x64.deb](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-x64.deb) |
| **Ubuntu / Debian** ARM64 | [uniconnect-linux-arm64.deb](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-arm64.deb) |
| **Any Linux** x64 | [uniconnect-linux-x64.AppImage](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-linux-x64.AppImage) |

Все файлы: **[Releases](../../releases/latest)**.

**Windows:**

1. Скачайте и запустите `uniconnect-windows-setup.exe`.
2. Если Windows покажет «Windows защитил ваш компьютер»: у установщика нет платной подписи. Нажмите **Подробнее → Выполнить в любом случае**.
3. В программе один раз: **Настройки → Ядра → «Скачать / обновить всё»**.
4. Вставьте ссылку подписки или ссылку `vless://`, `hysteria2://` и т. п. и нажмите кнопку подключения.

**macOS:** скачайте `.dmg` (`arm64` — для M1–M4, `intel` — для Intel), перетащите UniConnect в «Программы». Программа не заверена Apple, поэтому один раз выполните в Терминале `xattr -cr /Applications/UniConnect.app`. Для TUN нажмите на главной **«Разрешить TUN»** и введите пароль Mac.

**Linux:** `.deb` для Ubuntu/Debian/Mint (двойной щелчок или `sudo apt install ./uniconnect-linux-x64.deb`), AppImage для любого дистрибутива (`chmod +x` и запустить) или `portable.tar.gz` (распаковать, запустить `./uniconnect`). Системный прокси ставится в GNOME и KDE, в остальных средах используйте TUN; «Разрешить TUN» спросит пароль через `pkexec`.

На macOS и Linux пока нет вкладки Zapret, аварийного отключения и AmneziaWG — они только для Windows.

Язык меняется в **Настройки → Оформление** (по умолчанию английский).

### Что умеет

- Протоколы VLESS (REALITY, XHTTP, WS, gRPC), VMess, Trojan, Shadowsocks, Hysteria2, TUIC, WireGuard, AmneziaWG.
- Подписки: списки ссылок, base64 и **JSON-подписки** (готовые конфиги Xray или sing-box, как в v2rayN, Happ, INCY).
- TUN или системный прокси, раздача по локальной сети.
- Готовые профили маршрутизации и свои профили; правила для отдельных программ и игр.
- Вкладка Zapret с автоподбором стратегии, кнопка WARP, автоподключение, запуск вместе с Windows в трей.
- Встроенная панель (скорость, соединения, правила, журнал) и веб-панель в браузере.
- Аварийное отключение (kill switch), честный пинг UDP-серверов, резервная копия настроек и полный сброс приложения.

### Конфиденциальность

Нет аккаунтов, телеметрии и аналитики. Ваши серверы, подписки и настройки хранятся только у вас в папке `config` и в репозиторий не попадают.
