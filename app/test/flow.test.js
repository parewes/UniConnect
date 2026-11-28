import test from 'node:test';
import assert from 'node:assert/strict';
import { sbFlow } from '../src/singbox.js';

test('sing-box flow: Xray Vision variants map to xtls-rprx-vision', () => {
  assert.equal(sbFlow('xtls-rprx-vision-udp443'), 'xtls-rprx-vision');
  assert.equal(sbFlow('xtls-rprx-vision'), 'xtls-rprx-vision');
  assert.equal(sbFlow(''), undefined);
  assert.equal(sbFlow(undefined), undefined);
});
