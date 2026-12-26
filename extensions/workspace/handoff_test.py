"""Check Git handoff evidence in disposable repositories without inspecting live processes."""
import os
from pathlib import Path
import runpy
import subprocess
import tempfile
from unittest.mock import patch

api = runpy.run_path(Path(__file__).with_name('scripts') / 'outpost-workspace')
worktrees = api['worktrees']


def exercise(base, fmt):
    repo = base / 'private-project'
    repo.mkdir()
    linked = base / 'private-linked\ncheckout'
    bare = base / 'private-bare'

    def git(*args, data=b'', cwd=repo):
        return subprocess.run(['/usr/bin/git', *args], env=api['git_env'], cwd=cwd,
                              input=data, capture_output=True, check=True, timeout=5).stdout.strip()

    def snapshot():
        return {p: (p.stat().st_mtime_ns, p.read_bytes()) for p in base.rglob('*') if p.is_file()}

    init = ('init', '-q', '--template=', '-b', 'private-branch', '--object-format=' + fmt)
    git(*init, '--bare', bare)
    git(*init)
    for path, state in [(bare, 'bare'), (repo, 'unborn')]:
        tree = worktrees(path, handoff=True)[str(path)]
        assert tree['selected'] and tree['head'] is None and tree['checkout'] == state

    # Give both worktrees a synthetic tip without using the developer's Git identity.
    (repo / 'file').write_text('original')
    git('add', 'file')
    tree = git('write-tree')
    who = b'dev <dev@example.com> 1234567890 +0000'
    head = git('hash-object', '-w', '-t', 'commit', '--stdin',
               data=b'tree ' + tree + b'\nauthor ' + who + b'\ncommitter ' + who + b'\n\nfixture\n')
    git('update-ref', 'HEAD', head)
    git('worktree', 'add', '-q', '--detach', linked)
    git('worktree', 'lock', '--reason', 'private note\nHEAD invalid', linked)

    (linked / 'file').write_text('staged')
    git('add', 'file', cwd=linked)
    (linked / 'file').write_text('changed again')
    (linked / '.gitattributes').write_text('file filter=fixture\n')
    driver = linked / 'private-driver'
    driver.write_text('#!/bin/sh\n: > "$0-ran"\n')
    driver.chmod(0o755)
    git('config', 'filter.fixture.clean', './private-driver')
    git('config', 'core.fsmonitor', str(driver))
    subdir = linked / 'private-subdir'
    subdir.mkdir()
    before = snapshot()
    legacy = worktrees(subdir)
    with patch.dict(os.environ, GIT_DIR='/missing', GIT_TRACE=str(base / 'trace')), \
            patch.object(subprocess, 'Popen', wraps=subprocess.Popen) as start:
        roots = worktrees(subdir, handoff=True)
        start.assert_called_once()
        assert start.call_args.args[0][-4:] == ['worktree', 'list', '--porcelain', '-z']
    assert snapshot() == before
    assert 'private' not in repr(list(roots.values()))
    for index, (path, state) in enumerate([(repo, 'branch'), (linked, 'detached')], 1):
        row = legacy[str(path)]
        assert 'head' not in row and 'checkout' not in row
        assert row['id'] == index and row['selected'] == (path == linked)
        assert roots[str(path)] == dict(row, head=head.decode('ascii'), checkout=state)


for kind in ('sha1', 'sha256'):
    with tempfile.TemporaryDirectory() as tmp:
        exercise(Path(tmp).resolve(), kind)

for fields in ([b'HEAD private', b'branch refs/heads/private'], [b'HEAD ' + b'0' * 40, b'detached'],
               [b'HEAD ' + b'a' * 40] * 2, [b'branch refs/heads/private'], [b'HEAD ' + b'a' * 41]):
    assert api['git_evidence'](fields) == dict(head=None, checkout='unknown')
