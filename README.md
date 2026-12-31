<h1 align="center">UniConnect — VPN-клиент для Windows, macOS и Linux</h1>

<p align="center">UniConnect is a free, open-source VPN client: VLESS Reality, Hysteria2, TUIC, WireGuard, AmneziaWG, OpenVPN, Shadowsocks and subscriptions in one app.</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/hero-dark.jpg">
    <img src="docs/screenshots/hero-light.jpg" alt="UniConnect — один клиент для любого VPN" width="100%">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-setup.exe"><img src="https://img.shields.io/badge/%D0%A1%D0%BA%D0%B0%D1%87%D0%B0%D1%82%D1%8C%20%D0%B4%D0%BB%D1%8F%20Windows-v2.1.0-7c8cff?style=for-the-badge&logo=windows11&logoColor=white" alt="Скачать для Windows" height="40"></a>
  <a href="#-скачать"><img src="https://img.shields.io/badge/macOS-DMG-a78bfa?style=for-the-badge&logo=apple&logoColor=white" alt="Скачать для macOS" height="40"></a>
  <a href="#-скачать"><img src="https://img.shields.io/badge/Linux-DEB%20%C2%B7%20TAR-22d3ee?style=for-the-badge&logo=linux&logoColor=white" alt="Скачать для Linux" height="40"></a>
</p>

<p align="center">
  <a href="https://github.com/parewes/UniConnect/releases/latest"><img src="https://img.shields.io/github/v/release/parewes/UniConnect?style=flat-square&color=7c8cff&label=release" alt="release"></a>
  <a href="https://github.com/parewes/UniConnect/releases"><img src="https://img.shields.io/github/downloads/parewes/UniConnect/total?style=flat-square&color=34d399&label=downloads" alt="downloads"></a>
  <a href="https://github.com/parewes/uniconnect-core"><img src="https://img.shields.io/badge/core-UniConnect%20Core-a855f7?style=flat-square" alt="UniConnect Core"></a>
  <a href="https://t.me/uniconnect_app"><img src="https://img.shields.io/badge/Telegram-uniconnect__app-26A5E4?style=flat-square&logo=telegram&logoColor=white" alt="Telegram"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-94a3b8?style=flat-square" alt="MIT"></a>
</p>

<p align="center">
  <a href="#-что-нового-в-21">Что нового</a> · <a href="#-что-умеет">Возможности</a> · <a href="#-как-выглядит">Скриншоты</a> · <a href="#-скачать">Скачать</a> · <a href="#-порядок-маршрутов">Маршруты</a> · <a href="#english">English</a>
</p>

---

**UniConnect** — клиент для VPN-серверов: вставили подписку, нажали кнопку — работает. Внутри собственное ядро **[UniConnect Core](https://github.com/parewes/uniconnect-core)** на Go: сервер из 3x-ui, Remnawave, Marzban, Happ, INCY или Clash подключается одной кнопкой.

## 🆕 Что нового в 2.1

<table>
<tr>
<td width="33%" valign="top">

**🧠 Собственное ядро**<br>
Вместо sing-box, Xray и mihomo — один движок на Go. Три варианта на выбор, файл 19–25 МБ вместо 109, запуск за сотые доли секунды.

</td>
<td width="33%" valign="top">

**🎨 Оформление под себя**<br>
25 готовых образов, 27 тем, 20 живых фонов, 11 стилей значков, эффекты и анимации. Кнопка «Удивить меня» собирает случайный вид.

</td>
<td width="33%" valign="top">

**🎓 Обучение**<br>
Программа сама подсвечивает кнопки и объясняет каждую: знакомство за минуту и уроки по темам. Вид можно собрать прямо при первом запуске.

</td>
</tr>
<tr>
<td valign="top">

**⚡ Новый Zapret**<br>
Свой модуль вместо winws и файлов BAT. Сам подбирает способ для каждого сервиса и каждой сети, а если готовые не помогли, составляет новые.

</td>
<td valign="top">

**🧩 Приложения и наборы**<br>
Программы находятся и группируются сами, античит стоит рядом со своей игрой. Набор — это программы, сайты и адреса с одной целью.

</td>
<td valign="top">

**🔄 Правки без обрыва**<br>
Zapret, приложения и маршруты меняются на ходу: VPN не отключается, соединения живут, настоящий адрес не показывается.

</td>
</tr>
<tr>
<td valign="top">

**🏢 Рабочие VPN**<br>
OpenVPN, OpenConnect (Cisco AnyConnect), IKEv2 и L2TP/IPsec в ядре Core Full, без чужих программ и отдельных адаптеров.

</td>
<td valign="top">

**🖥️ Новое окно**<br>
Полосы Windows над окном больше нет, меню у часов — в цветах вашей темы. Установщик и экран обновления тоже новые.

</td>
<td valign="top">

**🍎 macOS и 🐧 Linux**<br>
Туннель на весь компьютер на собственном ядре. Для macOS — программа с окном и значком в строке меню, для Linux — пакет `.deb`.

</td>
</tr>
</table>

Полный список с исправлениями и тем, чего больше нет, — в [CHANGELOG.md](CHANGELOG.md). В самой программе: <kbd>Ctrl</kbd> + <kbd>K</kbd> → «Что нового».

## ✨ Что умеет

<table>
<tr>
<td width="50%" valign="top">

**🔌 Любые серверы и подписки**<br>
VLESS (Reality, Vision, XHTTP, gRPC, WS), VMess, Trojan, Shadowsocks, Hysteria 2, TUIC, WireGuard, **AmneziaWG**, AnyTLS, NaiveProxy, TrustTunnel, SSH; в Core Full ещё OpenVPN, OpenConnect, IKEv2, L2TP и редкие протоколы. Подписки любого формата в одном поле: ссылки, base64, Clash YAML, JSON Xray и sing-box, ключи `vpn://`, файлы `.ovpn`.

</td>
<td width="50%" valign="top">

**🚀 Постоянный туннель**<br>
Ядро с TUN работает всё время, а сервер, протокол и авто-выбор переключаются **на лету**, без переподключения и разрывов. Подключение — мгновенное.

</td>
</tr>
<tr>
<td valign="top">

**🎯 Умный авто-выбор**<br>
Программа помнит, как работали серверы, и сама уходит с плохого. Свой протокол **«Авто»**: группа из любых серверов — **«Все вместе»**, где нагрузка делится, или **«Самый быстрый»**.

</td>
<td valign="top">

**🧭 Маршруты по сервисам**<br>
Нейросети, игры, видео, соцсети, мессенджеры, страны, реклама — каждый набор напрямую, через VPN, через **конкретный сервер** или в блок. «Куда пойдёт сайт» покажет маршрут и правило, которое его выбрало.

</td>
</tr>
<tr>
<td valign="top">

**🎮 Программы и игры**<br>
Установленные, портативные и из Microsoft Store одним списком. В строке кнопки «По правилам», «VPN», «Прокси», «Напрямую» и выбор сервера, под стрелкой — процессы, пути и причина, почему это одна программа. Маршрут игры с античитом выбираете вы, а Zapret её пакеты не меняет никогда.

</td>
<td valign="top">

**⚡ Zapret и Telegram**<br>
Открывает Discord, YouTube и другие сервисы без сервера: способ подбирается сам и запоминается для каждой сети. Telegram работает через WebSocket: прокси в самом Telegram не нужен. Другой Zapret на компьютере программа находит и предлагает выключить.

</td>
</tr>
<tr>
<td valign="top">

**🛡 Без утечек**<br>
Пока VPN включён, выйти в интернет прямо через сетевую карту программы не могут: внезапное падение ядра не покажет настоящий IP. Выбранные наборы не выходят в интернет и при выключенном VPN, остальное при этом работает. DNS при блокировке порта 53 сам переходит на DoT/DoH.

</td>
<td valign="top">

**☁️ WARP и мосты**<br>
Cloudflare WARP поверх вашего сервера или отдельно — ключи создаются в программе. Мосты: один сервер через другой, цепочкой.

</td>
</tr>
<tr>
<td valign="top">

**📜 Профили провайдеров**<br>
Правила маршрутизации вашего провайдера: `happ://routing/…`, JSON Xray и sing-box, правила Clash или список доменов. Действуют после ваших правил, обновляются сами.

</td>
<td valign="top">

**📊 Панель и обновления**<br>
Скорость, соединения и правила в реальном времени, веб-панель. Новые версии ставятся из программы с проверкой контрольной суммы, серверы и настройки остаются на месте.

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
<td><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/apps-dark.jpg"><img src="docs/screenshots/apps-light.jpg" alt="Приложения"></picture><p align="center"><sub>Приложения и игры: маршрут прямо в строке</sub></p></td>
<td><img src="docs/screenshots/zapret-dark.jpg" alt="Zapret"><p align="center"><sub>Zapret: что настроено и работает</sub></p></td>
</tr>
<tr>
<td><img src="docs/screenshots/start-dark.jpg" alt="Первый запуск"><p align="center"><sub>Первый запуск: вид собирается рядом с живым образцом</sub></p></td>
<td><img src="docs/screenshots/tour-dark.jpg" alt="Обучение"><p align="center"><sub>Обучение прямо на программе</sub></p></td>
</tr>
</table>

<p align="center"><img src="docs/screenshots/styles.jpg" alt="Готовые образы: Неон, Океан, Сакура, Старый монитор, Космос, Золото, Киберпанк, Ретро-волна, Полярная ночь" width="100%"><br><sub>Девять из двадцати пяти готовых образов. Любую часть потом можно поменять отдельно</sub></p>

## 📥 Скачать

| Система | Файл |
|---|---|
| **Windows 10/11** (x64) | [**uniconnect-windows-setup.exe**](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-setup.exe) · [zip](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-windows-x64.zip) |
| **Windows 11 ARM64** | [**uniconnect-windows-arm64-setup.exe**](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-arm64-setup.exe) · [zip](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-windows-arm64.zip) |
| **macOS 12+** Apple Silicon (M1 и новее) | [**arm64.dmg**](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-macos-arm64.dmg) · [tar.gz](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-macos-arm64.tar.gz) |
| **macOS 12+** Intel | [**x64.dmg**](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-macos-x64.dmg) · [tar.gz](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-macos-x64.tar.gz) |
| **Ubuntu, Debian, Mint** x64 / ARM64 | [**x64.deb**](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-2.1.0-linux-x64.deb) · [**arm64.deb**](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-2.1.0-linux-arm64.deb) |
| **Другой Linux** x64 / ARM64 | [x64.tar.gz](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-linux-x64.tar.gz) · [arm64.tar.gz](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-linux-arm64.tar.gz) |
| Android 7+ / Meta Quest — бета 1.0 | [uniconnect-android-arm64.apk](https://github.com/parewes/UniConnect/releases/download/v1.0.0/uniconnect-android-arm64.apk) |

Ядра уже внутри, отдельно ничего скачивать не нужно. Версии для iPhone нет; новая для Android выйдет позже. Контрольные суммы — в [SHA256SUMS](https://github.com/parewes/UniConnect/releases/latest/download/SHA256SUMS).

<p align="center"><img src="docs/screenshots/setup.jpg" alt="Установщик и экран обновления" width="100%"></p>

**Стоит прошлая версия?** Настройки → Обновления → **Обновить**. Серверы, подписки, маршруты и оформление останутся на месте, прежний Zapret выключится сам, а после запуска программа покажет, что изменилось. Подробности и как вернуться назад — в [docs/UPDATE.md](docs/UPDATE.md).

<details>
<summary><b>Установка в Windows</b></summary>

1. Скачайте и запустите `uniconnect-windows-setup.exe`. Если UniConnect уже стоит, установщик обновит его.
2. Если появится «Windows защитил ваш компьютер» — у установщика нет платной подписи. Нажмите **Подробнее → Выполнить в любом случае**.
3. Короткий мастер поможет собрать вид, спросит страну и какие сервисы пускать через VPN. Любой шаг можно пропустить.
4. Вставьте ссылку подписки или ключ (`vless://`, `hysteria2://`, `vpn://`, конфиг WireGuard или AmneziaWG…) и нажмите кнопку подключения.

</details>

<details>
<summary><b>Установка в macOS</b></summary>

1. Откройте `.dmg` и перетащите UniConnect в «Программы».
2. Подписи Apple у сборки нет, поэтому первый раз macOS откажется её открывать: «Системные настройки» → «Конфиденциальность и безопасность» → **Всё равно открыть**. Или одной командой в Терминале: `xattr -dr com.apple.quarantine /Applications/UniConnect.app`.
3. Чтобы через VPN шёл весь компьютер, нажмите на «Главной» **Разрешить TUN**: пароль нужен один раз. Без этого работает системный прокси.

</details>

<details>
<summary><b>Установка в Linux</b></summary>

```bash
sudo apt install ./uniconnect-2.1.0-linux-x64.deb   # потом UniConnect есть в меню приложений, sudo ему не нужен
```

Без пакета: распакуйте `.tar.gz` и запустите `./UniConnect`. На «Главной» нажмите **Разрешить TUN** — система спросит пароль один раз. Окно открывается отдельным окном Chrome, Chromium, Edge или Brave, а если их нет — вкладкой в браузере на `http://127.0.0.1:17890`.

</details>

### Что где работает

| | Windows x64 | Windows ARM64 | macOS | Linux |
|---|:---:|:---:|:---:|:---:|
| Туннель на весь компьютер, прокси, WARP | ✅ | ✅ | ✅ | ✅ |
| Маршруты по сайтам и программам, правки на ходу | ✅ | ✅ | ✅ | ✅ |
| Оформление, обучение, три ядра | ✅ | ✅ | ✅ | ✅ |
| Своё окно и значок у часов | ✅ | ✅ | ✅ | окно браузера |
| Список установленных программ собирается сам | ✅ | ✅ | по имени файла | по имени файла |
| Прямой выход закрыт, пока VPN включён | ✅ | ✅ | — | — |
| Обновление одной кнопкой | ✅ | ✅ | со страницы выпуска | со страницы выпуска |
| Zapret | ✅ | — | — | — |

Каждый пакет перед выпуском запускается на настоящей машине своей системы: открывается сайт через VPN, туннель берёт всю сеть, правки на ходу не рвут соединения. macOS и Linux при этом новее Windows и людьми проверены меньше: о странностях пишите в [Issues](../../issues).

## 🧠 Три ядра на выбор

| | Для кого | Размер |
|---|---|---|
| **Core Lite** | Слабый компьютер: популярные протоколы, туннель, маршруты, DNS | 19 МБ |
| **Core Lite Adaptive** — стандартное | То же и Zapret: сервисы открываются без сервера | 21 МБ |
| **Core Full** | Ещё OpenVPN, OpenConnect, IKEv2, L2TP и редкие протоколы | 25 МБ |

Все три лежат рядом и переключаются в «Настройки → Соединение». Видно, какие серверы в каком работают. Файл проверяется по сумме, а если новое ядро не запустилось, остаётся прежнее. Как оно устроено и чем проверено — в [репозитории ядра](https://github.com/parewes/uniconnect-core).

## 🧭 Порядок маршрутов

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

Нет аккаунтов, телеметрии и аналитики. Серверы, подписки и настройки хранятся только на вашем компьютере. Программа обращается только:

- к вашим серверам и сайтам подписок;
- к GitHub — обновления и базы правил;
- к Cloudflare — если включить WARP;
- к сайту OpenAI за списком адресов голосового режима — если включить набор ChatGPT или «Все нейросети», и только через маршрут, выбранный для ChatGPT.

Если в Zapret включён сервис Telegram и прямой WebSocket закрыт, соединение Telegram идёт через Cloudflare на домены проекта [TG WS Proxy](https://github.com/Flowseal/tg-ws-proxy): переписку шифрует сам Telegram, посреднику виден только ваш IP. Этот запасной путь можно выключить.

## 🛠 Сборка из исходников

Нужны Go 1.27+, Python 3 и исходники [uniconnect-core](https://github.com/parewes/uniconnect-core) рядом с этим репозиторием.

```bash
git clone https://github.com/parewes/uniconnect-core
git clone https://github.com/parewes/UniConnect
cd UniConnect/desktop && go test ./...
./build-all.sh                                       # все системы → dist/release
TARGETS="windows/amd64" ./build-all.sh               # только одна
```

Сценарий собирает программу, три ядра, архивы, установщики Windows и пакеты `.deb`; образ macOS делает `packaging/macos/build-dmg.sh` на самой macOS. Драйвер WinDivert берётся из выпуска автора, суммы сверяются. Рядом с программой кладётся папка `licenses`: тексты лицензий ядра и всех библиотек, собранные по самой сборке.

```
desktop/       программа на Go: app/ (подключение, подписки, маршруты, WARP, Zapret), logic/ (конфиги ядра), cmd/ (окно)
app/renderer/  интерфейс (общий для окна и веб-панели)
installer/     установщик Windows
packaging/     пакет .deb и программа для macOS
android/       версия для Android (бета)
```

Примеры подписки и списка программ — в [docs/examples](docs/examples/README.md). Перед отправкой изменений запустите `python3 scripts/clean.py`: он ищет в файлах ключи, ссылки на настоящие серверы и личные папки.

## 💬 Связь

Новости и тестовые сборки — в Telegram: **[@uniconnect_app](https://t.me/uniconnect_app)**. Об ошибках пишите в [Issues](../../issues): что делали, что ожидали, и журнал из программы (**Логи → Сохранить для разработчика**: ссылки, ключи и адреса серверов из него убираются).

UniConnect — это клиент, серверов он не предоставляет. Пользуйтесь им по законам вашей страны и правилам вашего провайдера.

---

<a id="english"></a>

## English

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/hero-en-dark.jpg">
  <img src="docs/screenshots/hero-en-light.jpg" alt="UniConnect: one client for any VPN" width="100%">
</picture>

**UniConnect** is a client for VPN servers: paste a subscription, press the button, done. It runs its own core, **[UniConnect Core](https://github.com/parewes/uniconnect-core)**, an engine written in Go, so any server from 3x-ui, Remnawave, Marzban, Happ, INCY or Clash connects with one button.

### What's new in 2.1

- **A core of our own** instead of sing-box, Xray and mihomo: three sizes to choose from, 19–25 MB instead of 109.
- **A look of your own**: 25 ready styles, 27 themes, 20 live backgrounds, 11 icon sets, effects and animations.
- **Lessons**: the app highlights its own buttons and explains them; you can set up the look on the first start (in Russian for now).
- **New Zapret** (Windows x64): our own module instead of winws and BAT files. It finds a way for every service and network by itself.
- **Apps and sets**: programs are found and grouped by themselves; a set is programs, sites and addresses with one destination.
- **Changes on the fly**: Zapret, apps and routes change without dropping the VPN or showing your real address.
- **Work VPNs**: OpenVPN, OpenConnect (Cisco AnyConnect), IKEv2 and L2TP/IPsec in Core Full.
- **macOS and Linux**: a tunnel for the whole computer, an app with a window for macOS, a `.deb` package for Linux.

### Highlights

- **Every protocol and subscription format**: VLESS (Reality, Vision, XHTTP, gRPC, WS), VMess, Trojan, Shadowsocks, Hysteria 2, TUIC, WireGuard, AmneziaWG, AnyTLS, NaiveProxy, TrustTunnel, SSH and more; link lists, base64, Clash YAML, Xray and sing-box JSON, `vpn://` keys, `.ovpn` files.
- **Persistent tunnel**: the core with TUN keeps running; servers, protocols and auto-select switch on the fly.
- **Smart auto-select**: the app remembers how servers worked and leaves a bad one; group any servers as *all together* or *fastest*.
- **Per-service routing**: AI, games, video, social, messengers, countries, ads — each direct, via VPN, via a certain server or blocked. The app tells where a site would go and which rule has decided.
- **No leaks**: while the VPN is on, programs cannot go out through the network card itself, so even a sudden crash of the core does not show your real IP (Windows); chosen services can be blocked from ever bypassing the VPN.
- **Cloudflare WARP** over your server or alone, server chains, provider rules, a live traffic panel, updates with a SHA256 check, 8 UI languages.

### Download

| System | File |
|---|---|
| Windows 10/11 x64 | [uniconnect-windows-setup.exe](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-setup.exe) |
| Windows 11 ARM64 | [uniconnect-windows-arm64-setup.exe](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-windows-arm64-setup.exe) |
| macOS 12+ Apple Silicon / Intel | [arm64.dmg](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-macos-arm64.dmg) · [x64.dmg](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-macos-x64.dmg) |
| Ubuntu, Debian, Mint x64 / ARM64 | [x64.deb](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-2.1.0-linux-x64.deb) · [arm64.deb](https://github.com/parewes/UniConnect/releases/latest/download/uniconnect-2.1.0-linux-arm64.deb) |
| Any other Linux | [x64.tar.gz](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-linux-x64.tar.gz) · [arm64.tar.gz](https://github.com/parewes/UniConnect/releases/latest/download/UniConnect-2.1.0-linux-arm64.tar.gz) |

Installing over an older version keeps your servers and settings. The builds are not signed: in Windows click **More info → Run anyway**; in macOS open *System Settings → Privacy & Security → Open Anyway*, or run `xattr -dr com.apple.quarantine /Applications/UniConnect.app`. Zapret and the closed direct way out are Windows-only. Android is still on [v1.0.0](https://github.com/parewes/UniConnect/releases/tag/v1.0.0). There is no iPhone version.

**Privacy**: no accounts, telemetry or analytics. When Telegram is on in Zapret and the direct WebSocket is blocked, its connection is relayed through Cloudflare to the TG WS Proxy project's domains; Telegram encrypts the messages, the relay sees only your IP, and you can turn this route off. Your servers, subscriptions and settings stay on your computer.

**Build**: Go 1.27+, Python 3 and the [uniconnect-core](https://github.com/parewes/uniconnect-core) sources next to this repo — `cd desktop && go test ./... && ./build-all.sh`.

UniConnect is a client and doesn't provide VPN servers. Use it in line with the laws of your country and your provider's rules.

## Credits

[sing-box](https://github.com/SagerNet/sing-box) · [Xray-core](https://github.com/XTLS/Xray-core) · [mihomo](https://github.com/MetaCubeX/mihomo) · [Zapret](https://github.com/bol-van/zapret) and the [Flowseal bundle](https://github.com/Flowseal/zapret-discord-youtube) · [TG WS Proxy](https://github.com/Flowseal/tg-ws-proxy) · [Wintun](https://www.wintun.net/) · [go-webview2](https://github.com/jchv/go-webview2) · [zashboard](https://github.com/Zephyruso/zashboard) · [MetaCubeXD](https://github.com/MetaCubeX/metacubexd) · flags from [Noto Color Emoji](https://github.com/googlefonts/noto-emoji) (OFL).

UniConnect Core is an engine of its own under GPL-3.0; whose work it is built on is in its [NOTICE](https://github.com/parewes/uniconnect-core/blob/main/NOTICE). The driver [WinDivert](https://github.com/basil00/WinDivert) (LGPL-3.0 or GPL-2.0) lies next to it unchanged. The app itself is [MIT](LICENSE). The bindings of the Windows Filtering Platform in `desktop/wfp` come from [WireGuard for Windows](https://git.zx2c4.com/wireguard-windows/) (MIT). The texts of all licenses, of every library too, are in the `licenses` folder of the archive and of the installed program; `desktop/tools/licpack` puts them together from the build itself.
