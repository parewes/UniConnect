// node:zlib inflateSync — распаковка делается в Kotlin (java.util.zip.Inflater), вызов синхронный
export function inflateSync(buf) {
  const bridge = globalThis.UCAndroid;
  if (!bridge?.inflate) throw new Error('Распаковка недоступна');
  const out = bridge.inflate(globalThis.Buffer.from(buf).toString('base64'));
  if (!out) throw new Error('Не удалось распаковать');
  return globalThis.Buffer.from(out, 'base64');
}
export default { inflateSync };
