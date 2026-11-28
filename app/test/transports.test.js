import test from 'node:test';
import assert from 'node:assert/strict';
import { parseServerLink } from '../src/links.js';
import { buildOutbound } from '../src/xray.js';
import { xrayOnly } from '../src/cores.js';
import { fpForBrowser, applyFingerprint } from '../src/browserfp.js';

const U = '11111111-2222-3333-4444-555555555555';
const ss = (l) => buildOutbound(parseServerLink(l), 'p', []).streamSettings;

test('транспорты VLESS из панели: RAW, mKCP, WebSocket, gRPC, HTTPUpgrade, XHTTP, XDRIVE', () => {
  assert.equal(ss(`vless://${U}@a:1?type=raw&security=none#r`).network, 'raw');
  const http = ss(`vless://${U}@a:1?type=tcp&headerType=http&host=ya.ru&path=/a&security=none#h`);
  assert.deepEqual(http.rawSettings.header.request, { path: ['/a'], headers: { Host: ['ya.ru'] } });
  const kcp = ss(`vless://${U}@a:1?type=kcp&headerType=wechat&seed=s1&security=none#k`);
  assert.equal(kcp.network, 'kcp');
  assert.deepEqual(kcp.finalmask.udp, [{ type: 'mkcp-legacy', settings: { header: 'wechat', value: undefined } }, { type: 'mkcp-legacy', settings: { value: 's1' } }]);
  assert.deepEqual(ss(`vless://${U}@a:1?type=httpupgrade&path=/u&host=h&security=none#u`).httpupgradeSettings, { path: '/u', host: 'h' });
  assert.equal(ss(`vless://${U}@a:1?type=grpc&serviceName=g&mode=multi&security=none#g`).grpcSettings.multiMode, true);
  const xd = parseServerLink(`vless://${U}@a:1?type=xdrive&encryption=mlkem768x25519plus.native.0rtt.K&security=none&extra=${encodeURIComponent('{"service":"local"}')}#x`);
  assert.equal(buildOutbound(xd, 'p', []).settings.encryption ?? buildOutbound(xd, 'p', []).settings.vnext[0].users[0].encryption, 'mlkem768x25519plus.native.0rtt.K');
  assert.deepEqual(buildOutbound(xd, 'p', []).streamSettings.xdriveSettings, { service: 'local' });
});

test('что умеет только Xray, идёт через Xray-часть ядра', () => {
  for (const t of ['xhttp', 'kcp', 'mkcp', 'xdrive']) assert.ok(xrayOnly(parseServerLink(`vless://${U}@a:1?type=${t}#x`)), t);
  assert.ok(xrayOnly(parseServerLink(`vless://${U}@a:1?type=tcp&headerType=http#x`)));
  assert.ok(xrayOnly(parseServerLink(`vless://${U}@a:1?type=tcp&encryption=mlkem768x25519plus.native.0rtt.K#x`)));
  for (const t of ['tcp', 'raw', 'ws', 'grpc', 'httpupgrade']) assert.equal(xrayOnly(parseServerLink(`vless://${U}@a:1?type=${t}#x`)), null, t);
});

test('маскировка TLS: отпечаток по браузеру по умолчанию', () => {
  assert.equal(fpForBrowser('ChromeHTML').fp, 'chrome');
  assert.equal(fpForBrowser('MSEdgeHTM').fp, 'edge');
  assert.equal(fpForBrowser('FirefoxURL-308046B0AF4A39CB').fp, 'firefox');
  assert.equal(fpForBrowser('YandexHTML').fp, 'chrome');
  assert.equal(fpForBrowser('com.apple.safari').fp, 'safari');
  assert.equal(fpForBrowser('firefox.desktop').fp, 'firefox');
  const list = [{ id: 1, stream: { security: 'reality', fp: 'chrome' } }, { id: 2, stream: { security: 'none' } }, { id: 3, protocol: 'hysteria2' }];
  const out = applyFingerprint(list, 'auto', 'firefox');
  assert.equal(out[0].stream.fp, 'firefox');
  assert.equal(out[1].stream.fp, undefined, 'без TLS отпечаток не нужен');
  assert.equal(applyFingerprint(list, 'server', 'firefox')[0].stream.fp, 'chrome', '«как в подписке» ничего не меняет');
});
