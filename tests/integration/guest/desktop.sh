#!/usr/bin/env bash
# Sourced by the agents scenario after the packages and user manager are ready.
set -euo pipefail
# shellcheck source=tests/integration/guest/guard.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/guard.sh"
runuser -u ituser -- python3 -IB - <<'PY'
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import os
from pathlib import Path
import socket
import stat
import struct
import subprocess
import threading
import time

os.chdir(Path.home() / 'inbox')
tool = './outpost-desktop'
Path(tool).chmod(0o755)


def desktop(*args, code=0):
    p = subprocess.run([tool, *args], text=True, capture_output=True, timeout=50)
    assert p.returncode == code, (args, p.returncode, p.stdout, p.stderr)
    return p.stdout.strip()


def start(name, seconds):
    line = desktop('start', name, '--timeout', str(seconds))
    assert line.startswith(name + ' running '), line
    viewer = Path(line.split()[2])
    assert viewer.is_socket() and stat.S_IMODE(viewer.stat().st_mode) == 0o600
    assert stat.S_IMODE(viewer.parent.stat().st_mode) == 0o700
    assert stat.S_IMODE((viewer.parent / 'Xauthority').stat().st_mode) == 0o600
    return viewer


def command(*args, code=0):
    return desktop('exec', 'demo', '--', *args, code=code)


def picture():
    path = Path(desktop('screenshot', 'demo'))
    assert path.parent == viewer.parent and stat.S_IMODE(path.stat().st_mode) == 0o600
    png = path.read_bytes()
    assert png.startswith(b'\x89PNG\r\n\x1a\n') and struct.unpack('>II', png[16:24]) == (1280, 800)
    return png


viewer = start('demo', 240)
assert desktop('status', 'demo') == desktop('list') == f'demo running {viewer}'
desktop('start', 'demo', code=2)
assert command('printf', '%s', 'literal $HOME %i') == 'literal $HOME %i'
assert command('xdotool', 'get_desktop') == '0'
command('env', 'XAUTHORITY=/dev/null', 'xdotool', 'get_desktop', code=1)
# An agent in another session gets its own display and pointer.
parallel = start('parallel', 60)
assert parallel != viewer
assert desktop('exec', 'parallel', '--', 'printenv', 'DISPLAY') != command('printenv', 'DISPLAY')
desktop('exec', 'parallel', '--', 'xdotool', 'mousemove', '110', '160')
command('xdotool', 'mousemove', '640', '400')
assert 'X=110' in desktop('exec', 'parallel', '--', 'xdotool', 'getmouselocation', '--shell').splitlines()
assert 'X=640' in command('xdotool', 'getmouselocation', '--shell').splitlines()
assert desktop('stop', 'parallel') == 'parallel stopped'
assert not parallel.parent.exists() and viewer.is_socket()
with socket.socket(socket.AF_UNIX) as client:
    client.settimeout(5)
    client.connect(str(viewer))
    assert client.recv(12, socket.MSG_WAITALL).startswith(b'RFB 003.')

# Match listening IPv4 and IPv6 sockets to the desktop cgroup, including
# loopback and any port outside the usual X11 and VNC ranges.
group = subprocess.check_output(['systemctl', '--user', 'show', '-p', 'ControlGroup', '--value',
                                 'outpost-desktop-demo.service'], text=True,
                                env={'XDG_RUNTIME_DIR': f'/run/user/{os.getuid()}'}).strip()
pids = Path('/sys/fs/cgroup' + group, 'cgroup.procs').read_text().split()
assert group and len(pids) >= 3
sockets = {os.readlink(fd) for pid in pids for fd in Path('/proc', pid, 'fd').iterdir()}
for table in (Path('/proc/net/tcp'), Path('/proc/net/tcp6')):
    if table.exists():
        for row in table.read_text().splitlines()[1:]:
            fields = row.split()
            assert fields[3] != '0A' or f'socket:[{fields[9]}]' not in sockets

landed = threading.Event()


class Page(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_GET(self):
        if self.path == '/redirect':
            self.send_response(302)
            self.send_header('Location', f'http://127.0.0.1:{other.server_port}/')
            self.end_headers()
            return
        if self.path == '/landed':
            landed.set()
        self.send_response(200)
        self.send_header('Content-Type', 'text/html')
        self.end_headers()
        # Only the second page can confirm a completed same-origin navigation.
        if self.path == '/next':
            self.wfile.write(b"""<body style="background:blue"><script>fetch('/landed')</script>""")
        else:
            self.wfile.write(b'<a style="position:fixed;inset:0;background:green" href="/next">Next</a>')


before = picture()
with ThreadingHTTPServer(('127.0.0.1', 0), Page) as server, ThreadingHTTPServer(('127.0.0.1', 0), Page) as other:
    for site in server, other:
        threading.Thread(target=site.serve_forever, daemon=True).start()
    url = f'http://127.0.0.1:{server.server_port}/'
    # A different origin that returns HTTP 200 still cannot become the page.
    rejected = subprocess.run(['./outpost-browser', url + 'redirect'], capture_output=True, text=True, timeout=45)
    assert rejected.returncode == 1 and not rejected.stdout and 'Blocked navigation' in rejected.stderr, rejected
    assert not desktop('browse', 'demo', url + 'redirect', code=2)
    assert desktop('browse', 'demo', url) == 'demo opened'
    for _ in range(10):
        command('xdotool', 'mousemove', '640', '400', 'click', '1')
        if landed.wait(.5):
            break
    assert landed.is_set() and picture() != before
    server.shutdown()
    other.shutdown()
assert desktop('stop', 'demo') == 'demo stopped'
assert not viewer.parent.exists()
assert desktop('status', 'demo', code=3) == 'demo missing'

# A deadline must also close applications that do not use X.
second = start('demo', 3)
assert second != viewer
child = subprocess.Popen([tool, 'exec', 'demo', '--', 'sh', '-c', 'echo ready; exec sleep 60'],
                         stdout=subprocess.PIPE, text=True)
output, _ = child.communicate(timeout=15)
assert output.strip() == 'ready'
for _ in range(60):
    if not desktop('list') and not second.parent.exists():
        break
    time.sleep(.2)
else:
    raise AssertionError('desktop still present after timeout')
PY
