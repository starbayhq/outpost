"""Exercise the embedded script only in disposable Git fixtures."""
import hashlib
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys
import tempfile

here = Path(__file__).resolve().parent
helper = here / 'scripts/outpost-checkpoint'
# In the integration guest the installed helper is in the test account's inbox.
if not helper.exists():
    helper = here / 'outpost-checkpoint'
blank = {'PATH': '/usr/bin:/bin', 'GIT_CONFIG_NOSYSTEM': '1', 'GIT_CONFIG_GLOBAL': '/dev/null',
         'GIT_ALLOW_PROTOCOL': '', 'LC_ALL': 'C'}


def git(*args, data=b'', cwd=None):
    return subprocess.run(['/usr/bin/git', '--no-optional-locks', *args], cwd=cwd or repo, env=blank, input=data,
                          check=True, capture_output=True, timeout=30).stdout


def check(*args, fail=False, cwd=None):
    p = subprocess.run([sys.executable, '-ISB', helper, *args], env=blank | dict(GIT_DIR='/missing',
                       GIT_TRACE=str(tmp / 'trace')), cwd=cwd or repo, capture_output=True, timeout=30)
    assert p.returncode == int(fail) and (not p.stdout if fail else not p.stderr), (p.stdout, p.stderr)
    assert b'private-' not in p.stdout + p.stderr and b'Traceback' not in p.stderr and not (tmp / 'trace').exists()
    return p.stderr if fail else p.stdout


def snapshot():
    return {str(p): (p.lstat().st_mtime_ns, os.readlink(p) if p.is_symlink() else p.read_bytes())
            for p in tmp.glob('source*/**/*') if p.is_symlink() or p.is_file()}


def exercise(fmt):
    git('init', '-q', '--template=', '--object-format=' + fmt)
    (repo / 'readme').write_bytes(b'tracked')
    (repo / 'remove').write_bytes(b'remove')
    (repo / 'deleted').write_text('delete')
    (repo / '.gitignore').write_text('private-ignored\n')
    git('add', '.')
    tree = git('write-tree').strip()
    # Seed an independent, synthetic history without any personal Git configuration.
    who = b'dev <dev@example.com> 1234567890 +0000'
    head = git('hash-object', '-w', '-t', 'commit', '--stdin',
               data=b'tree ' + tree + b'\nauthor ' + who + b'\ncommitter ' + who + b'\n\nfixture\n').strip()
    git('update-ref', 'HEAD', head)
    linked = tmp / 'source linked'
    git('worktree', 'add', '-q', '--detach', str(linked))
    # These operations can have a clean index even when HEAD does not
    # include all the commits at stake. Use the linked worktree's metadata.
    identity = ('-c', 'user.name=dev', '-c', 'user.email=dev@example.com')
    tip = git(*identity, 'commit-tree', tree, '-p', head, '-m', 'second').strip()
    paused = tmp / 'paused.bundle'
    git(*identity, 'merge', '--no-ff', '--no-commit', tip, cwd=linked)
    assert not git('status', '--porcelain', cwd=linked)
    assert b'in progress' in check('save', paused, cwd=linked, fail=True)
    git('merge', '--abort', cwd=linked)
    try:
        git(*identity, 'rebase', '--root', '--exec', 'false', tip, cwd=linked)
    except subprocess.CalledProcessError:
        assert not git('status', '--porcelain', cwd=linked)
        assert b'in progress' in check('save', paused, cwd=linked, fail=True)
        git('rebase', '--abort', cwd=linked)
    else:
        raise AssertionError('rebase did not pause')
    assert not paused.exists()
    git('switch', '-q', '--detach', head, cwd=linked)
    (linked / 'readme').write_bytes(b'index')
    (linked / 'script').write_text('executable')
    (linked / 'script').chmod(0o755)
    (linked / 'remove').unlink()
    git('add', '-A', cwd=linked)
    (linked / 'readme').write_bytes(b'\0worktree')
    (linked / 'deleted').unlink()
    (linked / 'private-ignored').write_text('private-never')
    (linked / 'intent').write_bytes(b'pending')
    git('add', '-N', 'intent', cwd=linked)
    check('save', tmp / 'intent.bundle', cwd=linked, fail=True)
    git('reset', '--', 'intent', cwd=linked)
    (linked / 'intent').unlink()
    (linked / '.gitattributes').write_text('*.txt text eol=lf ident\n*.wtext working-tree-encoding=UTF-16\n')
    git('add', '.gitattributes', cwd=linked)
    exact = {'id.txt': b'$Id: user content $\r\n', 'enc.wtext': 'two\nlines'.encode('utf-16')}
    for name, data in exact.items():
        (linked / name).write_bytes(data)
    (linked / 'private-omitted').write_text('private-never')
    (linked / 'new file').write_text('selected')
    (linked / '-link').symlink_to('readme')
    bundle = tmp / 'work.bundle'
    before = snapshot()
    for bad in ['private-ignored', '../source/readme', 'readme', '.', '*', ':/*', 'missing']:
        check('save', bundle, bad, fail=True, cwd=linked)
        assert not bundle.exists()
    check('save', linked / 'inside', fail=True, cwd=linked)
    status = git('status', '--porcelain', '--untracked-files=all', cwd=linked)
    check('save', repo / '.git/inside', fail=True, cwd=linked)
    report = check('save', bundle, 'new file', '-link', *exact, cwd=linked)
    sha = hashlib.sha256(bundle.read_bytes()).hexdigest()
    assert report == f'SHA256 {sha}\nUntracked files included: 4 omitted: 1\n'.encode(), report
    assert stat.S_IMODE(bundle.stat().st_mode) == 0o600
    check('save', bundle, fail=True, cwd=linked)
    check('restore', bundle, sha, linked, fail=True)
    assert snapshot() == before
    git('update-index', '--split-index', cwd=linked)
    split = snapshot()
    check('save', tmp / 'split.bundle', fail=True, cwd=linked)
    assert split == snapshot()
    # Remove access to the entire origin, including its linked worktree metadata.
    shutil.rmtree(repo)
    shutil.rmtree(linked)
    dest = tmp / 'new'
    check('restore', bundle, '0' * 64, dest, cwd=tmp, fail=True)
    assert not dest.exists()
    assert head in check('restore', bundle, sha, dest, cwd=tmp)
    assert stat.S_IMODE(dest.stat().st_mode) == 0o700
    assert git('rev-parse', 'HEAD', cwd=dest).strip() == head
    assert git('remote', cwd=dest) == b''
    assert git('show', ':readme', cwd=dest) == b'index'
    assert (dest / 'readme').read_bytes() == b'\0worktree'
    assert (dest / 'script').stat().st_mode & 0o100
    assert (dest / 'new file').read_text() == 'selected' and os.readlink(dest / '-link') == 'readme'
    assert not list(dest.glob('private-*'))
    assert not (dest / '.git/info/attributes').exists()
    for name, data in exact.items():
        assert (dest / name).read_bytes() == data
    assert git('status', '--porcelain', '--untracked-files=all', cwd=dest) == status.replace(b'?? private-omitted\n', b'')
    git('fsck', '--no-progress', cwd=dest)
    bundle.write_bytes(bundle.read_bytes()[:-1])
    check('restore', bundle, sha, tmp / 'bad', cwd=tmp, fail=True)
    assert not (tmp / 'bad').exists()


for kind in ('sha1', 'sha256'):
    with tempfile.TemporaryDirectory() as folder:
        tmp = Path(folder)
        repo = tmp / 'source'
        repo.mkdir()
        exercise(kind)
