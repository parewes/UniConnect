// Генератор для стенда (JS-версия): ссылка или .conf → конфиг ядра, вход SOCKS/HTTP вместо TUN.
// ссылка/конфиг → server (как в приложении) → конфиг ядра (как в приложении), только вход SOCKS/HTTP вместо TUN
import { parseServerLink } from '../../app/src/links.js';
import { parseWgConf } from '../../app/src/awg.js';
import { generateSingboxConfig } from '../../app/src/singbox.js';
import { defaultProfile } from '../../app/src/profile.js';
import fs from 'node:fs';
const [, , kind, input, out, socks, http, extra] = process.argv;
const srv = kind === 'conf' ? parseWgConf(fs.readFileSync(input, 'utf8'), 'awg') : parseServerLink(input);
srv.id ||= 'x1'; srv.name ||= 't';
const profile = defaultProfile();
const ex = extra ? JSON.parse(extra) : {};
if (ex.localDns) profile.localDns = ex.localDns;
if (ex.hosts) profile.dnsHosts = ex.hosts;
if (ex.directDomains) profile.rules.direct.domains = ex.directDomains;
const gen = generateSingboxConfig({ profile, servers: [srv], selectedServerId: srv.id, uni: true, ruleSetDir: 'rulesets',
  settings: { mode: ex.mode ?? 'global', tun: { enabled: false }, systemProxy: { enabled: true, socksPort: +socks, httpPort: +http, listen: '127.0.0.1' }, logLevel: 'info' } });
gen.config.log = { level: 'info', timestamp: true };
fs.writeFileSync(out, JSON.stringify(gen.config, null, 1));
console.log(JSON.stringify({ protocol: srv.protocol, warnings: gen.warnings, outbound: ([...gen.config.outbounds, ...(gen.config.endpoints || [])].find((o) => o.tag === 'proxy') || {}).type }));
