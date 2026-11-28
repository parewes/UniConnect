// Какое ядро может запустить сервер (с учётом мостов) и какое выбрать.

export const CORES = {
  xray: { id: 'xray', label: 'Xray' },
  singbox: { id: 'singbox', label: 'sing-box' },
  awg: { id: 'awg', label: 'AmneziaWG' },
};

const XRAY_PROTOCOLS = new Set(['vless', 'vmess', 'trojan', 'shadowsocks', 'wireguard']);
const SINGBOX_PROTOCOLS = new Set(['vless', 'vmess', 'trojan', 'shadowsocks', 'hysteria2', 'tuic', 'wireguard', 'socks']);

export const isXhttp = (s) => s.protocol === 'vless' && ['xhttp', 'splithttp'].includes(s.stream?.network);

// Цепочка: [выходной сервер, мост 1, мост 2…]. Трафик идёт клиент → мост → … → выходной сервер.
export function chainOf(server, byId, max = 3) {
  const chain = [server];
  const seen = new Set([server.id]);
  let cur = server;
  while (cur.via) {
    const next = byId.get(cur.via);
    if (!next) throw new Error(`Мост для «${cur.name}» не найден. Выберите его заново на вкладке «Мосты и WARP».`);
    if (seen.has(next.id)) throw new Error('Цепочка мостов замкнулась в кольцо.');
    chain.push(next); seen.add(next.id); cur = next;
    if (chain.length > max + 1) throw new Error(`Слишком длинная цепочка мостов (максимум ${max}).`);
  }
  return chain;
}

// → null, если ядро справится, иначе текст причины
export function whyNot(core, server, byId) {
  const chain = chainOf(server, byId);
  if (core === 'awg') {
    if (server.protocol !== 'amneziawg') return 'движок AmneziaWG запускает только свои серверы';
    if (chain.length > 2) return 'AmneziaWG поддерживает один мост';
    const bridge = chain[1];
    if (bridge && (!XRAY_PROTOCOLS.has(bridge.protocol) || bridge.protocol === 'wireguard')) return 'мост для AmneziaWG должен быть сервером VLESS, VMess, Trojan или Shadowsocks';
    return null;
  }
  if (chain.some((s) => s.protocol === 'amneziawg')) return 'AmneziaWG запускается только своим движком';
  for (const s of chain) {
    if (core === 'xray') {
      if (!XRAY_PROTOCOLS.has(s.protocol)) return `${s.protocol.toUpperCase()} не поддерживается в Xray`;
      if (s.protocol === 'wireguard' && chain.length > 1) return 'WARP/WireGuard в цепочке мостов работает только в sing-box';
    } else {
      if (!SINGBOX_PROTOCOLS.has(s.protocol)) return `${s.protocol.toUpperCase()} не поддерживается в sing-box`;
      if (isXhttp(s)) return 'XHTTP работает только в Xray (sing-box его не умеет)';
    }
  }
  return null;
}

// WARP/WireGuard через мост на XHTTP: ни одно ядро не умеет цепочку целиком (WireGuard в цепочке — только sing-box,
// XHTTP — только Xray). Выход — связка: вспомогательный Xray (SOCKS с UDP) держит мост, sing-box гонит WireGuard через него.
export function hybridPlan(server, byId) {
  let chain;
  try { chain = chainOf(server, byId); } catch { return null; }
  if (chain.length !== 2) return null;
  const [exit, bridge] = chain;
  if (exit.protocol !== 'wireguard' || bridge.protocol === 'wireguard' || !XRAY_PROTOCOLS.has(bridge.protocol) || !isXhttp(bridge)) return null;
  return { exit, bridge };
}

// Какие ядра вообще умеют этот сервер (для подсказок в списке)
export function enginesFor(server, byId) {
  try { return Object.keys(CORES).filter((c) => !whyNot(c, server, byId)); } catch { return []; }
}

// pref: 'auto' | 'xray' | 'singbox'; installed: { xray: bool, singbox: bool }
export function pickCore(server, byId, pref, installed) {
  if (server.protocol === 'amneziawg') pref = 'auto'; // у AmneziaWG один движок, выбор ядра не влияет
  const can = enginesFor(server, byId);
  chainOf(server, byId); // бросит понятную ошибку про мост
  const explain = () => Object.keys(CORES).map((c) => `${CORES[c].label}: ${whyNot(c, server, byId) ?? 'подходит'}`).join('; ');

  if (pref === 'xray' || pref === 'singbox') {
    const why = whyNot(pref, server, byId);
    if (why) throw new Error(`Выбрано ядро ${CORES[pref].label}, но ${why}. Переключите ядро на «Авто» в Настройки → Ядра.`);
    if (!installed[pref]) throw new Error(`Ядро ${CORES[pref].label} не установлено. Скачайте его в Настройки → Ядра.`);
    return pref;
  }
  if (!can.length) throw new Error(`Этот сервер не получится запустить ни одним ядром. ${explain()}`);
  const ready = can.filter((c) => installed[c]);
  if (ready.length) return ready[0]; // xray приоритетнее: у него полный набор маршрутизации
  throw new Error(`Для этого сервера нужно ядро ${CORES[can[0]].label}. Скачайте его в Настройки → Ядра.`);
}
