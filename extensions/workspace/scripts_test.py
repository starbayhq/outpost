"""Real Git metadata and a deterministic process snapshot, with no network or services."""
import contextlib
import io
import json
import os
from pathlib import Path
import runpy
import subprocess
import tempfile
import time
from unittest.mock import patch

helper = Path(__file__).with_name('scripts') / 'outpost-workspace'
api = runpy.run_path(helper)
main = api['main']
report = api['report']


def rejected(*args, uid=1000, euid=1000):
    with patch.object(os, 'getuid', return_value=uid), patch.object(os, 'geteuid', return_value=euid):
        try:
            main(list(args))
        except SystemExit as failure:
            assert failure.code and 'private' not in str(failure)
        else:
            raise AssertionError(args)


rejected(uid=0, euid=0)
rejected(euid=0)
for args in (['--private'], ['--port'], ['--port', '0'], ['--port', '65536'], ['--port', 'private'],
             ['--json', '--json'], ['.', '.'], ['/no-such-private-directory']):
    rejected(*args)


def render(data):
    output = io.StringIO()
    with contextlib.redirect_stdout(output):
        api['display'](data)
    return output.getvalue()


with tempfile.TemporaryDirectory() as temp:
    base = Path(temp).resolve()
    repo = base / 'private-project'
    repo.mkdir()
    proc = base / 'proc'
    net = proc / 'net'
    net.mkdir(parents=True)

    def git(*args):
        subprocess.run(['/usr/bin/git', *args], env=api['git_env'], cwd=repo, check=True, timeout=5)

    git('init', '-q', '-b', 'main', '--template=')
    (repo / 'file').write_text('first')
    git('add', 'file')
    (repo / 'file').write_text('dirty')
    (repo / '.gitattributes').write_text('file filter=fixture\n')
    hook = base / 'git'
    hook.write_text('#!/bin/sh\n: > "$0-ran"\n')
    hook.chmod(0o755)
    git('config', 'core.fsmonitor', str(hook))
    git('config', 'filter.fixture.clean', str(hook))

    # Construct registrations directly. No commits or particular worktree-add version required.
    def register(name, path, *, present=False, locked=False):
        admin = repo / '.git/worktrees' / name
        admin.mkdir(parents=True)
        (admin / 'commondir').write_text('../..\n')
        (admin / 'HEAD').write_text('ref: refs/heads/private-' + name + '\n')
        (admin / 'gitdir').write_text(str(path / '.git') + '\n')
        if present:
            path.mkdir()
            (path / '.git').write_text('gitdir: ' + str(admin) + '\n')
        if locked:
            (admin / 'locked').write_text('private note\nprunable trick')
        return path

    gone = register('gone', base / 'a-gone')
    locked = register('locked', base / 'b-locked', locked=True)
    opened = register('opened', base / 'c-opened')
    nested = register('nested', repo / 'nested\nprivate tree', present=True)
    selected = nested / 'sub'
    selected.mkdir()
    literal = nested / 'build (deleted)'
    literal.mkdir()

    def socket(port, inode, state='0A', uid=os.getuid(), addr='0100007F'):
        return f' 1: {addr}:{port:04X} 00000000:0000 {state} 0:0 00:0 0 {uid} 0 {inode}\n'

    (net / 'tcp').write_text('header\n' + socket(5173, 11) + socket(8080, 12, '01') +
                             socket(3000, 13, uid=os.getuid() + 1))
    (net / 'tcp6').write_text('header\n' + socket(3773, 14, addr='00000000000000000000000001000000'))

    def process(pid, cwd=selected, *links, tool='node', parent=1, group=650, session=651, tty=0,
                age=3700, cgroup='session.scope'):
        p = proc / str(pid)
        (p / 'fd').mkdir(parents=True)
        (p / 'cwd').symlink_to(cwd)
        (p / 'exe').symlink_to('/usr/bin/' + tool)
        (p / 'cgroup').write_text('0::/user@1000.service/app.slice/' + cgroup + '\n')
        start = int((10000 - age) * os.sysconf('SC_CLK_TCK'))
        fields = [parent, group, session, tty] + [0] * 14 + [start]
        (p / 'stat').write_text(f'{pid} (private ) name) S ' + ' '.join(map(str, fields)) + '\n')
        for n, link in enumerate(links):
            (p / 'fd' / str(n)).symlink_to(link)

    process(101, selected, 'socket:[11]', 'socket:[11]', 'socket:[12]')
    process(102, repo, 'socket:[11]', parent=101)
    process(103, base / 'private-project-other', 'socket:[14]', opened / 'file', tool='private-tool')
    process(104, group=104, session=104)
    process(105, age=3599)
    process(106, tty=23)
    process(107, group=104)
    process(108, cgroup='editor.service/child')
    process(109, tool='private-tool')
    process(110, literal, parent=101, tool='python3.14')
    process(999, repo, 'socket:[14]', gone / 'self')

    def snapshot():
        return {p: (p.stat().st_mtime_ns, p.read_bytes()) for p in base.rglob('*')
                if not p.is_symlink() and p.is_file()}

    before = snapshot()
    with patch.object(os, 'getpid', return_value=999), patch.object(time, 'clock_gettime', return_value=10000), \
            patch.dict(os.environ, {'PATH': str(base), 'GIT_DIR': 'private', 'GIT_TRACE': str(base / 'trace')}):
        data = report(selected, proc=proc)
        assert not data['partial'] and not data['unavailable_pids'], data
        primary, missing, protected, held, inner = data['worktrees']
        assert primary['main'] and inner['selected'] and not primary['selected']
        assert missing['prunable'] and missing['review'] and not missing['busy_pids']
        assert protected['locked'] and not protected['prunable'] and not protected['review']
        assert held['busy_pids'] == [103] and held['prunable'] and not held['review']
        assert 101 in primary['busy_pids'] and 101 in inner['busy_pids'] and 103 not in primary['busy_pids']
        assert all(999 not in tree['busy_pids'] for tree in data['worktrees'])
        assert data['listeners'] == [
            dict(port=3773, family='tcp6', bind='loopback-v6', pid=103, tool='other', worktree=None),
            dict(port=5173, family='tcp', bind='loopback-v4', pid=101, tool='node', worktree=inner['id']),
            dict(port=5173, family='tcp', bind='loopback-v4', pid=102, tool='node', worktree=primary['id'])]
        assert [w['pid'] for w in data['workers']] == [101] and 'leaders gone' in data['workers'][0]['reason']
        text = render(data)
        assert 'review metadata' in text and 'PID 101 node' in text and 'locked' in text
        for sensitive in ('private', '0100007F', str(base), 'socket:['):
            assert sensitive not in text + json.dumps(data)
        foreign = report(repo, 3000, proc)
        assert foreign['partial'] == ['listener owner'] and foreign['listeners'] == [
            dict(port=3000, family='tcp', bind='loopback-v4', pid=None, tool=None, worktree=None)]
        assert not report(repo, 8080, proc)['listeners']
        assert report(base, proc=proc)['partial'] == ['Git worktrees']
        assert snapshot() == before

        # Simulate the kernel's unlinked directory indication for the same suffix as a real name.
        real_stat = Path.stat
        def removed(path, *args, **kwargs):
            if path == proc / '110/cwd':
                return os.stat_result((0,) * 10)
            return real_stat(path, *args, **kwargs)

        with patch.object(Path, 'stat', removed):
            workers = report(selected, proc=proc)['workers']
            assert workers[-1] == dict(pid=110, tool='python', worktree=inner['id'], reason='working directory removed')

        # Check CLI formatting and explicit directory without reading the real process table.
        with patch.dict(main.__globals__, report=lambda path, port: report(path, port, proc)), \
                patch.object(os, 'getuid', return_value=os.getuid() or 1000), \
                patch.object(os, 'geteuid', return_value=os.getuid()):
            output = io.StringIO()
            with contextlib.redirect_stdout(output):
                main(['--json', '--port', '5173', str(selected)])
            assert json.loads(output.getvalue())['worktrees'][-1]['selected']

        # An unreaped process has no cwd or descriptors. A dead leader can still have live threads.
        process(111)
        (proc / '111/cwd').unlink()
        stat = proc / '111/stat'
        living = stat.read_text()
        assert 'process details' in report(selected, proc=proc)['partial']
        for threads in (1, 2):
            prefix, fields = living.rsplit(') ', 1)
            parts = fields.split()
            parts[0], parts[17] = 'Z', str(threads)
            stat.write_text(prefix + ') ' + ' '.join(parts))
            result = report(selected, proc=proc)
            assert result['partial'] == ([] if threads == 1 else ['process details'])
            assert result['worktrees'][1]['review'] == (threads == 1)
            assert result['unavailable_pids'] == ([] if threads == 1 else [111])
            assert ('Unavailable process details for PIDs 111' in render(result)) == (threads != 1)
        stat.write_text('unreadable')
        assert 'process details' in report(selected, proc=proc)['partial']
        (proc / '111/cwd').symlink_to(selected)
        stat.write_text(living)

        # Two previews can use the same port on different addresses. Keep raw addresses private.
        (net / 'tcp').write_text('header\n' + socket(5173, 11) + socket(5173, 12, addr='0200007F') +
                                 socket(5173, 15, addr='00000000') + socket(5173, 16, addr='027100CB'))
        (net / 'tcp6').write_text('header\n' + socket(5173, 17, addr='0' * 32) +
                                  socket(5173, 18, addr='0000000000000000FFFF00000100007F'))
        evidence = report(repo, 5173, proc)
        assert [(row['family'], row['bind'], row['pid']) for row in evidence['listeners']] == [
            ('tcp', 'loopback-other', 101), ('tcp', 'loopback-v4', 101), ('tcp', 'loopback-v4', 102),
            ('tcp', 'other', None), ('tcp', 'wildcard', None),
            ('tcp6', 'loopback-v4', None), ('tcp6', 'wildcard', None)]
        assert 'tcp 5173 loopback-other' in render(evidence)
        for sensitive in ('027100CB', '203.0.113.2', '127.0.0.2'):
            assert sensitive not in json.dumps(evidence) + render(evidence)
        (net / 'tcp6').write_text('header\n' + socket(5173, 19))
        assert 'tcp6' in report(repo, proc=proc)['partial']

        (net / 'tcp6').unlink()
        (net / 'tcp').write_text('header\n' + socket(5173, 9999))
        incomplete = report(selected, proc=proc)
        assert incomplete['partial'] == ['listener owner', 'tcp6']
        assert incomplete['listeners'][0]['pid'] is None and 'owner unavailable' in render(incomplete)
        assert not any(tree['review'] for tree in incomplete['worktrees'])
        with patch.object(os, 'scandir', side_effect=PermissionError('private')):
            assert 'process list' in report(repo, proc=proc)['partial']
        with patch.object(subprocess, 'Popen') as popen:
            git_process = popen.return_value.__enter__.return_value
            git_process.stdout = io.BytesIO(b'x' * 1048577)
            git_process.poll.return_value = None
            assert 'Git worktrees' in report(repo, proc=proc)['partial']
            git_process.kill.assert_called_once()
