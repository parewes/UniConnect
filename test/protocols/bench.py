#!/usr/bin/env python3
# Стенд протоколов UniConnect: для каждого протокола — локальный сервер, клиент UniConnect (ссылка → генератор → ядро),
# через него загружается страница (TCP) и идёт UDP-эхо. Плюс AmneziaWG/WireGuard (свой сервер) и трафик Telegram.
# Запуск: CORE=… XRAY=… AWGSRV=… [GEN=ucgen] python3 bench.py [фильтр…]. Код выхода 1, если что-то не прошло.
import base64, json, os, socket, struct, subprocess, sys, threading, time, http.server, urllib.parse

HERE = os.path.dirname(os.path.abspath(__file__))
PT = os.environ.get('WORK', '/tmp/uc-bench')
os.makedirs(f'{PT}/w', exist_ok=True)
CORE = os.environ['CORE']                      # uniconnect-core
XRAY = os.environ['XRAY']                      # сервер Xray (для XHTTP)
AWGSRV = os.environ['AWGSRV']                  # тестовый сервер AmneziaWG (awgsrv/)
GEN = os.environ.get('GEN')                    # генератор конфига: Go (desktop/cmd/ucgen) или, если не задан, JS (gen.mjs)
HOSTIP = os.environ.get('HOSTIP') or __import__('subprocess').run(['hostname', '-I'], capture_output=True, text=True).stdout.split()[0]
CERT, KEY = f'{PT}/cert.pem', f'{PT}/key.pem'
if not os.path.exists(CERT):
    __import__('subprocess').run(['openssl', 'req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:prime256v1', '-nodes', '-keyout', KEY, '-out', CERT,
                                   '-days', '30', '-subj', '/CN=test.local', '-addext', 'subjectAltName=DNS:test.local'], check=True, capture_output=True)
UUID = '11111111-2222-3333-4444-555555555555'
RPRIV, RPUB = '-A1TNlfirOnAPzxqnviPfj_WxY05upXkXeDdN4rBUFg', 'UZAGAAGs_savA_w12JDCd0W8CxRRPhyvVO3TcehJqQY'
SID = 'ab12'
procs = []

def start(cmd, log):
    p = subprocess.Popen(cmd, stdout=open(log, 'w'), stderr=subprocess.STDOUT)
    procs.append(p); return p

def stop_all():
    for p in procs:
        try: p.terminate(); p.wait(3)
        except Exception: p.kill()
    procs.clear()

# --- цель: HTTP и UDP-эхо, доступные только по имени target.test (его знает только сервер) ---
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        b = b'OK-TARGET'; self.send_response(200); self.send_header('Content-Length', str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_POST(self):
        self.rfile.read(int(self.headers.get('Content-Length') or 0)); self.do_GET()
    def log_message(self, *a): pass
threading.Thread(target=http.server.ThreadingHTTPServer(('127.0.0.1', 18080), H).serve_forever, daemon=True).start()
def udp_echo():
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.bind(('127.0.0.1', 18081))
    while True:
        d, a = s.recvfrom(2048); s.sendto(b'ECHO:' + d, a)
threading.Thread(target=udp_echo, daemon=True).start()
# REALITY маскируется под этот TLS-сервер
json.dump({'log': {'level': 'error'}, 'inbounds': [{'type': 'trojan', 'listen': '127.0.0.1', 'listen_port': 8443, 'users': [{'password': 'x'}], 'tls': {'enabled': True, 'server_name': 'test.local', 'certificate_path': CERT, 'key_path': KEY}}], 'outbounds': [{'type': 'block', 'tag': 'b'}]}, open(f'{PT}/w/tls.json', 'w'))
start([CORE, 'run', '-c', f'{PT}/w/tls.json'], f'{PT}/w/tls.log')

def sb_server(inbound, name):
    cfg = {'log': {'level': 'warn'},
           'dns': {'servers': [{'type': 'hosts', 'tag': 'h', 'predefined': {'target.test': ['127.0.0.1']}}]},
           'inbounds': [inbound], 'outbounds': [{'type': 'direct', 'tag': 'direct'}],
           'route': {'default_domain_resolver': 'h'}}
    path = f'{PT}/w/srv-{name}.json'; json.dump(cfg, open(path, 'w'))
    start([CORE, 'run', '-c', path], f'{PT}/w/srv-{name}.log')

def xray_server(inbound, name):
    cfg = {'log': {'loglevel': 'warning'}, 'dns': {'hosts': {'target.test': '127.0.0.1'}},
           'inbounds': [inbound], 'outbounds': [{'protocol': 'freedom', 'settings': {'domainStrategy': 'UseIP', 'firewall': [{'action': 'allow'}]}}]}
    path = f'{PT}/w/srv-{name}.json'; json.dump(cfg, open(path, 'w'))
    start([XRAY, 'run', '-c', path], f'{PT}/w/srv-{name}.log')

TLS = lambda alpn=None: {'enabled': True, 'server_name': 'test.local', 'certificate_path': CERT, 'key_path': KEY, **({'alpn': alpn} if alpn else {})}
REALITY = {'enabled': True, 'server_name': 'test.local', 'reality': {'enabled': True, 'handshake': {'server': '127.0.0.1', 'server_port': 8443}, 'private_key': RPRIV, 'short_id': [SID]}}
XTLS = {'certificates': [{'certificateFile': CERT, 'keyFile': KEY}]}
XREAL = {'target': '127.0.0.1:8443', 'serverNames': ['test.local'], 'privateKey': RPRIV, 'shortIds': [SID]}
q = urllib.parse.quote

def vmess(port, net, tls, path=''):
    j = {'v': '2', 'ps': 'vmess', 'add': '127.0.0.1', 'port': str(port), 'id': UUID, 'aid': '0', 'net': net, 'path': path, 'tls': tls, 'sni': 'test.local', 'allowInsecure': True}
    return 'vmess://' + base64.b64encode(json.dumps(j).encode()).decode()

# (имя, функция-сервер(port), ссылка(port), udp?)
CASES = [
 ('VLESS TCP TLS', lambda p, n: sb_server({'type': 'vless', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'uuid': UUID}], 'tls': TLS()}, n),
  lambda p: f'vless://{UUID}@127.0.0.1:{p}?type=tcp&security=tls&sni=test.local&allowInsecure=1', True),
 ('VLESS REALITY Vision', lambda p, n: sb_server({'type': 'vless', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'uuid': UUID, 'flow': 'xtls-rprx-vision'}], 'tls': REALITY}, n),
  lambda p: f'vless://{UUID}@127.0.0.1:{p}?type=tcp&security=reality&pbk={RPUB}&sid={SID}&sni=test.local&fp=chrome&flow=xtls-rprx-vision', True),
 ('VLESS WS TLS', lambda p, n: sb_server({'type': 'vless', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'uuid': UUID}], 'tls': TLS(), 'transport': {'type': 'ws', 'path': '/ws'}}, n),
  lambda p: f'vless://{UUID}@127.0.0.1:{p}?type=ws&path=%2Fws&security=tls&sni=test.local&allowInsecure=1', True),
 ('VLESS gRPC TLS', lambda p, n: sb_server({'type': 'vless', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'uuid': UUID}], 'tls': TLS(['h2']), 'transport': {'type': 'grpc', 'service_name': 'gs'}}, n),
  lambda p: f'vless://{UUID}@127.0.0.1:{p}?type=grpc&serviceName=gs&security=tls&sni=test.local&allowInsecure=1&alpn=h2', True),
 ('VLESS HTTPUpgrade', lambda p, n: sb_server({'type': 'vless', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'uuid': UUID}], 'transport': {'type': 'httpupgrade', 'path': '/hu'}}, n),
  lambda p: f'vless://{UUID}@127.0.0.1:{p}?type=httpupgrade&path=%2Fhu&security=none', True),
 ('VLESS XHTTP REALITY (Xray)', lambda p, n: xray_server({'listen': '127.0.0.1', 'port': p, 'protocol': 'vless', 'settings': {'clients': [{'id': UUID}], 'decryption': 'none'},
   'streamSettings': {'network': 'xhttp', 'xhttpSettings': {'path': '/xh'}, 'security': 'reality', 'realitySettings': XREAL}}, n),
  lambda p: f'vless://{UUID}@127.0.0.1:{p}?type=xhttp&path=%2Fxh&mode=auto&security=reality&pbk={RPUB}&sid={SID}&sni=test.local&fp=chrome', True),
 ('VLESS XHTTP TLS (Xray)', lambda p, n: xray_server({'listen': '127.0.0.1', 'port': p, 'protocol': 'vless', 'settings': {'clients': [{'id': UUID}], 'decryption': 'none'},
   'streamSettings': {'network': 'xhttp', 'xhttpSettings': {'path': '/xh'}, 'security': 'tls', 'tlsSettings': XTLS}}, n),
  lambda p: f'vless://{UUID}@127.0.0.1:{p}?type=xhttp&path=%2Fxh&mode=auto&security=tls&sni=test.local&allowInsecure=1&alpn=h2', True),
 ('VLESS TCP REALITY Vision (Xray)', lambda p, n: xray_server({'listen': '127.0.0.1', 'port': p, 'protocol': 'vless', 'settings': {'clients': [{'id': UUID, 'flow': 'xtls-rprx-vision'}], 'decryption': 'none'},
   'streamSettings': {'network': 'raw', 'security': 'reality', 'realitySettings': XREAL}}, n),
  lambda p: f'vless://{UUID}@127.0.0.1:{p}?type=tcp&security=reality&pbk={RPUB}&sid={SID}&sni=test.local&fp=chrome&flow=xtls-rprx-vision', True),
 ('VMess TCP', lambda p, n: sb_server({'type': 'vmess', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'uuid': UUID, 'alterId': 0}]}, n),
  lambda p: vmess(p, 'tcp', ''), True),
 ('VMess WS TLS', lambda p, n: sb_server({'type': 'vmess', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'uuid': UUID, 'alterId': 0}], 'tls': TLS(), 'transport': {'type': 'ws', 'path': '/vm'}}, n),
  lambda p: vmess(p, 'ws', 'tls', '/vm'), True),
 ('Trojan TLS', lambda p, n: sb_server({'type': 'trojan', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'password': 'pw'}], 'tls': TLS()}, n),
  lambda p: f'trojan://pw@127.0.0.1:{p}?security=tls&sni=test.local&allowInsecure=1', True),
 ('Trojan WS TLS', lambda p, n: sb_server({'type': 'trojan', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'password': 'pw'}], 'tls': TLS(), 'transport': {'type': 'ws', 'path': '/tw'}}, n),
  lambda p: f'trojan://pw@127.0.0.1:{p}?type=ws&path=%2Ftw&security=tls&sni=test.local&allowInsecure=1', True),
 ('Shadowsocks AES-256-GCM', lambda p, n: sb_server({'type': 'shadowsocks', 'listen': '127.0.0.1', 'listen_port': p, 'method': 'aes-256-gcm', 'password': 'pw'}, n),
  lambda p: f"ss://{base64.b64encode(b'aes-256-gcm:pw').decode()}@127.0.0.1:{p}", True),
 ('Shadowsocks ChaCha20', lambda p, n: sb_server({'type': 'shadowsocks', 'listen': '127.0.0.1', 'listen_port': p, 'method': 'chacha20-ietf-poly1305', 'password': 'pw'}, n),
  lambda p: f"ss://{base64.b64encode(b'chacha20-ietf-poly1305:pw').decode()}@127.0.0.1:{p}", True),
 ('Shadowsocks 2022', lambda p, n: sb_server({'type': 'shadowsocks', 'listen': '127.0.0.1', 'listen_port': p, 'method': '2022-blake3-aes-128-gcm', 'password': 'AAAAAAAAAAAAAAAAAAAAAA=='}, n),
  lambda p: f"ss://{q('2022-blake3-aes-128-gcm')}:{q('AAAAAAAAAAAAAAAAAAAAAA==')}@127.0.0.1:{p}", True),
 ('Hysteria2', lambda p, n: sb_server({'type': 'hysteria2', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'password': 'pw'}], 'tls': TLS(['h3'])}, n),
  lambda p: f'hysteria2://pw@127.0.0.1:{p}?sni=test.local&insecure=1', True),
 ('Hysteria2 + obfs', lambda p, n: sb_server({'type': 'hysteria2', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'password': 'pw'}], 'obfs': {'type': 'salamander', 'password': 'ob'}, 'tls': TLS(['h3'])}, n),
  lambda p: f'hysteria2://pw@127.0.0.1:{p}?sni=test.local&insecure=1&obfs=salamander&obfs-password=ob', True),
 ('Hysteria v1 (mihomo)', lambda p, n: sb_server({'type': 'hysteria', 'listen': '127.0.0.1', 'listen_port': p, 'up_mbps': 100, 'down_mbps': 100, 'users': [{'auth_str': 'pw'}], 'tls': TLS(['h3'])}, n),
  lambda p: f'hysteria://127.0.0.1:{p}?protocol=udp&auth=pw&peer=test.local&insecure=1&upmbps=50&downmbps=50&alpn=h3', True),
 ('TUIC v5', lambda p, n: sb_server({'type': 'tuic', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'uuid': UUID, 'password': 'pw'}], 'congestion_control': 'bbr', 'tls': TLS(['h3'])}, n),
  lambda p: f'tuic://{UUID}:pw@127.0.0.1:{p}?sni=test.local&insecure=1&congestion_control=bbr&alpn=h3&udp_relay_mode=native', True),
 ('AnyTLS (mihomo)', lambda p, n: sb_server({'type': 'anytls', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'password': 'pw'}], 'tls': TLS()}, n),
  lambda p: f'anytls://pw@127.0.0.1:{p}?sni=test.local&insecure=1', True),
 ('SOCKS5', lambda p, n: sb_server({'type': 'socks', 'listen': '127.0.0.1', 'listen_port': p, 'users': [{'username': 'u', 'password': 'p'}]}, n),
  lambda p: f'socks://u:p@127.0.0.1:{p}', True),
]

def socks_udp(port, payload=b'ping', host='target.test', dport=18081):
    s = socket.create_connection(('127.0.0.1', port), timeout=6)
    s.sendall(b'\x05\x01\x00'); s.recv(2)
    s.sendall(b'\x05\x03\x00\x01\x00\x00\x00\x00\x00\x00'); r = s.recv(64)
    rport = struct.unpack('>H', r[8:10])[0]
    u = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); u.settimeout(6)
    h = host.encode()
    hdr = b'\x00\x00\x00\x03' + bytes([len(h)]) + h + struct.pack('>H', dport) if not host[0].isdigit() else b'\x00\x00\x00\x01' + socket.inet_aton(host) + struct.pack('>H', dport)
    for _ in range(3):
        u.sendto(hdr + payload, ('127.0.0.1', rport))
        try:
            d, _ = u.recvfrom(2048)
            return b'ECHO:' + payload in d
        except socket.timeout: continue
    return False

def curl(args, url='http://target.test:18080/'):
    r = subprocess.run(['curl', '-s', '-m', '8', *args, url], capture_output=True, text=True)
    return r.stdout.strip() == 'OK-TARGET' or r.stdout.strip() == 'OK-AWG', r.stdout.strip()[:60] or r.stderr.strip()[:80]

def run_client(name, kind, inp, idx, extra=None, url='http://target.test:18080/', udp=True, udp_target=('target.test', 18081)):
    socks, http_ = 30000 + idx, 31000 + idx
    cfgp = f'{PT}/w/cli-{idx}.json'
    g = subprocess.run(([GEN] if GEN else ['node', f'{HERE}/gen.mjs']) + [kind, inp, cfgp, str(socks), str(http_)] + ([json.dumps(extra)] if extra else []), capture_output=True, text=True)
    if g.returncode:
        return {'name': name, 'ok': False, 'why': 'генератор: ' + (g.stderr.strip().splitlines() or ['?'])[-1][:150]}
    info = json.loads(g.stdout)
    chk = subprocess.run([CORE, 'check', '-c', cfgp], capture_output=True, text=True)
    if chk.returncode:
        return {'name': name, 'ok': False, 'why': 'конфиг не принят ядром: ' + chk.stderr.strip()[-200:]}
    p = start([CORE, 'run', '-c', cfgp], f'{PT}/w/cli-{idx}.log')
    time.sleep(2.0)
    ok1, o1 = curl(['--socks5-hostname', f'127.0.0.1:{socks}'], url)
    ok2, o2 = curl(['-x', f'http://127.0.0.1:{http_}'], url)
    u = None
    if udp:
        try: u = socks_udp(socks, host=udp_target[0], dport=udp_target[1])
        except Exception as e: u = False
    p.terminate()
    log = open(f'{PT}/w/cli-{idx}.log').read()
    errs = [l for l in log.splitlines() if 'ERROR' in l or 'FATAL' in l][:3]
    return {'name': name, 'ok': ok1 and ok2, 'socks': ok1, 'http': ok2, 'udp': u, 'outbound': info['outbound'], 'warn': info['warnings'], 'why': '' if ok1 and ok2 else (o1 + ' | ' + ' / '.join(e[-160:] for e in errs))}


# --- AmneziaWG / WireGuard: свой userspace-сервер (awgsrv), внутри туннеля сайт 10.66.0.1 и «Telegram» 149.154.167.41 ---
def awg_case(idx, endpoint, label, junk=True, extra=None, url='http://tun.test/'):
    p = subprocess.Popen([AWGSRV, str(20300 + idx)] + (['awg'] if junk else []), stdout=subprocess.PIPE, text=True); procs.append(p)
    k = json.loads(p.stdout.readline())
    obf = "Jc = 4\nJmin = 40\nJmax = 70\nS1 = 15\nS2 = 32\nH1 = 1111111\nH2 = 2222222\nH3 = 3333333\nH4 = 4444444\n" if junk else ""
    conf = f"[Interface]\nPrivateKey = {k['clientPriv']}\nAddress = 10.66.0.2/32\n{obf}\n[Peer]\nPublicKey = {k['serverPub']}\nEndpoint = {endpoint}:{20300 + idx}\nAllowedIPs = 0.0.0.0/0\n"
    path = f'{PT}/w/awg{idx}.conf'; open(path, 'w').write(conf)
    return run_client(label, 'conf', path, 80 + idx, extra={'hosts': {'tun.test': '10.66.0.1'}, **(extra or {})}, url=url, udp=True, udp_target=('tun.test', 7))

# --- Telegram через VPN: сервер подменяет адреса Telegram на локальный сайт ---
TG = ['149.154.160.0/20', '91.108.4.0/22', '91.108.56.0/22']
def tg_server(inbound, name):
    cfg = {'log': {'level': 'warn'}, 'inbounds': [inbound], 'outbounds': [{'type': 'direct', 'tag': 'direct'}],
           'route': {'rules': [{'ip_cidr': TG, 'action': 'route', 'outbound': 'direct', 'override_address': '127.0.0.1', 'override_port': 18080}]}}
    path = f'{PT}/w/tg-{name}.json'; json.dump(cfg, open(path, 'w')); start([CORE, 'run', '-c', path], f'{PT}/w/tg-{name}.log')
def tg_check(label, kind, inp, idx, extra=None):
    socks, http_ = 30000 + idx, 31000 + idx; cfgp = f'{PT}/w/tgc-{idx}.json'
    subprocess.run(([GEN] if GEN else ['node', f'{HERE}/gen.mjs']) + [kind, inp, cfgp, str(socks), str(http_)] + ([json.dumps(extra)] if extra else []), check=True, capture_output=True)
    p = start([CORE, 'run', '-c', cfgp], f'{PT}/w/tgc-{idx}.log'); time.sleep(2)
    a = curl(['--socks5-hostname', f'127.0.0.1:{socks}'], 'http://149.154.167.41/api')
    b = curl(['-x', f'http://127.0.0.1:{http_}', '-X', 'POST', '-d', 'x'], 'http://149.154.167.41/api')
    p.terminate()
    return {'name': label, 'ok': a[0] and b[0], 'socks': a[0], 'http': b[0], 'udp': None, 'why': '' if a[0] and b[0] else f'{a[1]} | {b[1]}'}

if __name__ == '__main__':
    only = [x.lower() for x in sys.argv[1:]]
    want = lambda n: not only or any(o in n.lower() for o in only)
    res = []
    dns = subprocess.Popen([sys.executable, f'{HERE}/fakedns.py', HOSTIP]); procs.append(dns)
    LD = {'localDns': {'type': 'DoU', 'address': f'{HOSTIP}:15353'}}
    def add(r):
        if r.get('udp') is False:  # UDP проверялся и не прошёл — это тоже поломка (игры, звонки, QUIC)
            r['ok'] = False; r['why'] = (r.get('why') or '') + ' UDP не прошёл'
        res.append(r)
        print(('OK  ' if r['ok'] else 'FAIL'), r['name'].ljust(44), 'UDP:', {True: 'да', False: 'нет', None: '—'}[r.get('udp')], '' if r['ok'] else r.get('why', '')[:300], flush=True)
    try:
        time.sleep(1)
        for i, (name, srv, link, udp) in enumerate(CASES):
            if not want(name): continue
            port = 20000 + i
            srv(port, f'c{i}'); time.sleep(1.2)
            add(run_client(name, 'link', link(port), i, udp=udp, extra={'hosts': {'target.test': '127.0.0.1'}} if 'mihomo' in name else None))
        for idx, ep, label, junk, extra in [(0, HOSTIP, 'AmneziaWG (адрес — IP)', True, None), (1, 'awg.test', 'AmneziaWG (адрес — домен)', True, LD),
                                            (2, HOSTIP, 'WireGuard (адрес — IP)', False, None), (3, 'awg.test', 'WireGuard (адрес — домен)', False, LD)]:
            if want(label): add(awg_case(idx, ep, label, junk, extra))
        if want('telegram'):
            tg_server({'type': 'vless', 'listen': '127.0.0.1', 'listen_port': 20501, 'users': [{'uuid': UUID, 'flow': 'xtls-rprx-vision'}], 'tls': REALITY}, 'r')
            tg_server({'type': 'hysteria2', 'listen': '127.0.0.1', 'listen_port': 20502, 'users': [{'password': 'pw'}], 'tls': TLS(['h3'])}, 'h')
            time.sleep(1.5)
            add(tg_check('Telegram через VLESS REALITY', 'link', f'vless://{UUID}@127.0.0.1:20501?type=tcp&security=reality&pbk={RPUB}&sid={SID}&sni=test.local&fp=chrome&flow=xtls-rprx-vision', 91))
            add(tg_check('Telegram через Hysteria2', 'link', 'hysteria2://pw@127.0.0.1:20502?sni=test.local&insecure=1', 92))
            p = subprocess.Popen([AWGSRV, '20503', 'awg'], stdout=subprocess.PIPE, text=True); procs.append(p); k = json.loads(p.stdout.readline())
            path = f'{PT}/w/tgawg.conf'
            open(path, 'w').write(f"[Interface]\nPrivateKey = {k['clientPriv']}\nAddress = 10.66.0.2/32\nJc = 4\nJmin = 40\nJmax = 70\nS1 = 15\nS2 = 32\nH1 = 1111111\nH2 = 2222222\nH3 = 3333333\nH4 = 4444444\n\n[Peer]\nPublicKey = {k['serverPub']}\nEndpoint = awg.test:20503\nAllowedIPs = 0.0.0.0/0\n")
            add(tg_check('Telegram через AmneziaWG (адрес — домен)', 'conf', path, 93, LD))
    finally:
        stop_all()
    json.dump(res, open(f'{PT}/results.json', 'w'), ensure_ascii=False, indent=1)
    bad = [r['name'] for r in res if not r['ok']]
    print(f"\nИтого: {len(res) - len(bad)} из {len(res)} прошли" + (f"; не прошли: {', '.join(bad)}" if bad else ''))
    sys.exit(1 if bad else 0)
