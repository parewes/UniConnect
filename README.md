<h1 align="center">UniConnect — VPN-клиент для Windows, macOS и Linux</h1>

<p align="center">UniConnect is a free, open-source VPN client: VLESS Reality, Hysteria2, TUIC, WireGuard, AmneziaWG, Shadowsocks and subscriptions in one app.</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/hero-dark.jpg">
    <img src="docs/screenshots/hero-light.jpg" alt="UniConnect — один клиент для любого VPN" width="100%">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-setup.exe"><img src="https://img.shields.io/badge/%D0%A1%D0%BA%D0%B0%D1%87%D0%B0%D1%82%D1%8C%20%D0%B4%D0%BB%D1%8F%20Windows-v2.1.0-7c8cff?style=for-the-badge&logo=windows11&logoColor=white" alt="Скачать для Windows" height="40"></a>
</p>

<p align="center">
  <a href="https://github.com/parewes/UniConnect/releases/latest"><img src="https://img.shields.io/github/v/release/parewes/UniConnect?style=flat-square&color=7c8cff&label=release" alt="release"></a>
  <a href="https://github.com/parewes/UniConnect/releases"><img src="https://img.shields.io/github/downloads/parewes/UniConnect/total?style=flat-square&color=34d399&label=downloads" alt="downloads"></a>
  <img src="https://img.shields.io/badge/Windows-10%20%7C%2011-0078D4?style=flat-square&logo=windows11&logoColor=white" alt="Windows 10/11">
  <a href="https://t.me/uniconnect_app"><img src="https://img.shields.io/badge/Telegram-uniconnect__app-26A5E4?style=flat-square&logo=telegram&logoColor=white" alt="Telegram"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-94a3b8?style=flat-square" alt="MIT"></a>
</p>

<p align="center"><b>Русский</b> · <a href="#english">English</a></p>

---

**UniConnect** — клиент для VPN-серверов: вставили подписку, нажали кнопку — работает. Внутри собственное ядро **[UniConnect Core](https://github.com/parewes/uniconnect-core)** на Go: сервер из 3x-ui, Remnawave, Marzban, Happ, INCY или Clash подключается одной кнопкой — без мостов между программами.

> Это ветка `native-2.1`: UniConnect 2.1.0 с новым ядром, в котором нет sing-box, Xray и mihomo. Выпуска ещё не было, ссылки на скачивание ниже ведут на прежнюю сборку 2.1.0. Что изменилось — в [CHANGELOG.md](CHANGELOG.md), как поставить и вернуться назад — в [docs/UPDATE.md](docs/UPDATE.md).

## ✨ Что умеет

<table>
<tr>
<td width="50%" valign="top">

**🔌 Любые серверы и подписки**<br>
VLESS (Reality, Vision, XHTTP, gRPC, WS), VMess, Trojan, Shadowsocks, Hysteria 2, TUIC, WireGuard, **AmneziaWG**, AnyTLS, NaiveProxy, SSH; в Core Full ещё OpenVPN, OpenConnect, IKEv2, L2TP и редкие протоколы. Подписки любого формата в одном поле: ссылки, base64, Clash YAML, JSON Xray и sing-box, ключи `vpn://`, файлы `.ovpn`.

</td>
<td width="50%" valign="top">

**⚡ Постоянный туннель**<br>
Ядро с TUN работает всё время, а сервер, протокол и авто-выбор переключаются **на лету**, без переподключения и разрывов. Подключение — мгновенное.

</td>
</tr>
<tr>
<td valign="top">

**🧩 Свой протокол «Авто»**<br>
Соберите группу из любых серверов и протоколов: **«Все вместе»** — нагрузка делится между ними, упавший сразу подменяется остальными; **«Самый быстрый»** — держится лучший.

</td>
<td valign="top">

**🧭 Маршруты по сервисам**<br>
Нейросети, игры, видео, соцсети, мессенджеры, страны, реклама — каждый набор напрямую, через VPN, через **конкретный сервер** или в блок. Сервисы ходят своим каналом и не зависят от основного VPN.

</td>
</tr>
<tr>
<td valign="top">

**📜 Профили провайдеров** <sup>новое</sup><br>
Правила маршрутизации вашего провайдера: `happ://routing/…`, JSON Xray и sing-box, правила Clash или список доменов. Действуют после вашего профиля и наборов, обновляются сами.

</td>
<td valign="top">

**🛡 Без утечек**<br>
Пока VPN включён, выйти в интернет прямо через сетевую карту программы не могут: внезапное падение ядра не покажет настоящий IP. Выбранные наборы не выходят в интернет и при выключенном VPN, остальное при этом работает. DNS при блокировке порта 53 сам переходит на DoT/DoH того же провайдера.

</td>
</tr>
<tr>
<td valign="top">

**🎮 Программы и игры**<br>
Все программы компьютера одним списком: установленные, портативные и из Microsoft Store, внутри — процессы, пути и причина, почему это одна программа. Справа выбирается набор: через VPN, напрямую, через свой сервер. Маршрут игры с античитом выбираете вы, а Zapret её пакеты не меняет никогда.

</td>
<td valign="top">

**☁️ WARP и Zapret**<br>
Cloudflare WARP поверх вашего сервера или отдельно — ключи создаются в программе. Zapret открывает Discord, YouTube и другие сервисы без сервера: собственный модуль ядра сам подбирает способ, запоминает его для каждой сети и при неудаче составляет новый. Telegram работает через WebSocket: прокси в самом Telegram не нужен.

</td>
</tr>
<tr>
<td valign="top">

**🎨 Оформление**<br>
11 тем, живые фоны, эффекты и три профиля под мощность компьютера — от «Слабого» без лишней нагрузки до «Мощного» со стеклом и бликами.

</td>
<td valign="top">

**🧠 Три ядра на выбор**<br>
Core Lite, Core Lite Adaptive (стандартное) и Core Full переключаются в настройках: видно размер, возможности и то, какие серверы в каком работают. Файл проверяется по сумме, а если новое ядро не запустилось, остаётся прежнее.

**📊 Панель и обновления**<br>
Скорость, соединения и правила в реальном времени, веб-панель. Новые версии ставятся из программы с проверкой контрольной суммы.

</td>
</tr>
</table>

## 🖼 Как выглядит

<table>
<tr>
<td width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/servers-dark.jpg"><img src="docs/screenshots/servers-light.jpg" alt="Серверы"></picture><p align="center"><sub>Серверы и подписки</sub></p></td>
<td width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/routing-dark.jpg"><img src="docs/screenshots/routing-light.jpg" alt="Наборы"></picture><p align="center"><sub>Наборы: каждый сервис — своим путём</sub></p></td>
</tr>
<tr>
<td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/providers-dark.jpg"><img src="docs/screenshots/providers-light.jpg" alt="Правила провайдеров"></picture><p align="center"><sub>Правила провайдеров</sub></p></td>
<td><img src="docs/screenshots/look-dark.jpg" alt="Оформление"><p align="center"><sub>Профили под мощность компьютера и темы</sub></p></td>
</tr>
</table>

## 📥 Скачать

| Система | Версия | Файл |
|---|---|---|
| **Windows 10/11** (x64) | **2.1.0** | [uniconnect-windows-setup.exe](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-setup.exe) · [zip](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-windows-x64.zip) |
| **Windows 11 ARM64** | **2.1.0** | [uniconnect-windows-arm64-setup.exe](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-arm64-setup.exe) · [zip](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-windows-arm64.zip) |
| **Linux** x64 / ARM64 | **2.1.0** | [x64.tar.gz](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-linux-x64.tar.gz) · [arm64.tar.gz](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-linux-arm64.tar.gz) |
| **macOS** Apple Silicon / Intel | **2.1.0** | [arm64.tar.gz](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-macos-arm64.tar.gz) · [x64.tar.gz](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-macos-x64.tar.gz) |
| Android 7+ / Meta Quest — бета | 1.0.0 | [uniconnect-android-arm64.apk](https://github.com/parewes/UniConnect/releases/download/v1.0.0/uniconnect-android-arm64.apk) |

Ядро уже внутри сборки, отдельно ничего скачивать не нужно. Версии для iPhone нет; версия 2.0 для Android выйдет позже.

**Linux и macOS (2.1)**: распакуйте архив, запустите `./UniConnect` (нужны права root для TUN: `sudo ./UniConnect`). Окно открывается в браузере по адресу `http://127.0.0.1:17890`. На macOS при первом запуске выполните `xattr -dr com.apple.quarantine UniConnect/`: сборка без подписи Apple. Zapret и «защита от утечек» работают только в Windows; WinDivert-драйвер Zapret есть только для x64, поэтому в сборке для Windows ARM64 Zapret не входит.

### Установка в Windows

1. Скачайте и запустите `uniconnect-windows-setup.exe`. Если UniConnect уже стоит, установщик обновит его, сохранив серверы и настройки.
2. Если появится «Windows защитил ваш компьютер» — у установщика нет платной подписи. Нажмите **Подробнее → Выполнить в любом случае**.
3. При первом запуске короткий мастер спросит, какой у вас компьютер, какой нужен стиль, вашу страну и какие сервисы пускать через VPN.
4. Вставьте ссылку подписки или ключ (`vless://`, `hysteria2://`, `vpn://`, конфиг WireGuard/AmneziaWG…) и нажмите кнопку подключения.

## 🆕 Что нового в 2.0

- **Программа переписана на Go**: без Electron, легче и быстрее запускается; окно — системный WebView2.
- **Постоянный туннель** и переключение серверов, авто-выбора и протоколов без переподключения.
- **Свой протокол «Авто»**: режимы «Все вместе» (балансировка с мгновенной заменой упавшего) и «Самый быстрый».
- **Канал сервисов**: маршруты идут своим сервером и не переезжают вместе с основным VPN.
- **Профили провайдеров**: Happ, INCY, Xray, sing-box, Clash и простые списки; правила из подписки (заголовок `routing`) подхватываются сами и ждут вашего включения.
- **Защита от утечек**: выбранные наборы (программы, сайты, адреса и их DNS) не выходят в интернет мимо VPN. VPN выключен или сервер недоступен — набор не работает, остальное работает как обычно.
- **DNS через DoT/DoH**, если обычный DNS заблокирован сетью; диагностика сама находит и чинит такие случаи.
- **Оформление**: профили «Слабый / Средний / Мощный», готовые наборы эффектов, спокойная анимация по умолчанию.
- **Обновления в программе** с проверкой SHA256 и автоматической установкой по желанию (не во время игры и не при включённом VPN); на ARM64 берётся сборка arm64.
- **Лаунчеры игр напрямую**: Epic Games, Steam, Battle.net, EA, Ubisoft, GOG, Riot, Rockstar и другие качают игры в обход VPN (процессы и домены загрузки, свой DNS), чтобы не терять скорость.
- **Игра запущена — окно прячется**: пока идёт игра, окно закрывается, а фоновые проверки серверов ставятся на паузу; VPN работает как раньше. Выключается в настройках.
- **Запуск до входа в Windows**: задача планировщика от SYSTEM поднимает VPN при загрузке, ещё до входа пользователя (Настройки → Запускать VPN при загрузке Windows).
- **Пинг сервера** — настоящий запрос через сервер, а не TCP-ответ: точечная проверка по значку у сервера показывает реальную задержку.
- **Подписки сворачиваются** в списке серверов; User-Agent подписок выставляется сам.
- **По умолчанию «Переключаться при сбое» выключено**: программа не меняет сервер за вашей спиной.

## 🧭 Что важнее: порядок маршрутов

«Защита от утечек» важнее всего списка: защищённый набор без VPN не пойдёт никуда, даже если ниже для него выбрано «Напрямую» или Zapret.

1. Домашняя сеть и исключённые маршруты — всегда мимо туннеля.
2. Наборы «Блокировать»: программы, сайты и адреса.
3. Исключения для доменов и зон.
4. Сервисы, которые обходит Zapret: мимо VPN идут и сама программа, и сайт, и адреса серверов. Telegram для Windows при этом идёт через WebSocket, как web.telegram.org: нужен режим TUN и хотя бы один сервер в списке (сам VPN можно не включать). Звонки через WebSocket не проходят.
5. Сайты и адреса наборов: сначала свои наборы, потом каталог. Отдельная нейросеть важнее «Всех нейросетей», а они важнее наборов «Google» и «Microsoft». Поэтому claude.ai из набора идёт через VPN и в браузере, который отправлен напрямую.
6. Программы наборов: свои, затем каталог. Списки адресов целых стран — после программ.
7. Лаунчеры игр, удалённый доступ, Tailscale и Radmin — если включено в настройках.
8. Ваш профиль, затем профили провайдеров.
9. Всё остальное: через VPN или напрямую, по выбранному режиму.

DNS каждого маршрута идёт тем же путём, что и сам маршрут. Если выбранный сервер пропал из подписки, маршрут временно идёт через общий VPN, а выбор сохраняется до возвращения сервера.

Проверить любой сайт можно в «Маршрутизация → Наборы → Куда пойдёт сайт»: ядро назовёт маршрут и правило.

## 🔒 Конфиденциальность

Нет аккаунтов, телеметрии и аналитики. Программа обращается только к вашим серверам, к GitHub (обновления, гео-базы, Zapret), если включить WARP — к Cloudflare, а если включить набор ChatGPT или «Все нейросети» — к сайту OpenAI за списком адресов голосового режима (только через маршрут, выбранный для ChatGPT). Если в Zapret включён сервис Telegram и прямой WebSocket закрыт, соединение Telegram идёт через Cloudflare на домены проекта [TG WS Proxy](https://github.com/Flowseal/tg-ws-proxy): переписку шифрует сам Telegram, посреднику виден только ваш IP. Этот запасной путь можно выключить. Серверы, подписки и настройки хранятся только на вашем компьютере.

## 🛠 Сборка из исходников

Нужны Go 1.27+ (для ядра), Python 3 и исходники [uniconnect-core](https://github.com/parewes/uniconnect-core) рядом с этим репозиторием.

```bash
cd desktop && go test ./...                          # тесты
cd ../installer && CORE_SRC=../../uniconnect-core ./build-go.sh
# → dist/: установщик, архив, manifest.json, SHA256SUMS
```

Сценарий собирает программу, три ядра, архив, установщик, `manifest.json` и `SHA256SUMS`; драйвер WinDivert он берёт из выпуска автора и сверяет суммы. Рядом с программой кладётся папка `licenses`: тексты лицензий ядра и всех библиотек, собранные по самой сборке.

```
desktop/       программа на Go: app/ (подключение, подписки, маршруты, WARP, Zapret), logic/ (конфиги ядра), cmd/ (окно)
app/renderer/  интерфейс (общий для окна и веб-панели)
installer/     установщик Windows
android/       версия для Android (бета)
```

Примеры подписки и списка программ — в [docs/examples](docs/examples/README.md). Перед отправкой изменений запустите `python3 scripts/clean.py`: он ищет в файлах ключи, ссылки на настоящие серверы и личные папки.

## 💬 Связь

Новости и тестовые сборки — в Telegram: **[@uniconnect_app](https://t.me/uniconnect_app)**. Об ошибках пишите в [Issues](../../issues): что делали, что ожидали, и журнал из программы (**Логи → Копировать**).

UniConnect — это клиент, серверов он не предоставляет. Пользуйтесь им по законам вашей страны и правилам вашего провайдера.

---

<a id="english"></a>

## English

**UniConnect** is a client for VPN servers: paste a subscription, press the button, done. It runs its own core, **[UniConnect Core](https://github.com/parewes/uniconnect-core)**, an engine written in Go without sing-box, Xray or mihomo inside (this is the branch `native-2.1`, not released yet; the downloads below are the build before), so any server from 3x-ui, Remnawave, Marzban, Happ, INCY or Clash connects with one button.

**Highlights**

- **Every protocol and subscription format**: VLESS (Reality, Vision, XHTTP, gRPC, WS), VMess, Trojan, Shadowsocks, Hysteria 1/2, TUIC, WireGuard, AmneziaWG, AnyTLS, NaiveProxy, SSH and more; link lists, base64, Clash YAML, Xray/sing-box JSON, `vpn://` keys.
- **Persistent tunnel**: the core with TUN keeps running; servers, protocols and auto-select switch on the fly, without reconnecting.
- **Custom “Auto” protocol**: group any servers and protocols — *all together* (load is shared, a failed one is replaced instantly) or *fastest*.
- **Per-service routing**: AI, games, video, social, messengers, countries, ads — each direct, via VPN, via a specific server or blocked, independent of the main VPN.
- **Provider rules** *(new)*: add your provider's routing rules — `happ://routing/…`, Xray or sing-box JSON, Clash rules or plain lists; they layer on top of your profile and update themselves.
- **No leaks**: while the VPN is on, programs cannot go out through the network card itself, so even a sudden crash of the core does not show your real IP (Windows); chosen services can be blocked from ever bypassing the VPN; DNS falls back to DoT/DoH when port 53 is blocked.
- **Apps and games** through their own route, **Cloudflare WARP** (over your server or alone), **Zapret** for Discord and YouTube without a server, and Telegram over WebSocket with no proxy set in Telegram itself.
- **Look**: 11 themes, live backgrounds, effects and three presets for your computer's power; live traffic panel; in-app updates with SHA256 check; 8 UI languages.

**Download**: [Windows 10/11 x64 — v2.1.0](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-setup.exe), [Windows ARM64](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-arm64-setup.exe), and `.tar.gz` builds for Linux and macOS (x64 and ARM64) on the [releases page](https://github.com/parewes/UniConnect/releases/latest). On Linux and macOS the window opens in your browser; Zapret and the leak guard are Windows-only. Android is still on [v1.0.0](https://github.com/parewes/UniConnect/releases/tag/v1.0.0) and will get 2.0 later. No iPhone version.

Windows SmartScreen may say *“Windows protected your PC”* because the installer isn't code-signed: click **More info → Run anyway**. Installing over an older version keeps your servers and settings.

**Privacy**: no accounts, telemetry or analytics. When Telegram is on in Zapret and the direct WebSocket is blocked, its connection is relayed through Cloudflare to the TG WS Proxy project's domains; Telegram encrypts the messages, the relay sees only your IP, and you can turn this route off. Your servers, subscriptions and settings stay on your computer.

**Build**: Go 1.27+, Python 3 and the [uniconnect-core](https://github.com/parewes/uniconnect-core) sources next to this repo — `cd desktop && go test ./...`, then `cd installer && CORE_SRC=../../uniconnect-core ./build-go.sh`.

UniConnect is a client and doesn't provide VPN servers. Use it in line with the laws of your country and your provider's rules.

## Credits

[sing-box](https://github.com/SagerNet/sing-box) · [Xray-core](https://github.com/XTLS/Xray-core) · [mihomo](https://github.com/MetaCubeX/mihomo) · [Zapret](https://github.com/bol-van/zapret) and the [Flowseal bundle](https://github.com/Flowseal/zapret-discord-youtube) · [TG WS Proxy](https://github.com/Flowseal/tg-ws-proxy) · [Wintun](https://www.wintun.net/) · [go-webview2](https://github.com/jchv/go-webview2) · [zashboard](https://github.com/Zephyruso/zashboard) · [MetaCubeXD](https://github.com/MetaCubeX/metacubexd) · flags from [Noto Color Emoji](https://github.com/googlefonts/noto-emoji) (OFL).

UniConnect Core is an engine of its own under GPL-3.0; whose work it is built on is in its [NOTICE](https://github.com/parewes/uniconnect-core/blob/native-2.1/NOTICE). The driver [WinDivert](https://github.com/basil00/WinDivert) (LGPL-3.0 or GPL-2.0) lies next to it unchanged. The app itself is [MIT](LICENSE). The bindings of the Windows Filtering Platform in `desktop/wfp` come from [WireGuard for Windows](https://git.zx2c4.com/wireguard-windows/) (MIT). The texts of all licenses, of every library too, are in the `licenses` folder of the archive and of the installed program; `desktop/tools/licpack` puts them together from the build itself.
