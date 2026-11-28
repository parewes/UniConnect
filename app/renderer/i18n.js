'use strict';
/* =====================================================================
   Языки интерфейса. Код пишет строки по-русски, а этот слой переводит
   уже готовый интерфейс: текст, подсказки (title), placeholder, окна confirm.
   Словари — в i18n-data.js (ключ — русская строка). Строки с подстановками
   «Работают: {0} из {1}» узнаются по шаблону. Чего нет в словаре языка —
   берётся из английского; чего нет и там — остаётся как есть.
   ===================================================================== */

const LANGS = [
  ['en', 'English'], ['ru', 'Русский'], ['uk', 'Українська'], ['pl', 'Polski'],
  ['de', 'Deutsch'], ['es', 'Español'], ['tr', 'Türkçe'], ['zh', '中文'],
];
const LANG_CODES = LANGS.map((x) => x[0]);
let LANG = 'ru'; // язык исходных строк, пока настройки не загрузились
const RU_RE = /[А-Яа-яЁё]/;
const trCache = new Map();
let trPatterns = null;

function resolveLang(v) {
  if (v && v !== 'system' && LANG_CODES.includes(v)) return v;
  const nav = String((typeof navigator !== 'undefined' && navigator.language) || 'en').slice(0, 2).toLowerCase();
  // по умолчанию — как в системе (белорусский и казахский интерфейс → русский)
  return LANG_CODES.includes(nav) ? nav : ['be', 'kk', 'ky'].includes(nav) ? 'ru' : 'en';
}

// ключи с пробелами по краям (« · {0} подсетей») ищутся и без них
const trimmedDicts = {};
function trimmed(lang) {
  if (trimmedDicts[lang]) return trimmedDicts[lang];
  const src = (typeof I18N !== 'undefined' && I18N[lang]) || {};
  const out = {};
  for (const [k, v] of Object.entries(src)) out[k.trim()] ??= v.trim();
  return (trimmedDicts[lang] = out);
}
function trLookup(s) {
  const d = (typeof I18N !== 'undefined' && I18N[LANG]) || {};
  const en = (typeof I18N !== 'undefined' && I18N.en) || {};
  return d[s] ?? en[s] ?? trimmed(LANG)[s.trim()] ?? trimmed('en')[s.trim()];
}

// шаблоны «текст {0} текст» → регулярные выражения (длинные первыми, они точнее)
function patterns() {
  if (trPatterns) return trPatterns;
  const keys = new Set();
  if (typeof I18N !== 'undefined') for (const l of Object.keys(I18N)) for (const k of Object.keys(I18N[l])) if (/\{\d\}/.test(k)) keys.add(k);
  trPatterns = [...keys].sort((a, b) => b.length - a.length).map((k) => {
    const order = [...k.matchAll(/\{(\d)\}/g)].map((m) => Number(m[1]));
    const src = k.trim().split(/\{\d\}/).map((p) => p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('([\\s\\S]*?)');
    return { k, re: new RegExp(`^${src}$`), order };
  });
  return trPatterns;
}

function tr(s) {
  if (LANG === 'ru' || typeof s !== 'string' || !RU_RE.test(s)) return s;
  const hit = trCache.get(s);
  if (hit !== undefined) return hit;
  let out = s;
  const m = s.match(/^(\s*)([\s\S]*?)(\s*)$/);
  const core = m[2];
  const direct = trLookup(s) ?? trLookup(core);
  if (direct != null) out = trLookup(s) != null ? direct : m[1] + direct + m[3];
  else {
    for (const p of patterns()) {
      const r = core.match(p.re);
      if (!r) continue;
      const val = trLookup(p.k);
      if (val == null) continue;
      out = m[1] + val.trim().replace(/\{(\d)\}/g, (_, i) => tr(r[p.order.indexOf(Number(i)) + 1] ?? '')) + m[3];
      break;
    }
    // составные подписи «Настроенные · 2», «Блок → Напрямую», «Напрямую (0)»: переводим по частям
    if (out === s) {
      const parts = core.split(/( · | → |: |, | \(|\)$)/);
      if (parts.length > 1) {
        const t = parts.map((x, i) => (i % 2 ? x : tr(x))).join('');
        if (t !== core) out = m[1] + t + m[3];
      }
    }
  }
  if (trCache.size > 8000) trCache.clear();
  trCache.set(s, out);
  return out;
}

/* ---- перевод готового интерфейса ---- */
const TR_SKIP = new Set(['SCRIPT', 'STYLE', 'TEXTAREA', 'PRE', 'CODE']);
const TR_ATTRS = ['placeholder', 'title', 'aria-label'];

function trSkip(el) {
  for (let e = el; e && e.nodeType === 1; e = e.parentNode) {
    if (TR_SKIP.has(e.tagName) || e.classList?.contains('notr') || e.classList?.contains('log')) return true;
  }
  return false;
}

function trText(node) {
  const v = node.nodeValue;
  if (!v || !RU_RE.test(v) || trSkip(node.parentNode)) return;
  const t = tr(v);
  if (t !== v) node.nodeValue = t;
}

function trAttrs(el) {
  for (const a of TR_ATTRS) {
    const v = el.getAttribute?.(a);
    if (v && RU_RE.test(v)) { const t = tr(v); if (t !== v) el.setAttribute(a, t); }
  }
}

function trTree(root) {
  if (LANG === 'ru' || !root) return;
  if (root.nodeType === 3) { trText(root); return; }
  if (root.nodeType !== 1 || trSkip(root)) return;
  trAttrs(root);
  const w = document.createTreeWalker(root, 5 /* элементы и текст */);
  for (let n = w.nextNode(); n; n = w.nextNode()) {
    if (n.nodeType === 3) trText(n);
    else trAttrs(n);
  }
}

let trObserver = null;
function setLang(v) {
  const next = resolveLang(v);
  if (next === LANG && trObserver) return false;
  const first = !trObserver;
  const changed = next !== LANG;
  LANG = next;
  trCache.clear();
  if (typeof document === 'undefined' || typeof MutationObserver === 'undefined') return changed;
  document.documentElement.lang = LANG;
  if (first) {
    trObserver = new MutationObserver((list) => {
      if (LANG === 'ru') return;
      for (const r of list) {
        if (r.type === 'characterData') trText(r.target);
        else if (r.type === 'attributes') trAttrs(r.target);
        else for (const n of r.addedNodes) trTree(n);
      }
    });
    trObserver.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: TR_ATTRS });
    // окна подтверждения и сообщения тоже переводим
    const c = window.confirm?.bind(window), al = window.alert?.bind(window);
    if (c) window.confirm = (m) => c(tr(String(m ?? '')));
    if (al) window.alert = (m) => al(tr(String(m ?? '')));
  }
  trTree(document.body);
  return changed && !first;
}
