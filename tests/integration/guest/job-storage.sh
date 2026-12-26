#!/usr/bin/env bash
# Run after 11-agents has started the user manager and prepared the helper.
set -euo pipefail
# shellcheck source=tests/integration/guest/guard.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/guard.sh"
[[ $(id -u) == 0 ]]

for resource in space inodes; do (
    scratch=$(mktemp -d /var/tmp/outpost-job.XXXXXXXX)
    mount -t tmpfs -o "size=16M,nr_inodes=128,mode=0700,uid=$(id -u ituser),nosuid,nodev,noexec" tmpfs "$scratch"
    trap 'umount -- "$scratch" && rmdir -- "$scratch"' EXIT
    runuser -u ituser -- python3 -ISB - "$scratch" "$resource" <<'PY'
from pathlib import Path
import json, os, subprocess, sys, time

mount, resource = sys.argv[1:]
directory = Path(mount) / 'private $HOME %i'
directory.mkdir()
stats = os.statvfs(directory)
assert stats.f_blocks * stats.f_frsize == 16 << 20 and stats.f_files == 128
inbox = Path.home() / 'inbox'
helper = inbox / 'outpost-job'

def job(*args, guarded=False):
    env, cwd = os.environ.copy(), inbox
    if guarded:
        if resource == 'space':
            env['TMPDIR'] = str(directory)
        else:
            cwd = directory
    p = subprocess.run([helper, *args], env=env, cwd=cwd, capture_output=True, text=True, timeout=15)
    assert 'private' not in p.stdout + p.stderr and 'Traceback' not in p.stderr
    return p.returncode, p.stdout.strip(), p.stderr.strip()

def failure(name):
    for _ in range(80):
        rc, status, detail = job('status', name)
        if rc:
            assert (rc, status) == (1, name + ' failed'), (rc, status, detail)
            return detail
        time.sleep(.1)
    raise AssertionError('job still running')

# Exercise a foreground writer and a second writer orphaned by a clean
# exit. Both ignore TERM. The guard must still stop them and retain failure.
writer = '''
from pathlib import Path
import os, signal, sys, time
space = sys.argv[1] == 'space'
if not space:
    if os.fork():
        os._exit(0)
    os.setsid()
signal.signal(signal.SIGTERM, signal.SIG_IGN)
base = Path(os.environ['TMPDIR']) if space else Path.cwd()
s = os.statvfs(base)
assert s.f_blocks * s.f_frsize == 16 << 20 and s.f_files == 128
(base / 'writer').write_text(str(os.getpid()))
if space:
    with (base / 'build').open('wb') as output:
        os.posix_fallocate(output.fileno(), 0, 15 << 20)
else:
    for n in range(116):
        (base / str(n)).touch()
time.sleep(30)
'''
assert job('start', 'other', '--timeout', '45', '--', 'sleep', '40') == (0, 'other started', '')
assert job('start', 'fill', '--timeout', '25', '--', 'python3', '-ISB', '-c', writer, resource,
           guarded=True) == (0, 'fill started', '')
detail = failure('fill')
assert detail.startswith('Low free ' + resource), detail
rc, record, error = job('status', 'fill', '--json')
assert rc == 1 and not error and json.loads(record)['failure'] == {'reason': resource}
assert not Path('/proc', (directory / 'writer').read_text()).exists()
assert (directory / ('build' if resource == 'space' else '0')).is_file()
rc, limits, error = job('limits', guarded=True)
assert rc == 0 and not error
expected = dict.fromkeys(('root', 'work', 'home', 'runtime', 'temporary'), 'ok')
expected['temporary' if resource == 'space' else 'work'] = resource
assert json.loads(limits)['storage'] == expected
rc, budget, error = job('check', '--memory-mib', '1', '--json', guarded=True)
reading = json.loads(budget)
assert rc == reading['exit_code'] == 10 and not error and reading['result'] == 'wait', reading
assert reading['storage'] == expected and reading['reasons'] == [resource]
assert job('start', 'refuse', '--', 'true', guarded=True) == (2, '', detail)
rc, record, error = job('start', 'refuse', '--json', '--', 'true', guarded=True)
assert rc == 2 and error == detail and json.loads(record)['failure'] == {'reason': resource}
assert job('status', 'refuse') == (3, 'refuse missing', '')
if resource == 'space':
    # Stall only this test job's monitor. Its writer must not run unguarded
    # through the 25-second job deadline.
    assert job('start', 'done', '--', 'true') == (0, 'done started', '')
    assert job('start', 'stall', '--timeout', '25', '--', 'sleep', '30') == (0, 'stall started', '')
    subprocess.run(['systemctl', '--user', 'kill', '--kill-whom=main', '--signal=SIGSTOP', 'outpost-job-stall.service'],
                   env=dict(os.environ, XDG_RUNTIME_DIR=f'/run/user/{os.getuid()}'), check=True, timeout=10)
    assert 'stopped responding' in failure('stall')
    assert job('stop', 'stall') == (0, 'stall stopped', '')
    # The 5-second watchdog must disarm for a successful job kept for inspection.
    assert job('status', 'done') == (0, 'done succeeded', '')
    assert job('stop', 'done') == (0, 'done stopped', '')
assert job('status', 'other') == (0, 'other running', '')
for name in ('fill', 'other'):
    assert job('stop', name) == (0, name + ' stopped', '')
PY
); done
