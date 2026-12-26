"""Validate the developer-facing launcher without starting X or a browser."""
import contextlib
import io
import os
from pathlib import Path
import runpy
import subprocess
import sys
from unittest.mock import patch

helper = Path(__file__).with_name('scripts') / 'outpost-browser'
common = runpy.run_path(str(helper.with_name('webkit.py')))
main = runpy.run_path(str(helper), init_globals=common)['main']
url = 'http://127.0.0.1:3000/'
selector = 'button[name="save"]'


def invoke(*args, uid=1000, euid=1000, rc=0, env=None):
    def display(argv, *, cwd, env, **streams):
        assert argv[:3] == ['/usr/bin/xvfb-run', '-a', '-s']
        assert argv[3] == '-screen 0 390x844x24'
        assert argv[4:8] == ['/usr/bin/timeout', '-k', '3', '30']
        assert argv[8:] == [sys.executable, '-IB', str(helper), *args]
        assert env['XDG_RUNTIME_DIR'] == env['HOME'] == env['OUTPOST_BROWSER_CHILD'] == cwd and env['PATH'] == '/usr/bin:/bin'
        assert not {'SECRET', 'DISPLAY', 'DBUS_SESSION_BUS_ADDRESS', 'XAUTHORITY'}.intersection(env)
        assert set(streams.values()) == {subprocess.DEVNULL}
        Path(cwd, 'page.png').write_bytes(b'fixture')
        return subprocess.CompletedProcess(argv, rc)

    output = io.StringIO()
    with patch.dict(os.environ, env or {'SECRET': 'private', 'DISPLAY': ':42'}, clear=True), \
            patch.object(sys, 'argv', [str(helper), *args]), patch.object(os, 'getuid', return_value=uid), \
            patch.object(os, 'geteuid', return_value=euid), patch.object(subprocess, 'run', side_effect=display) as run, \
            contextlib.redirect_stdout(output), contextlib.redirect_stderr(io.StringIO()):
        try:
            main()
        except SystemExit as error:
            assert error.code and not output.getvalue()
            if rc == 124:
                assert '30 seconds' in error.code
        else:
            return Path(output.getvalue().strip())
        assert run.call_count == int(bool(rc))


for bad in ('https://example.com/', 'file:///tmp/page', 'http://127.0.0.1', 'http://127.0.0.1:3000@example.com/',
            'http://127.0.0.1:0', 'http://127.0.0.1:65536/', 'http://127.0.0.1:3000/\n'):
    invoke(bad)
for size in ('x', '240x159', '2561x2048', '390x844 -listen tcp'):
    invoke(url, '--size', size)
invoke(url, uid=0, euid=0)
invoke(url, euid=1001)
invoke(url, env={'WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS': '1'})
args = (url, '--size', '390x844', '--click', selector, '--wait-for', '.saved')
invoke(*args, rc=124)
image = invoke(*args, env={'SECRET': 'private', 'DISPLAY': ':42', 'OUTPOST_BROWSER_CHILD': '1'})
try:
    assert image.read_bytes() == b'fixture' and image.stat().st_mode & 0o777 == 0o600
finally:
    image.unlink()
