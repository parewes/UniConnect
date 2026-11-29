# UniConnect для Android

Простая версия UniConnect для телефонов и Meta Quest (Android 7+, arm64).

- Подписки (ссылка, base64, Clash/mihomo, JSON Xray и sing-box, WireGuard/AmneziaWG), ключи серверов, QR-код из картинки.
- Все протоколы ПК-версии: ядро то же — UniConnect Core (sing-box + Xray + mihomo), собранное для Android.
- Маршрутизация: готовые профили («Россия напрямую», «Стандартный», «Без рекламы» и др.), наборы правил скачиваются сами.
- Приложения: все через VPN, только выбранные или все, кроме выбранных.
- Zapret и WARP в этой версии нет (Zapret на Android без root не работает).

## Как устроено

- `core/ucmobile` — обёртка ядра для Android: TUN даёт системный VpnService, сеть по умолчанию сообщает Kotlin.
  Собирается `gomobile bind` вместе с исходниками [uniconnect-core](https://github.com/parewes/uniconnect-core).
- `app/src/main/assets/web` — интерфейс (WebView). Разбор ссылок и подписок и генератор конфига — те же модули,
  что в программе для ПК: `build-web.sh` копирует их из `app/src` в `assets/web/lib`.
- `app/src/main/java` — Kotlin: окно, мост для интерфейса, VPN-сервис.

## Сборка

GitHub Actions → **android** → Run workflow (можно указать тег релиза, например `v1.0.0`, — APK приложится к нему).

APK подписан общим ключом `uniconnect.keystore` из репозитория, поэтому новые сборки ставятся поверх старых.

## Установка на Meta Quest

Включите режим разработчика в приложении Meta Horizon на телефоне, подключите шлем к ПК и установите APK
через SideQuest или `adb install uniconnect-android-arm64.apk`. Приложение появится в «Библиотека → Неизвестные источники».
