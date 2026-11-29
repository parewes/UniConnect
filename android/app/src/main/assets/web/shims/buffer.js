// Минимальный Buffer (как в Node) для общих модулей UniConnect: base64 / utf8 / hex.
(function () {
  const B64 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/';
  const LOOKUP = new Int16Array(256).fill(-1);
  for (let i = 0; i < B64.length; i++) LOOKUP[B64.charCodeAt(i)] = i;
  LOOKUP['-'.charCodeAt(0)] = 62; LOOKUP['_'.charCodeAt(0)] = 63;

  // как Node: лишние символы пропускаются, '=' заканчивает данные
  function decodeB64(str) {
    const out = [];
    let acc = 0, bits = 0;
    for (let i = 0; i < str.length; i++) {
      const c = str.charCodeAt(i);
      if (c === 61) break; // '='
      const v = c < 256 ? LOOKUP[c] : -1;
      if (v < 0) continue;
      acc = (acc << 6) | v; bits += 6;
      if (bits >= 8) { bits -= 8; out.push((acc >> bits) & 0xff); }
    }
    return out;
  }
  function encodeB64(bytes) {
    let s = '';
    for (let i = 0; i < bytes.length; i += 3) {
      const a = bytes[i], b = bytes[i + 1], c = bytes[i + 2];
      s += B64[a >> 2] + B64[((a & 3) << 4) | ((b ?? 0) >> 4)]
        + (b === undefined ? '=' : B64[((b & 15) << 2) | ((c ?? 0) >> 6)])
        + (c === undefined ? '=' : B64[c & 63]);
    }
    return s;
  }
  const enc = new TextEncoder();
  const dec = new TextDecoder('utf-8');

  class Buffer extends Uint8Array {
    static from(input, encoding) {
      if (typeof input === 'string') {
        const e = (encoding || 'utf8').toLowerCase();
        if (e === 'base64' || e === 'base64url') return new Buffer(decodeB64(input));
        if (e === 'hex') { const a = []; for (let i = 0; i + 1 < input.length; i += 2) a.push(parseInt(input.slice(i, i + 2), 16)); return new Buffer(a); }
        if (e === 'latin1' || e === 'binary') return new Buffer([...input].map((ch) => ch.charCodeAt(0) & 255));
        return new Buffer(enc.encode(input));
      }
      if (input instanceof ArrayBuffer) return new Buffer(new Uint8Array(input));
      return new Buffer(input);
    }
    static isBuffer(x) { return x instanceof Buffer; }
    static alloc(n) { return new Buffer(n); }
    static concat(list) {
      const out = new Buffer(list.reduce((n, b) => n + b.length, 0));
      let o = 0; for (const b of list) { out.set(b, o); o += b.length; }
      return out;
    }
    toString(encoding) {
      const e = (encoding || 'utf8').toLowerCase();
      if (e === 'base64') return encodeB64(this);
      if (e === 'hex') return [...this].map((x) => x.toString(16).padStart(2, '0')).join('');
      if (e === 'latin1' || e === 'binary') return String.fromCharCode(...this);
      return dec.decode(this);
    }
  }
  globalThis.Buffer = Buffer;
  globalThis.process = globalThis.process || { platform: 'android', env: {}, versions: {} };
})();
