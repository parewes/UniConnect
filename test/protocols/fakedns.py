# мини-DNS для стенда: awg.test → адрес машины (аргумент), остальное — NXDOMAIN
import socket, struct, sys
HOST = sys.argv[1] if len(sys.argv) > 1 else '127.0.0.1'
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.bind((HOST, 15353))  # не 5353: там mDNS (занят в Windows и macOS)
while True:
    d, a = s.recvfrom(512)
    tid, flags, qd = d[:2], d[2:4], struct.unpack('>H', d[4:6])[0]
    i = 12; labels = []
    while d[i]: labels.append(d[i+1:i+1+d[i]].decode()); i += d[i] + 1
    q = d[12:i+5]; qtype = struct.unpack('>H', d[i+1:i+3])[0]; name = '.'.join(labels).lower()
    if name == 'awg.test' and qtype == 1:
        ans = b'\xc0\x0c' + struct.pack('>HHIH', 1, 1, 60, 4) + socket.inet_aton(HOST)
        s.sendto(tid + b'\x81\x80' + struct.pack('>HHHH', 1, 1, 0, 0) + q + ans, a)
    else:
        rc = b'\x81\x80' if name == 'awg.test' else b'\x81\x83'
        s.sendto(tid + rc + struct.pack('>HHHH', 1, 0, 0, 0) + q, a)
