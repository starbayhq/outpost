"""Exercise both memory scripts without touching a live cgroup or system manager."""
from pathlib import Path
import os
import subprocess
import sys
from tempfile import TemporaryDirectory

source = (Path(__file__).parent / 'scripts/memory.py').read_text()
unit = 'user-1234.slice'
account = 'dev:x:1234:1234::/home/dev:/bin/bash\n'
high = 512 << 20
maximum = 768 << 20

with TemporaryDirectory() as tmp:
    home = Path(tmp)
    group = home / 'cgroup' / unit
    saved = home / 'system.control' / (unit + '.d')
    group.mkdir(parents=True)
    saved.mkdir(parents=True)
    passwd = home / 'passwd'
    passwd.write_text(account)
    fake = home / 'systemctl'
    fake.write_text('#!/bin/sh\nprintf "%s\\n" "$@" > calls\n')
    fake.chmod(0o700)
    calls = home / 'calls'
    script = (source.replace('/etc/passwd', str(passwd))
              .replace('/etc/systemd/system.control', str(saved.parent))
              .replace('/sys/fs/cgroup/user.slice', str(group.parent))
              .replace('/usr/bin/systemctl', str(fake))
              .replace('info.st_uid', f'info.st_uid != {os.getuid()}')
              .replace('info.st_gid', f'info.st_gid != {os.getgid()}'))

    def run(call, code=0, args=None):
        calls.unlink(missing_ok=True)
        r = subprocess.run([sys.executable, '-ISB', '-c', script + call], cwd=home, capture_output=True,
                           env={'OUTPOST_DEVELOPER': 'dev'}, timeout=5)
        assert r.returncode == code, (call, r.returncode, r.stderr)
        if call.startswith('check'):
            assert not r.stdout + r.stderr
        if args:
            assert calls.read_text().splitlines() == ['--no-ask-password', 'set-property', unit, *args]
        else:
            assert not calls.exists()

    throttle = saved / '50-MemoryHigh.conf'
    hard = saved / '50-MemoryMax.conf'
    for key in ('high', 'max'):
        (group / ('memory.' + key)).write_text('max\n')
    current = group / 'memory.current'
    current.write_text('1024')
    run('check(512, 768)', 1)
    run('apply(512, 768)', args=[f'MemoryHigh={high}', f'MemoryMax={maximum}'])
    run('apply(512, 0)', args=[f'MemoryHigh={high}'])
    (group / 'memory.high').write_text(str(high))
    run('check(512, 0)', 1)
    throttle.write_text(f'# generated\n[Slice]\nMemoryHigh={high}\n')
    run('check(512, 0)')
    run('check(512, 768)', 1)
    run('apply(512, 768)', args=[f'MemoryMax={maximum}'])
    current.write_text(str(maximum))
    run('apply(512, 768)', 1)
    hard.write_text(f'[Slice]\nMemoryMax={maximum}\n')
    run('check(512, 768)', 1)
    (group / 'memory.max').write_text(str(maximum))
    run('check(512, 768)')
    run('apply(512, 768)')
    (group / 'memory.max').write_text('1024')
    run('check(512, 768)', 2)
    run('apply(512, 768)', 1)
    run('check(512, 0)')
    throttle.unlink()
    run('apply(512, 0)', args=[f'MemoryHigh={high}'])
    throttle.write_text('[Slice]\nMemoryHigh=1234\n')
    run('check(512, 0)', 2)
    throttle.unlink()
    throttle.symlink_to(hard)
    run('check(512, 0)', 2)
    passwd.write_text('')
    run('check(512, 0)', 1)
    run('apply(512, 0)', 1)
    for bad in (account * 2, account.replace('1234', '0'), account.replace('1234', '65535')):
        passwd.write_text(bad)
        run('check(512, 0)', 2)
        run('apply(512, 0)', 1)
