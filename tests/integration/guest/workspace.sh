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
        alternate.close()
        os.chdir(inbox)
        child.stdin.close()
        assert child.wait(timeout=5) == 0
PY
