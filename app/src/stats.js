// Данные для встроенной веб-панели: скорость и объём трафика, соединения, разбивка по приложениям и выходам.
// sing-box отдаёт всё через clash_api (/connections). Xray — счётчики через `xray api statsquery`, а список
// соединений берём из его журнала доступа (в нём нет процессов и объёма по каждому соединению).
import http from 'node:http';
import { promises as fs } from 'node:fs';
import { execFile } from 'node:child_process';

const num = (v) => Number(v ?? 0) || 0;

/* ---------- разбор ---------- */
// {"stat":[{"name":"inbound>>>in-tun>>>traffic>>>uplink","value":"123"}]}  (int64 приходят строками, нулевые значения могут отсутствовать)
export function parseXrayStats(json) {
  const out = { up: 0, down: 0, via: { up: 0, down: 0 }, direct: { up: 0, down: 0 }, block: { up: 0, down: 0 } };
  for (const s of json?.stat ?? []) {
    const m = String(s.name).match(/^(inbound|outbound)>>>([^>]+)>>>traffic>>>(uplink|downlink)$/);
    if (!m) continue;
    const dir = m[3] === 'uplink' ? 'up' : 'down';
    const v = num(s.value);
    if (m[1] === 'inbound') { if (/^in-(tun|socks|http)$/.test(m[2])) out[dir] += v; }
    else if (m[2] === 'direct') out.direct[dir] += v;
    else if (m[2] === 'block') out.block[dir] += v;
    else if (m[2] !== 'dns-out' && m[2] !== 'api') out.via[dir] += v;
  }
  return out;
}

const ACCESS = /^(\d{4}\/\d\d\/\d\d) (\d\d:\d\d:\d\d)(?:\.\d+)?\s+(?:from\s+)?(?:(?:tcp|udp):)?(\S+)\s+accepted\s+(tcp|udp):(\[[^\]]+\]|[^\s:]+):(\d+)\s+\[([^\]\s]+)\s*(?:>>|->)\s*([^\]\s]+)\]/;
export function parseAccessLog(text) {
  const out = [];
  for (const line of String(text).split(/\r?\n/)) {
    const m = line.match(ACCESS);
    if (m) out.push({ time: m[2], source: m[3], network: m[4], host: m[5].replace(/^\[|\]$/g, ''), port: Number(m[6]), inbound: m[7], outbound: m[8] });
  }
  return out;
}

// Ответ clash_api /connections → нормализованный вид
export function parseClash(json) {
  const list = (json?.connections ?? []).map((c) => {
    const md = c.metadata ?? {};
    return {
      id: c.id, start: Date.parse(c.start) || 0, network: md.network ?? '', host: md.host || md.destinationIP || '', ip: md.destinationIP ?? '', port: num(md.destinationPort),
      process: md.process || (md.processPath ? String(md.processPath).split(/[\\/]/).pop() : ''), inbound: md.type ?? '', outbound: (c.chains ?? [])[0] ?? '',
      rule: c.rule ?? '', up: num(c.upload), down: num(c.download),
    };
  });
  return { up: num(json?.uploadTotal), down: num(json?.downloadTotal), memory: num(json?.memory), list };
}

// outbound-тег → подпись для людей
export function outboundLabel(tag, servers = new Map()) {
  if (!tag) return '—';
  if (tag === 'direct') return 'Напрямую';
  if (tag === 'block') return 'Блок';
  if (tag === 'proxy') return 'VPN';
  const m = String(tag).match(/^srv-([^-]+)/);
  return m ? (servers.get(m[1]) ? `VPN · ${servers.get(m[1])}` : 'VPN (другой сервер)') : tag;
}

export function aggregate(list, servers) {
  const proc = new Map(), out = new Map();
  for (const c of list) {
    const p = c.process || '—';
    const a = proc.get(p) ?? { name: p, up: 0, down: 0, count: 0, outbounds: new Set() };
    a.up += c.up; a.down += c.down; a.count++; a.outbounds.add(outboundLabel(c.outbound, servers)); proc.set(p, a);
    const label = outboundLabel(c.outbound, servers);
    const o = out.get(label) ?? { name: label, up: 0, down: 0, count: 0 };
    o.up += c.up; o.down += c.down; o.count++; out.set(label, o);
  }
  const top = (m) => [...m.values()].sort((x, y) => (y.up + y.down) - (x.up + x.down) || y.count - x.count);
  return { byProcess: top(proc).slice(0, 30).map((a) => ({ ...a, outbounds: [...a.outbounds] })), byOutbound: top(out) };
}

/* ---------- запросы к ядрам ---------- */
export function clashGet({ port, secret }, pathname, timeout = 3000) {
  return new Promise((resolve, reject) => {
    const req = http.request({ host: '127.0.0.1', port, path: pathname, method: 'GET', timeout, headers: secret ? { Authorization: `Bearer ${secret}` } : {} }, (res) => {
      const chunks = [];
      res.on('data', (d) => chunks.push(d));
      res.on('end', () => {
        if (res.statusCode !== 200) return reject(new Error(`clash_api ${res.statusCode}`));
        try { resolve(JSON.parse(Buffer.concat(chunks).toString('utf8'))); } catch (e) { reject(e); }
      });
    });
    req.on('timeout', () => req.destroy(new Error('clash_api: таймаут')));
    req.on('error', reject);
    req.end();
  });
}

export function xrayQuery({ bin, port, env, cwd }, exec = execFile) {
  return new Promise((resolve, reject) => exec(bin, ['api', 'statsquery', `--server=127.0.0.1:${port}`, '-pattern', ''], { env, cwd, windowsHide: true, timeout: 4000, maxBuffer: 4 * 1024 * 1024 }, (err, stdout) => {
    if (err) return reject(err);
    try { resolve(JSON.parse(String(stdout) || '{}')); } catch (e) { reject(e); }
  }));
}

/* ---------- сборщик ---------- */
export class StatsCollector {
  // getInfo() → null (нет подключения) или { kind: 'xray'|'singbox', apiPort, secret, bin, env, cwd, accessFile, servers: Map(id→имя) }
  constructor({ getInfo, emit = () => {}, interval = 1500, clash = clashGet, xray = xrayQuery, ttl = 15000 }) {
    Object.assign(this, { getInfo, emit, interval, clash, xray, ttl });
    this.timer = null;
    this.until = 0;
    this.prev = null;
    this.offset = 0;
    this.recent = [];
    this.live = [];
    this.last = null;
    this.errors = 0;
    this.seq = 0;
  }

  // Панель открыта: вызывается каждые несколько секунд, пока её видно. Без вызовов опрос сам останавливается.
  watch() {
    this.until = Date.now() + this.ttl;
    if (!this.timer) {
      this.timer = setInterval(() => this.tick().catch(() => {}), this.interval);
      this.timer.unref?.();
      this.tick().catch(() => {});
    }
  }

  stop() { clearInterval(this.timer); this.timer = null; this.prev = null; this.last = null; this.live = []; }

  reset() { this.prev = null; this.offset = 0; this.recent = []; this.live = []; this.last = null; this.errors = 0; }

  async tick() {
    if (Date.now() > this.until) return this.stop();
    const info = this.getInfo();
    if (!info) { this.prev = null; this.last = null; this.emit('traffic', null); return null; }
    const now = Date.now();
    let cur;
    try {
      if (info.kind === 'singbox') {
        const c = parseClash(await this.clash({ port: info.apiPort, secret: info.secret }, '/connections'));
        this.live = c.list;
        cur = { up: c.up, down: c.down, conns: c.list.length, memory: c.memory };
      } else {
        const s = parseXrayStats(await this.xray({ bin: info.bin, port: info.apiPort, env: info.env, cwd: info.cwd }));
        await this.tailAccess(info.accessFile);
        cur = { up: s.up, down: s.down, via: s.via, direct: s.direct, conns: this.recent.length };
      }
      this.errors = 0;
    } catch (e) {
      if (++this.errors === 1) return null; // одиночный сбой при старте ядра — не показываем
      this.last = { ...(this.last ?? {}), error: String(e.message ?? e) };
      this.emit('traffic', this.last);
      return this.last;
    }
    const dt = this.prev ? Math.max(0.2, (now - this.prev.at) / 1000) : null;
    const rate = (a, b) => (dt && a >= b ? Math.round((a - b) / dt) : 0);
    this.last = {
      at: now, kind: info.kind, up: cur.up, down: cur.down,
      upSpeed: this.prev ? rate(cur.up, this.prev.up) : 0, downSpeed: this.prev ? rate(cur.down, this.prev.down) : 0,
      conns: cur.conns, memory: cur.memory ?? null, via: cur.via ?? null, direct: cur.direct ?? null,
    };
    this.prev = { at: now, up: cur.up, down: cur.down };
    this.emit('traffic', this.last);
    return this.last;
  }

  async tailAccess(file) {
    if (!file) return;
    const st = await fs.stat(file).catch(() => null);
    if (!st) return;
    if (st.size < this.offset) this.offset = 0; // файл обрезан
    if (st.size - this.offset > 512 * 1024) this.offset = st.size - 512 * 1024;
    const len = st.size - this.offset;
    if (len <= 0) return;
    const fh = await fs.open(file, 'r');
    try {
      const buf = Buffer.alloc(len);
      await fh.read(buf, 0, len, this.offset);
      const text = buf.toString('utf8');
      const cut = text.lastIndexOf('\n');
      if (cut < 0) return; // строка ещё пишется
      this.offset += Buffer.byteLength(text.slice(0, cut + 1));
      for (const e of parseAccessLog(text.slice(0, cut))) { e.id = `${++this.seq}`; this.recent.push(e); }
      if (this.recent.length > 400) this.recent.splice(0, this.recent.length - 400);
    } finally { await fh.close(); }
  }

  // Для вкладки «Соединения»: свежие сверху
  connections() {
    const info = this.getInfo();
    if (!info) return { kind: null, total: 0, list: [], ...aggregate([], new Map()) };
    if (info.kind === 'singbox') {
      const list = [...this.live].sort((a, b) => b.start - a.start).slice(0, 300);
      return { kind: 'singbox', total: this.live.length, list: list.map((c) => ({ ...c, outboundLabel: outboundLabel(c.outbound, info.servers) })), ...aggregate(this.live, info.servers) };
    }
    const list = [...this.recent].reverse().slice(0, 300);
    const agg = aggregate(this.recent.map((c) => ({ ...c, process: '', up: 0, down: 0 })), info.servers);
    return { kind: 'xray', total: this.recent.length, list: list.map((c) => ({ ...c, outboundLabel: outboundLabel(c.outbound, info.servers), process: '', up: 0, down: 0 })), byProcess: [], byOutbound: agg.byOutbound };
  }
}
