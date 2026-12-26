#!/usr/bin/env bash
# Run after scenario 11 has staged the developer helpers and installed Git.
set -euo pipefail
# shellcheck source=tests/integration/guest/guard.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/guard.sh"

runuser -u ituser -- /usr/bin/python3 -ISB - <<'PY'
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import time

inbox = Path.home() / 'inbox'
helper = inbox / 'outpost-workspace'
helper.chmod(0o755)
with tempfile.TemporaryDirectory(dir=inbox) as project:
    root = Path(project)
    main, preview, gone = root / 'main', root / 'preview', root / 'gone'
    main.mkdir()

    def git(*args):
        subprocess.run(['/usr/bin/git', *args], cwd=main, check=True, timeout=10,
                       env={'PATH': '/usr/bin:/bin', 'GIT_CONFIG_NOSYSTEM': '1', 'GIT_CONFIG_GLOBAL': '/dev/null'})

    git('init', '-q', '--template=', '-b', 'main')
    git('worktree', 'add', '-q', '--orphan', '--lock', '--reason', 'private-note', str(preview))
    git('worktree', 'add', '-q', '--orphan', str(gone))
    (gone / '.git').unlink()
    gone.rmdir()
    (main / 'tracked').write_text('first')
    git('add', 'tracked')
    (main / 'tracked').write_text('changed')
    hook = root / 'monitor'
    hook.write_text('#!/bin/sh\ntouch ../ran-hook\n')
    hook.chmod(0o755)
    git('config', 'core.fsmonitor', str(hook))
    work = preview / 'build'
    work.mkdir()

    def snapshot():
        return {path: (path.stat().st_mtime_ns, path.read_bytes()) for path in root.rglob('*') if path.is_file()}

    server = """
import socket, sys
s = socket.socket()
s.bind(('127.0.0.1', 0))
s.listen()
print(s.getsockname()[1], flush=True)
sys.stdin.read()
"""
    with subprocess.Popen(['/usr/bin/python3', '-ISB', '-c', server, 'private-argument'], cwd=work,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE) as child:
        port = int(child.stdout.readline())
        os.chdir(main)
        alternate = socket.socket()
        alternate.bind(('127.0.0.2', port))
        alternate.listen()

        def check(*ignored):
            before = snapshot()
            result = subprocess.run([helper, '--json', '--port', str(port)], cwd=main, check=True, timeout=15,
                                    env=dict(os.environ, GIT_TRACE=str(root / 'trace'), GIT_DIR='invalid'),
                                    capture_output=True)
            assert snapshot() == before and not result.stderr
            assert all(s not in result.stdout for s in (b'private-', b'127.0.0.', bytes(root)))
            data = json.loads(result.stdout)
            primary, missing, busy = data['worktrees']
            assert primary['selected'] and primary['main']
            assert missing['prunable'] and missing['review'] == (not data['partial'])
            assert busy['locked'] and child.pid in busy['busy_pids'] and not busy['review']
            # The systemd user manager and its PAM helper can be unreadable in a developer session.
            unavailable = data['unavailable_pids']
            assert ('process details' in data['partial']) == bool(unavailable)
            assert not set(unavailable).intersection((child.pid, os.getpid(), *ignored)), unavailable
            assert data['listeners'] == [
                dict(port=port, family='tcp', bind='loopback-other', pid=os.getpid(), tool='python', worktree=primary['id']),
                dict(port=port, family='tcp', bind='loopback-v4', pid=child.pid, tool='python', worktree=busy['id'])]
            return [row for row in data['workers'] if row['pid'] == child.pid]

        # Leave one child unreaped while taking a snapshot.
        with subprocess.Popen(['/usr/bin/true']) as ended:
            os.waitid(os.P_PID, ended.pid, os.WEXITED | os.WNOWAIT)
            assert not check(ended.pid)
        work.rmdir()
        assert check()[0]['reason'] == 'working directory removed'
        view = json.loads(subprocess.check_output([helper, '--handoff', '--json', '--port', str(port)], timeout=15))
        assert 'listener directory' in view['partial'] and child.pid in view['worktrees'][-1]['busy_pids']
        assert next(row for row in view['listeners'] if row['pid'] == child.pid)['worktree'] is None
        alternate.close()
        os.chdir(inbox)
        child.stdin.close()
        assert child.wait(timeout=5) == 0

    # A fresh session must distinguish the launch checkout from the directory
    # served by a child. The sibling build checks headroom in their shared slice.
    job = inbox / 'outpost-job'
    os.environ['XDG_RUNTIME_DIR'] = f'/run/user/{os.getuid()}'
    scope = ['systemd-run', '--user', '--quiet', '--scope', '--slice=app-handoff.slice']
    subprocess.run(['systemctl', '--user', 'set-property', '--runtime', 'app-handoff.slice',
                    'MemoryHigh=256M', 'MemoryMax=384M', 'CPUQuota=50%', 'TasksMax=128'],
                   check=True, timeout=10)

    def read(*args, cwd=main, code=0):
        p = subprocess.run(args, cwd=cwd, capture_output=True, timeout=15)
        assert p.returncode == code and not p.stderr, (p.returncode, p.stderr)
        assert all(s not in p.stdout for s in (b'private-', b'127.0.0.', bytes(root)))
        return json.loads(p.stdout)

    def budget(code=0):
        data = read(*scope, job, 'check', '--memory-mib', '128', '--json', code=code)
        assert data['complete'] and data['exit_code'] == code and data['cpu_quota_cores'] == .5
        assert data['result'] == ('wait' if code else 'fits'), data
        assert data['reasons'] == (['memory-high'] if code else []), data

    before = snapshot()
    budget()
    serving = """
import os, socket, sys, time
os.chdir(sys.argv[1])
allocation = bytearray(150 << 20)
s = socket.socket()
s.bind(('127.0.0.1', 0))
s.listen()
time.sleep(55)
"""
    web = read(*scope, job, 'start', 'preview', '--memory-mib', '244', '--timeout', '60',
               '--json', '--', 'python3', '-ISB', '-c', serving, main, 'private-note', cwd=preview)
    other = read(job, 'start', 'build', '--json', '--', 'sleep', '50')
    read(job, 'start', 'completed', '--json', '--', 'true')
    assert read(job, 'wait', 'completed', '--json')['state'] == 'succeeded'
    for _ in range(25):
        data = read(helper, '--handoff', '--json')
        matches = [row for row in data['listeners'] if row['job_id'] == web['job_id']]
        if matches:
            break
        time.sleep(.1)
    assert data['jobs_status'] == 'available' and data['exit_code'] == 0
    build, active = data['jobs']
    primary, missing, linked = data['worktrees']
    assert active['job_id'] == web['job_id'] and active['worktree'] == linked['id']
    assert Path(active['cwd']).resolve(strict=True) == preview
    assert linked['checkout'] == 'unborn' and linked['locked'] and primary['selected']
    assert build['job_id'] == other['job_id'] and build['worktree'] == primary['id']
    assert len(matches) == 1 and matches[0]['worktree'] == primary['id'] and matches[0]['bind'] == 'loopback-v4'
    assert read(job, 'status', 'preview', '--expect-id', active['job_id'], '--json')['state'] == 'running'
    budget(10)
    stale = subprocess.run([job, 'stop', 'preview', '--expect-id', other['job_id'], '--json'],
                           capture_output=True, timeout=10)
    assert stale.returncode == 2 and json.loads(stale.stdout)['failure'] == {'reason': 'id-mismatch'}
    assert read(helper, '--handoff', '--json')['jobs'] == [build, active]
    released = read(job, 'stop', 'preview', '--expect-id', active['job_id'], '--json')
    assert released['job_id'] == web['job_id'] and released['state'] == 'stopped' and released['previous_state'] == 'running'
    budget()
    assert read(helper, '--handoff', '--json')['jobs'] == [build]
    for name in ('build', 'completed'):
        subprocess.run([job, 'stop', name], check=True, timeout=10)
    assert not read(job, 'list', '--json')['jobs'] and snapshot() == before

    # The check itself uses one slot. Launch needs three more for systemd-run,
    # the supervisor and the foreground command until the supervisor is ready.
    for slots in (2, 3):
        subprocess.run(['systemctl', '--user', 'set-property', '--runtime', 'app-handoff.slice',
                        f'TasksMax={slots + 1}'], check=True, timeout=10)
        data = read(*scope, job, 'check', '--memory-mib', '32', '--json', code=10 if slots == 2 else 0)
        assert data['tasks_margin'] == slots and data['reasons'] == (['tasks'] if slots == 2 else [])
    run = read(*scope, job, 'start', 'fits', '--json', '--', 'true')
    assert read(job, 'wait', 'fits', '--expect-id', run['job_id'], '--json')['state'] == 'succeeded'
    assert read(job, 'stop', 'fits', '--expect-id', run['job_id'], '--json')['previous_state'] == 'succeeded'
PY
