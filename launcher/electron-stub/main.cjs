// Оболочка: runtime/electron/UniConnect.exe → корень программы двумя уровнями выше → app/electron-main.cjs
const path = require('node:path');
const root = path.resolve(path.dirname(process.execPath), '..', '..');
require(path.join(root, 'app', 'electron-main.cjs'));
