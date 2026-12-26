"""Exercise memory and jobs without touching a live cgroup, manager or journal."""
import json
from pathlib import Path
import os
import re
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


with TemporaryDirectory() as tmp:
    work = Path(tmp) / 'work tree $HOME'
    work.mkdir()
    source = (Path(__file__).parent / 'scripts/outpost-job').read_text()
    script = source.replace('/usr/bin/', tmp + '/').replace('/proc/self/cgroup', 'cgroup')
    calls = work / 'calls'
    fake = Path(tmp) / 'tool'
    fake.write_text(r'''#!/usr/bin/python3 -ISB
import json, os, sys
from pathlib import Path
tool = Path(sys.argv[0]).name
assert os.environ['XDG_RUNTIME_DIR'] == '/run/user/1234'
assert os.environ['PATH'] == '/dev/null:~/test path'
assert 'SECRET' not in os.environ and 'DBUS_SESSION_BUS_ADDRESS' not in os.environ
with open('calls', 'a') as log:
    print(json.dumps([tool, *sys.argv[1:]]), file=log)
fail = Path('fail').read_text()
if fail == tool or (tool == 'systemctl' and fail == sys.argv[3]):
    print('private diagnostic', file=sys.stderr)
    sys.exit(1)
if tool == 'systemctl' and 'show' in sys.argv:
    sys.stdout.buffer.write(Path('units').read_bytes())
if tool == 'journalctl':
    sys.stdout.buffer.write(Path('output').read_bytes())
''')
    fake.chmod(0o700)
    for tool in ('systemd-run', 'systemctl', 'journalctl'):
        (Path(tmp) / tool).symlink_to(fake)

    def job(*args, code=0, stdout='', units='', fail='', uid=1234, euid=1234, detail=''):
        calls.write_text('')
        (work / 'units').write_text(units)
        (work / 'fail').write_text(fail)
        body = script.replace('os.getuid()', str(uid)).replace('os.geteuid()', str(euid))
        env = {'PATH': '/dev/null:~/test path', 'SECRET': 'private', 'DBUS_SESSION_BUS_ADDRESS': 'remote'}
        r = subprocess.run([sys.executable, '-ISB', '-c', body, *args], cwd=work, env=env,
                           capture_output=True, timeout=5)
        assert r.returncode == code and r.stdout == stdout.encode(), (args, r.returncode, r.stdout[:200], r.stderr)
        assert b'private' not in r.stderr and b'Traceback' not in r.stderr, r.stderr
        assert r.stderr if code == 2 else r.stderr == detail.encode(), r.stderr
        return [json.loads(line) for line in calls.read_text().splitlines()]

    assert not job('--help', stdout='Usage: outpost-job start NAME [--timeout SECONDS] -- COMMAND [ARG...]\n'
                   '       outpost-job list\n       outpost-job {status|log|stop} NAME\n')
    assert not job('list', uid=0, code=2)
    assert not job('start', 'x', '--', 'true', euid=0, code=2)
    for bad in ('', '*', 'a?', '[a]', '-x', 'x.service', '../x', 'x@a', 'x\n', 'A', 'x' * 64):
        for action in ('status', 'stop', 'log'):
            assert not job(action, bad, code=2)
        assert not job('start', bad, '--', 'true', code=2)
    for bad in ('0', '-1', '+1', '86401', '1h', '2\n', '9' * 5000):
        assert not job('start', 'x', '--timeout', bad, '--', 'true', code=2)
    for bad in ((), ('list', 'x'), ('stop', 'x', 'y'), ('restart', 'x'), ('start', 'x'),
                ('start', 'x', 'true'), ('start', 'x', '--'), ('start', 'x', '--', '')):
        assert not job(*bad, code=2)

    literal = ['./program', 'a b', '', '$HOME', '$$', '%n', '*', '$(touch escaped)', 'a\nb', '--unit=other']
    unit = 'outpost-job-checks.service'
    scratch = set()
    for flags, seconds, scope, inherit in [
        ([], '86400', 'session-2.scope', []),
        (['--timeout', '1'], '1', 'user@1234.service/app.slice/agent.scope', ['--slice-inherit']),
    ]:
        (work / 'cgroup').write_text('0::/user.slice/user-1234.slice/' + scope + '\n')
        start, = job('start', 'checks', *flags, '--', *literal, stdout='checks started\n')
        directory = start[12].removeprefix('--property=RuntimeDirectory=')
        assert re.fullmatch('outpost-job-[a-f0-9]{32}', directory), start
        scratch.add(directory)
        assert start == ['systemd-run', '--user', '--quiet', '--no-ask-password', '--unit=' + unit,
                         '--description=Outpost job checks', '--service-type=exec', '--remain-after-exit',
                         '--same-dir', '--setenv=PATH', '--expand-environment=no',
                         f'--property=RuntimeMaxSec={seconds}s', '--property=RuntimeDirectory=' + directory,
                         '--property=RuntimeDirectoryMode=0700', '--property=ExitType=cgroup',
                         '--property=SyslogIdentifier=' + directory, '--property=StandardOutput=journal',
                         '--property=StandardError=inherit', *inherit, '--', *literal], start
    assert len(scratch) == 2 and not (work / 'escaped').exists()
    # The manager refuses occupied names. Never stop or retry on a failed start.
    collision, = job('start', 'checks', '--', 'private', fail='systemd-run', code=2)
    assert collision[0] == 'systemd-run'
    (work / 'cgroup').unlink()
    assert not job('start', 'checks', '--', 'true', code=2)

    show = ['systemctl', '--user', '--no-pager', 'show', '--all',
            '--property=Id,LoadState,Transient,RuntimeDirectory,SyslogIdentifier,ActiveState,SubState,Result,ExecMainCode,ExecMainStatus']
    exact = [show + [unit]]
    listing = [show + ['outpost-job-*.service']]

    def reply(name='checks', **changes):
        fields = dict(Result='success', ExecMainCode='0', ExecMainStatus='0', Id=f'outpost-job-{name}.service',
                      LoadState='loaded', RuntimeDirectory=directory, Transient='yes',
                      SyslogIdentifier=directory, ActiveState='active', SubState='running')
        fields.update(changes)
        return ''.join(f'{k}={v}\n' for k, v in fields.items())

    done = dict(SubState='exited', ExecMainCode='1')
    failed = dict(ActiveState='failed', SubState='failed', Result='exit-code', ExecMainCode='1', ExecMainStatus='7')
    expired = dict(failed, Result='timeout')
    for state, fields, code in [('running', {}, 0), ('succeeded', done, 0),
                                ('timeout', expired, 1), ('starting', dict(ActiveState='activating'), 0),
                                ('stopping', dict(ActiveState='deactivating'), 0)]:
        assert job('status', 'checks', units=reply(**fields), code=code, stdout=f'checks {state}\n') == exact
    for fields, detail in [(failed, 'Exit code 7\n'),
                           (dict(done, ExecMainCode='2', ExecMainStatus='15'), 'Signal 15\n'),
                           (dict(failed, Result='oom-kill'), 'The kernel killed a process in this job for lack of memory.\n')]:
        assert job('status', 'checks', units=reply(**fields), code=1, stdout='checks failed\n', detail=detail) == exact
    assert job('list') == listing
    units = '\n'.join([reply(), reply('old', **done), reply('broken', **failed), reply('long', **expired),
                       reply('foreign', RuntimeDirectory='private'), reply('other', Transient='no'),
                       reply('unrelated', Id='other.service')])
    assert job('list', units=units, stdout='checks running\nold succeeded\nbroken failed\nlong timeout\n') == listing
    for action in ('status', 'log', 'stop'):
        assert job(action, 'checks', units=reply(LoadState='not-found'), code=3, stdout='checks missing\n') == exact
        assert job(action, 'checks', fail='systemctl', code=2) == exact
        for bad in ('', 'invalid\n', reply(Transient='no'), reply(RuntimeDirectory='private'), reply(SyslogIdentifier='outpost-job-' + '0' * 32),
                    reply('alias'), reply(SyslogIdentifier='*'), reply(LoadState='masked'),
                    reply() + 'Id=other.service\n', reply() + '\n' + reply(), reply(ActiveState='unknown')):
            assert job(action, 'checks', units=bad, code=2) == exact
    for fields, verb in [({}, 'stop'), (done, 'stop'), (failed, 'reset-failed'), (expired, 'reset-failed')]:
        expected = exact + [['systemctl', '--user', '--no-ask-password', verb, unit]]
        assert job('stop', 'checks', units=reply(**fields), stdout='checks stopped\n') == expected
        assert job('stop', 'checks', units=reply(**fields), code=2, fail=verb) == expected
    journal = ['journalctl', '--user', '--quiet', '--no-pager', '--lines=100', '--output=cat',
               '_TRANSPORT=stdout', '_UID=1234', 'SYSLOG_IDENTIFIER=' + directory]
    (work / 'output').write_bytes(b'private' + b'a' * 65534 + b'\x1b\n')
    assert job('log', 'checks', units=reply(**expired), stdout='a' * 65534 + '?\n') == exact + [journal]
    assert job('log', 'checks', units=reply(), fail='journalctl', code=2) == exact + [journal]
