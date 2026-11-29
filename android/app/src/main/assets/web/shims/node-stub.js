// Заглушки Node-модулей, которые на Android не вызываются (запуск программ, файлы Windows)
const no = () => { throw new Error('Недоступно на Android'); };
export const execFile = no;
export const spawn = no;
export const promisify = (fn) => (...a) => Promise.resolve().then(() => fn(...a));
export const promises = { readFile: async () => no(), writeFile: async () => no(), mkdir: async () => {}, stat: async () => no(), readdir: async () => [] };
// vendor/yaml.mjs при загрузке просит require('process') и require('buffer')
const MODS = { process: () => globalThis.process, buffer: () => ({ Buffer: globalThis.Buffer }) };
export const createRequire = () => (name) => (MODS[String(name).replace(/^node:/, '')] ?? (() => ({})))();
export default { execFile, spawn, promisify, promises, createRequire };
