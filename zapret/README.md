# Zapret bundle

Zapret 2 (`winws2.exe` + WinDivert) with the `general*.bat` strategies and lists. It is stored in the repository
because the Windows x64 packages are built from this folder; do not replace it with the old `winws` (zapret 1) bundles.

Third-party components and their licences:

- [bol-van/zapret2](https://github.com/bol-van/zapret2) (`winws2.exe`, `lua/`) — MIT, see `LICENSE-zapret2.txt`;
- [WinDivert](https://github.com/basil00/WinDivert) (`WinDivert.dll`, `WinDivert64.sys`) — LGPLv3 or GPLv2;
- [Cygwin](https://cygwin.com) (`cygwin1.dll`) — LGPLv3;
- strategies and lists based on [Flowseal/zapret-discord-youtube](https://github.com/Flowseal/zapret-discord-youtube) — MIT;
- the Telegram-over-WebSocket path built into the app (`desktop/app/tgws.go`) follows
  [Flowseal/tg-ws-proxy](https://github.com/Flowseal/tg-ws-proxy) — MIT, see `LICENSE-tg-ws-proxy.txt`.
