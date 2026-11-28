// Оболочка Electron: находит код программы и запускает app/electron-main.cjs.
//  Windows:  runtime/electron/UniConnect.exe → корень программы двумя уровнями выше
//  macOS:    UniConnect.app/Contents/Resources/uniconnect/app
//  Linux:    <AppImage или папка>/resources/uniconnect/app
const path = require('node:path');
const fs = require('node:fs');
const bundled = path.join(process.resourcesPath || '', 'uniconnect');
const root = process.platform !== 'win32' && fs.existsSync(path.join(bundled, 'app', 'electron-main.cjs'))
  ? bundled
  : path.resolve(path.dirname(process.execPath), '..', '..');
require(path.join(root, 'app', 'electron-main.cjs'));
