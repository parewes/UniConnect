// node:path (только то, что нужно генератору конфига)
const norm = (p) => p.replace(/\/+/g, '/');
export function join(...parts) { return norm(parts.filter((x) => x !== '' && x != null).join('/')); }
export function basename(p, ext) { let b = String(p).split(/[\\/]/).pop(); if (ext && b.endsWith(ext)) b = b.slice(0, -ext.length); return b; }
export function dirname(p) { const a = String(p).split('/'); a.pop(); return a.join('/') || '.'; }
export function extname(p) { const m = /\.[^./\\]*$/.exec(String(p)); return m ? m[0] : ''; }
export const sep = '/';
export default { join, basename, dirname, extname, sep };
