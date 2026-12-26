"""Exercise memory and jobs without touching a live cgroup, manager or journal."""
import json
from pathlib import Path
import os
import re
import socket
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
    script = script.replace('/sys/fs/cgroup', str(work / 'groups')).replace('/proc/meminfo', 'meminfo')
    probe = '''
import os, resource, time
from pathlib import Path
time.monotonic_ns = lambda: 9_876_543_210
if Path('fail').read_text() == 'delayed':
    time.monotonic = lambda: 10 if Path('expired').exists() else 0
def affinity(pid):
    if Path('no-affinity').exists():
        raise OSError('private diagnostic')
    return {1, 2, 3}
os.sched_getaffinity = affinity
resource.getrlimit = lambda key: (1024, 4096)
def statvfs(path):
    # Exactly the two thresholds, regardless of host filesystem or free space.
    blocks, available, files, inodes = 4 << 20, 1 << 18, 200000, 16384
    if Path('pressure').exists():
        target, problem = Path('pressure').read_text().split(':')
        if os.path.normpath(path) == target:
            if problem == 'space':
                available -= 1
            if problem == 'inodes':
                inodes -= 1
            if problem == 'unknown':
                raise OSError('private diagnostic')
            if problem == 'small':
                blocks, available, files, inodes = 100, 10, 100, 10
            if problem == 'dynamic':
                files, inodes = 0, 0
    return os.statvfs_result((8192, 4096, blocks, blocks, available, files, files, inodes, 0, 255))
os.statvfs = statvfs
'''
    script = probe + script
    helper = Path(tmp) / 'outpost-job'
    calls = work / 'calls'
    fake = Path(tmp) / 'tool'
    fake.write_text(r'''#!/usr/bin/python3 -ISB
import json, os, sys
from pathlib import Path
tool = Path(sys.argv[0]).name
assert os.environ['XDG_RUNTIME_DIR'] == '/run/user/1234'
assert os.environ['PATH'] == '/dev/null:~/test path'
assert 'SECRET' not in os.environ and 'DBUS_SESSION_BUS_ADDRESS' not in os.environ
if '--setenv=TMPDIR' in sys.argv:
    assert os.environ['TMPDIR'] == '/private space/$x %i'
else:
    assert 'TMPDIR' not in os.environ
with open('calls', 'a') as log:
    print(json.dumps([tool, *sys.argv[1:]]), file=log)
fail = Path('fail').read_text()
if fail == tool or (tool == 'systemctl' and fail == sys.argv[3]) or (tool == 'busctl' and fail == sys.argv[8]):
    print('private diagnostic', file=sys.stderr)
    sys.exit(1)
if tool == 'systemd-run':
    print('private output')
if tool == 'systemctl' and 'show' in sys.argv:
    if 'Stop' in Path('calls').read_text():
        if fail == 'confirmation':
            sys.exit(1)
        if fail == 'delayed':
            Path('expired').touch()
    sys.stdout.buffer.write(Path('units').read_bytes())
    if Path('next').exists():
        Path('next').replace('units')
    elif Path('after').exists():
        Path('after').replace('units')
if tool == 'busctl' and sys.argv[8] == 'GetUnitByInvocationID':
    invocation = bytes(map(int, sys.argv[11:])).hex()
    key = ('_3' if invocation[0].isdigit() else '') + invocation
    if fail == 'path':
        key = 'private_2eservice'
    print(f'o "/org/freedesktop/systemd1/unit/{key}"')
if tool == 'busctl' and sys.argv[8] == 'Stop':
    print('o "/org/freedesktop/systemd1/job/42"')
if tool == 'journalctl':
    sys.stdout.buffer.write(Path('output').read_bytes())
''')
    fake.chmod(0o700)
    for tool in ('systemd-run', 'systemctl', 'journalctl', 'busctl'):
        (Path(tmp) / tool).symlink_to(fake)

    def job(*args, code=0, stdout='', units='', fail='', uid=1234, euid=1234, detail=None, temp=None):
        calls.write_text('')
        (work / 'units').write_text(units)
        (work / 'fail').write_text(fail)
        helper.write_text(script.replace('os.getuid()', str(uid)).replace('os.geteuid()', str(euid)))
        env = {'PATH': '/dev/null:~/test path', 'SECRET': 'private', 'DBUS_SESSION_BUS_ADDRESS': 'remote', 'HOME': '/home/dev'}
        if temp:
            env['TMPDIR'] = temp
        r = subprocess.run([sys.executable, '-ISB', helper, *args], cwd=work, env=env,
                           capture_output=True, timeout=5)
        assert r.returncode == code, (args, r.returncode, r.stdout[:200], r.stderr)
        assert b'private' not in r.stderr and b'Traceback' not in r.stderr, r.stderr
        assert r.stderr if code == 2 and detail is None else r.stderr == (detail or '').encode(), r.stderr
        commands = [json.loads(line) for line in calls.read_text().splitlines()]
        if stdout is None:
            assert b'private' not in r.stdout, r.stdout
            report = json.loads(r.stdout)
            assert report.pop('schema') == 1 and report.pop('command') == args[0]
            assert report.pop('complete') is (code != 2) and report.pop('exit_code') == code
            return report, commands
        assert r.stdout == stdout.encode(), (args, r.stdout[:200], r.stderr)
        return commands

    def structured(*args, **kwargs):
        return job(*args, stdout=None, **kwargs)

    assert not job('--help', stdout='Usage: outpost-job start NAME [--timeout SECONDS] [--memory-mib N] [--json] -- COMMAND [ARG...]\n'
                   '       outpost-job list [--json]\n       outpost-job limits\n'
                   '       outpost-job check --memory-mib N [--json]\n'
                   '       outpost-job wait NAME [--timeout SECONDS] [--expect-id ID] [--json]\n'
                   '       outpost-job status NAME [--expect-id ID] [--json]\n'
                   '       outpost-job log NAME [--expect-id ID]\n       outpost-job stop NAME [--expect-id ID [--json]]\n')
    assert not job('limits', uid=0, code=2)
    assert not job('limits', 'checks', code=2)
    # The leaf has no CPU controller. Sibling work counts against the parent.
    tree = work / 'groups'
    parent = tree / 'private.slice'
    leaf = parent / 'build.scope'
    leaf.mkdir(parents=True)
    (tree / 'cgroup.controllers').write_text('cpu memory pids')
    (work / 'cgroup').write_text('0::/private.slice/build.scope\n')
    for directory, controllers, current, limits in [
            (parent, 'cpu memory pids', '850', ('1000', 'max', '9', '10')),
            (leaf, 'memory pids', '100', ('300', '700', '6', '50'))]:
        (directory / 'cgroup.controllers').write_text(controllers)
        (directory / 'memory.current').write_text(current)
        for key, value in zip(('memory.high', 'memory.max', 'pids.current', 'pids.max'), limits):
            (directory / key).write_text(value + '\n')
    (parent / 'cpu.max').write_text('50000 100000\n')

    def limits(high, hard, tasks, quota, *, temp=None, **issues):
        expected = dict(memory_high_margin_bytes=high, memory_max_margin_bytes=hard, tasks_margin=tasks,
                        cpu_quota_cores=quota, affinity_cpus=3, open_files_soft=1024,
                        storage=dict.fromkeys(('root', 'work', 'home', 'runtime', 'temporary'), 'ok') | issues)
        assert not job('limits', stdout=json.dumps(expected) + '\n', temp=temp)

    limits(150, 600, 1, 0.5)
    (leaf / 'memory.high').write_text('50')
    (leaf / 'pids.current').write_text('51')
    (parent / 'cpu.max').write_text('max 100000')
    (leaf / 'memory.max').write_text('max')
    limits(0, 'max', 0, 'max')
    (leaf / 'cpu.max').write_text('30000 200000')
    (leaf / 'cgroup.controllers').write_text('cpu memory pids')
    (parent / 'cpu.max').write_text('100000 200000')
    (parent / 'pids.max').unlink()
    (parent / 'memory.current').write_text('-2')
    limits(None, 'max', None, 0.15)
    (parent / 'cpu.max').write_text('10000 0')
    limits(None, 'max', None, None)
    for membership in ['bad', '0::/../private', '0::/missing', '0::/\n0::/private.slice', '2:cpu:/']:
        (work / 'cgroup').write_text(membership + '\n')
        limits(None, None, None, None)
    (work / 'cgroup').write_text('0::/\n')
    limits('max', 'max', 'max', 'max')
    # A visible namespace root can have finite controls, unlike the host root.
    (tree / 'cpu.max').write_text('75000 100000')
    (tree / 'memory.high').write_text('0')
    (tree / 'memory.current').write_text('1024')
    (tree / 'memory.max').write_text('18446744073709551616')
    limits(0, None, 'max', 0.75)

    def capacity(code, *reasons, request=128, temp=None):
        data, commands = structured('check', '--memory-mib', str(request), '--json', code=code, detail='', temp=temp)
        assert not commands
        assert data.pop('result') == {0: 'fits', 10: 'wait', 2: 'unknown'}[code]
        assert data.pop('requested_memory_mib') == request
        assert sorted(data.pop('reasons')) == sorted(reasons)
        return data

    # The parent includes sibling usage. The leaf sets a tighter hard limit.
    # At equality there is room for the budget and exactly three more tasks.
    for name in ('memory.high', 'memory.max', 'cpu.max'):
        (tree / name).unlink()
    (work / 'cgroup').write_text('0::/private.slice/build.scope\n')
    (parent / 'memory.current').write_text(str(384 << 20))
    (parent / 'memory.high').write_text(str(512 << 20))
    (parent / 'pids.max').write_text('12')
    (parent / 'cpu.max').write_text('50000 100000')
    (leaf / 'memory.current').write_text(str(64 << 20))
    (leaf / 'memory.high').write_text('max')
    (leaf / 'memory.max').write_text(str(192 << 20))
    (leaf / 'pids.current').write_text('2')
    (leaf / 'cpu.max').write_text('max 100000')
    meminfo = work / 'meminfo'
    available = 'MemAvailable:    131072 kB\n'
    meminfo.write_text('MemFree: 0 kB\n' + available + 'SwapFree: 0 kB\n')
    budget = 128 << 20
    limits(budget, budget, 3, 0.5)
    assert structured('check', '--json', '--memory-mib', '128')[0]['result'] == 'fits'
    assert capacity(0) == dict(host_available_bytes=budget, memory_high_margin_bytes=budget,
                               memory_max_margin_bytes=budget, tasks_margin=3, cpu_quota_cores=0.5,
                               affinity_cpus=3, open_files_soft=1024,
                               storage=dict.fromkeys(('root', 'work', 'home', 'runtime', 'temporary'), 'ok'))
    assert not job('check', '--memory-mib', '128', stdout=(
        'fits  128 MiB requested in this session. No capacity reserved.\n'
        'Host available     128 MiB\nBefore throttling  128 MiB\nBefore hard limit  128 MiB\n'
        'Task slots         3 (3 needed during launch)\nStorage            ok\n'
        'CPU quota (cores)  0.5\nAllowed CPUs       3\n'))

    meminfo.write_text('MemAvailable: 131071 kB\n')
    assert capacity(10, 'host-memory')['host_available_bytes'] == budget - 1024
    meminfo.write_text(available)
    (parent / 'memory.current').write_text(str((384 << 20) + 1))
    assert capacity(10, 'memory-high')['memory_high_margin_bytes'] == budget - 1
    (parent / 'memory.high').write_text('max')
    (leaf / 'memory.max').write_text(str((192 << 20) - 1))
    assert capacity(10, 'memory-max')['memory_max_margin_bytes'] == budget - 1
    (leaf / 'memory.max').write_text('max')
    for slots in (2, 1, 0):
        (parent / 'pids.current').write_text(str(12 - slots))
        assert capacity(10, 'tasks')['tasks_margin'] == slots
    (parent / 'pids.current').write_text('private')
    assert capacity(2, 'tasks-unknown')['tasks_margin'] is None
    (parent / 'pids.max').write_text('max')
    pressure = work / 'pressure'
    scratch = '/private space/$x %i'
    for problem in ('space', 'inodes'):
        pressure.write_text(f'{scratch}:{problem}')
        assert capacity(10, problem, temp=scratch)['storage']['temporary'] == problem
    pressure.write_text(f'{scratch}:unknown')
    assert capacity(2, 'storage-unknown', temp=scratch)['storage']['temporary'] == 'unknown'

    # Keep all known shortages even when a critical reading is missing.
    (parent / 'memory.high').write_text('private')
    (leaf / 'memory.max').write_text('0')
    (parent / 'pids.max').write_text('11')
    meminfo.write_text('MemAvailable: 1 kB\n')
    mixed = capacity(2, 'host-memory', 'memory-high-unknown', 'memory-max', 'tasks-unknown', 'storage-unknown', temp=scratch)
    assert mixed['memory_high_margin_bytes'] is None and mixed['memory_max_margin_bytes'] == 0
    assert not job('check', '--memory-mib', '128', temp=scratch, code=2, detail='', stdout=(
        'unknown  128 MiB requested in this session. No capacity reserved.\n'
        'Host available     <1 MiB (below request)\nBefore throttling  unknown\nBefore hard limit  0 MiB (below request)\n'
        'Task slots         unknown (3 needed during launch)\nStorage            temporary unknown\n'
        'CPU quota (cores)  0.5\nAllowed CPUs       3\n'))
    pressure.unlink()
    (work / 'cgroup').write_text('0::/missing\n')
    capacity(2, 'host-memory', 'memory-high-unknown', 'memory-max-unknown', 'tasks-unknown')

    (work / 'cgroup').write_text('0::/\n')
    meminfo.unlink()
    assert capacity(2, 'host-memory-unknown')['host_available_bytes'] is None
    for invalid in ('MemFree: 999999 kB\n', available * 2, available.rstrip(), 'MemAvailable: -1 kB\n',
                    'MemAvailable: 123456 MB\n', 'MemAvailable: private kB\n', f'MemAvailable: {1 << 54} kB\n'):
        meminfo.write_text(invalid)
        assert capacity(2, 'host-memory-unknown')['host_available_bytes'] is None
    largest = (1 << 43) - 1
    meminfo.write_text('MemAvailable: 0 kB\n')
    pressure.write_text('/:space')
    # Two roles on a shared path give one reason and two storage findings.
    capacity(10, 'host-memory', 'space', request=largest, temp='/')
    assert not job('check', '--memory-mib', str(largest), temp='/', code=10, stdout=(
        f'wait  {largest} MiB requested in this session. No capacity reserved.\n'
        'Host available     0 MiB (below request)\nBefore throttling  no visible limit\nBefore hard limit  no visible limit\n'
        'Task slots         no visible limit (3 needed during launch)\n'
        'Storage            root low on space, temporary low on space\n'
        'CPU quota (cores)  no visible limit\nAllowed CPUs       3\n'))
    pressure.unlink()
    meminfo.write_text(f'MemAvailable: {(1 << 54) - 1} kB\n')
    unlimited = capacity(0, request=largest)
    assert unlimited['host_available_bytes'] == (1 << 64) - 1024
    assert all(unlimited[k] == 'max' for k in ('memory_high_margin_bytes', 'memory_max_margin_bytes',
                                               'tasks_margin', 'cpu_quota_cores'))
    # CPU readings guide parallelism without deciding whether memory fits.
    (tree / 'cpu.max').write_text('private')
    (work / 'no-affinity').touch()
    partial = capacity(0, request=1)
    assert partial['cpu_quota_cores'] is None and partial['affinity_cpus'] is None
    (work / 'no-affinity').unlink()

    assert not job('list', uid=0, code=2)
    assert not job('list', euid=1235, code=2)
    assert not job('start', 'x', '--', 'true', euid=0, code=2)
    for bad in ('', '*', 'a?', '[a]', '-x', 'x.service', '../x', 'x@a', 'x\n', 'A', 'x' * 64):
        for action in ('status', 'wait', 'stop', 'log'):
            assert not job(action, bad, code=2)
        assert not job('start', bad, '--', 'true', code=2)
    for bad in ('0', '-1', '+1', '86401', '1h', '2\n', '9' * 5000):
        assert not job('start', 'x', '--timeout', bad, '--', 'true', code=2)
        assert not job('wait', 'x', '--timeout', bad, code=2)
    for bad in ('0', '-1', '+1', '1.5', '2G', '32\n', '01', str(1 << 43), '1' * 5000):
        assert not job('start', 'x', '--memory-mib', bad, '--', 'true', code=2)
        assert not job('check', '--memory-mib', bad, code=2)
    assert not job('check', '--memory-mib', '128', uid=0, code=2)
    for flags in ((), ('--memory-mib',), ('--timeout', '1'), ('--memory-mib', '1', '--memory-mib', '2'),
                  ('--memory-mib', '1', '--', 'private'), ('--memory-mib', 'private'), ('--memory-mib', '1', '--json')):
        assert structured('check', *flags, '--json', code=2) == (dict(failure=dict(reason='error')), [])
    for flag in ('--memory-mib', '--timeout'):
        assert not job('start', 'x', flag, '200', flag, '100', '--', 'true', code=2)
    assert not job('wait', 'x', '--memory-mib', '100', code=2)
    assert not job('wait', 'x', '--', 'true', code=2)
    for bad in ((), ('list', 'x'), ('stop', 'x', 'y'), ('restart', 'x'), ('--guard', 'true'), ('start', 'x'),
                ('start', 'x', 'true'), ('start', 'x', '--'), ('start', 'x', '--', ''),
                ('start', 'x', '--expect-id', 'a' * 32, '--', 'true'), ('stop', 'x', '--timeout', '1'),
                ('log', 'x', '--json'), ('status', 'x', '--timeout', '1')):
        assert not job(*bad, code=2)
    assert structured('stop', 'x', '--json', code=2) == (dict(failure=dict(reason='error')), [])
    for action in ('status', 'wait', 'log', 'stop'):
        for bad in ([], [''], ['x' * 32], ['A' * 32], ['0' * 31], ['0' * 33], ['0' * 32 + '\n'],
                    ['0' * 32, '--expect-id', '0' * 32]):
            assert not job(action, 'checks', '--expect-id', *bad, code=2)
    for action in ('status', 'wait', 'start', 'stop'):
        assert structured(action, 'checks', '--json', '--json', code=2) == (dict(failure=dict(reason='error')), [])

    literal = ['./program', 'a b', '', '$HOME', '$$', '%n', '*', '$(touch escaped)', 'a\nb', '--unit=other',
               '--json', '--expect-id', 'private']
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
                         '--description=Outpost job checks', '--service-type=notify', '--remain-after-exit',
                         '--same-dir', '--setenv=PATH', '--expand-environment=no',
                         f'--property=RuntimeMaxSec={seconds}s', '--property=RuntimeDirectory=' + directory,
                         '--property=RuntimeDirectoryMode=0700', '--property=ExitType=cgroup',
                         '--property=WatchdogSec=5s', '--property=WatchdogSignal=SIGKILL',
                         '--property=TimeoutStartSec=10s', '--property=TimeoutStopSec=2s',
                         '--property=SyslogIdentifier=' + directory, '--property=StandardOutput=journal',
                         '--property=StandardError=inherit', *inherit, '--', str(helper), '--guard', '0', *literal], start
    assert len(scratch) == 2 and not (work / 'escaped').exists()
    accepted, (start,) = structured('start', 'checks', '--timeout', '90', '--json', '--memory-mib', '128', '--', *literal)
    job_id = accepted['job_id']
    assert re.fullmatch('[0-9a-f]{32}', job_id) and accepted == dict(name='checks', job_id=job_id, state='started')
    directory = 'outpost-job-' + job_id
    assert directory not in scratch and '--property=RuntimeDirectory=' + directory in start
    assert '--property=SyslogIdentifier=' + directory in start and '--property=RuntimeMaxSec=90s' in start
    assert start[start.index('--guard'):] == ['--guard', '134217728', *literal]
    for flags in (['--memory-mib', '128'], ['--memory-mib', '128', '--timeout', '60'],
                  ['--timeout', '60', '--memory-mib', '128']):
        start, = job('start', 'checks', *flags, '--', *literal, stdout='checks started\n')
        assert start.count('--property=MemoryMax=134217728') == 1 and '--slice-inherit' in start
        assert start[start.index('--guard'):] == ['--guard', '134217728', *literal]
        assert ('--property=RuntimeMaxSec=60s' in start) == ('--timeout' in flags)
    scratch = '/private space/$x %i'
    start, = job('start', 'checks', '--', 'true', temp=scratch, stdout='checks started\n')
    assert '--setenv=TMPDIR' in start and scratch not in start
    pressure = work / 'pressure'
    errors = dict(space='Low free space. Jobs require 10% free or 1 GiB, whichever is smaller.\n',
                  inodes='Low free inodes. Jobs require 10% free or 16384 inodes, whichever is smaller.\n',
                  unknown='Cannot measure available job storage.\n')
    for role, path in [('root', '/'), ('work', '.'), ('home', '/home/dev'), ('runtime', '/run/user/1234'),
                       ('temporary', '/tmp'), ('temporary', scratch)]:
        for problem, detail in errors.items():
            pressure.write_text(f'{path}:{problem}')
            temp = scratch if path == scratch else None
            limits(None, None, None, None, temp=temp, **{role: problem})
            assert not job('start', 'x', '--', 'true', temp=temp, code=2, detail=detail)
    assert not job('start', 'x', '--', 'env', 'TMPDIR=' + scratch, 'true', code=2, detail=errors['unknown'])
    assert structured('start', 'x', '--json', '--', 'private', temp=scratch, code=2) == (
        dict(failure=dict(reason='storage-unknown')), [])
    for problem in ('small', 'dynamic'):
        pressure.write_text(f'.:{problem}')
        job('start', 'x', '--', 'true', stdout='x started\n')
    pressure.unlink()
    # The manager refuses occupied names. Never stop or retry on a failed start.
    collision, = job('start', 'checks', '--', 'private', fail='systemd-run', code=2,
                     detail='Cannot confirm start. Check the command and look for an existing name in outpost-job list.\n')
    assert collision[0] == 'systemd-run'
    refused, (collision,) = structured('start', 'checks', '--json', '--', 'private', fail='systemd-run', code=2)
    attempted = refused.pop('attempted_job_id')
    assert re.fullmatch('[0-9a-f]{32}', attempted) and attempted != job_id
    assert '--property=RuntimeDirectory=outpost-job-' + attempted in collision
    assert refused == dict(failure=dict(reason='start-unconfirmed')) and collision[0] == 'systemd-run'
    (work / 'cgroup').unlink()
    assert not job('start', 'checks', '--', 'true', code=2)

    show = ['systemctl', '--user', '--no-pager', 'show', '--all',
            '--property=Id,LoadState,Transient,RuntimeDirectory,SyslogIdentifier,ActiveState,SubState,Result,ExecMainCode,ExecMainStatus,StatusText,InvocationID']
    exact = [show + [unit]]
    listing = [show + ['outpost-job-*.service']]
    invocation = '23' * 16

    def reply(name='checks', **changes):
        fields = dict(Result='success', ExecMainCode='0', ExecMainStatus='0', Id=f'outpost-job-{name}.service',
                      LoadState='loaded', RuntimeDirectory=directory, Transient='yes',
                      SyslogIdentifier=directory, ActiveState='active', SubState='running', StatusText='', InvocationID=invocation)
        fields.update(changes)
        return ''.join(f'{k}={v}\n' for k, v in fields.items())

    done = dict(SubState='exited', ExecMainCode='1')
    failed = dict(ActiveState='failed', SubState='failed', Result='exit-code', ExecMainCode='1', ExecMainStatus='7')
    expired = dict(failed, Result='timeout')
    absent = dict(LoadState='not-found', ActiveState='inactive', SubState='dead', InvocationID='')
    missing = reply(**absent)
    for state, fields, code in [('running', {}, 0), ('succeeded', done, 0),
                                ('timeout', expired, 1), ('starting', dict(ActiveState='activating'), 0),
                                ('stopping', dict(ActiveState='deactivating'), 0)]:
        assert job('status', 'checks', units=reply(**fields), code=code, stdout=f'checks {state}\n') == exact
    for fields, detail in [(failed, 'Exit code 7\n'),
                           (dict(failed, StatusText='exec'), 'Cannot execute the job command. Check its name, permissions and interpreter.\n'),
                           (dict(failed, StatusText='memory'), 'Cannot verify the requested job memory limit.\n'),
                           (dict(failed, StatusText='private'), 'Exit code 7\n'),
                           (dict(failed, StatusText='Signal 15', ExecMainStatus='143'), 'Signal 15\n'),
                           (dict(failed, Result='watchdog'), 'The job storage monitor stopped responding.\n'),
                           (dict(done, ExecMainCode='2', ExecMainStatus='15'), 'Signal 15\n'),
                           (dict(failed, Result='oom-kill'), 'The kernel killed a process in this job for lack of memory.\n')]:
        assert job('status', 'checks', units=reply(**fields), code=1, stdout='checks failed\n', detail=detail) == exact
    for reason, detail in errors.items():
        fields = dict(failed, Result='watchdog', StatusText=reason)
        assert job('status', 'checks', units=reply(**fields), code=1, stdout='checks failed\n', detail=detail) == exact
    assert job('wait', 'checks', units=reply(**done), stdout='checks succeeded\n') == exact
    assert job('wait', 'checks', units=reply(**failed), code=1, stdout='checks failed\n', detail='Exit code 7\n') == exact
    assert job('wait', 'checks', units=reply(**expired), code=1, stdout='checks timeout\n') == exact
    polls = job('wait', 'checks', '--timeout', '1', units=reply(), code=10, stdout='checks running\n')
    assert len(polls) > 1 and polls == exact * len(polls)
    for changes, code, out, err in [
            (done, 0, 'checks succeeded\n', ''),
            (absent, 3, 'checks missing\n', ''),
            (dict(done, RuntimeDirectory='outpost-job-' + '1' * 32, SyslogIdentifier='outpost-job-' + '1' * 32),
             2, '', 'Job name was reused while waiting. Check outpost-job list.\n')]:
        (work / 'next').write_text(reply(**changes))
        assert job('wait', 'checks', units=reply(), code=code, stdout=out, detail=err) == exact * 2
    assert job('list') == listing
    units = '\n'.join([reply(), reply('old', **done), reply('broken', **failed), reply('long', **expired),
                       reply('foreign', RuntimeDirectory='private'), reply('other', Transient='no'),
                       reply('unrelated', Id='other.service')])
    assert job('list', units=units, stdout='checks running\nold succeeded\nbroken failed\nlong timeout\n') == listing
    for action in ('status', 'wait', 'log', 'stop'):
        assert job(action, 'checks', units=missing, code=3, stdout='checks missing\n') == exact
        assert job(action, 'checks', fail='systemctl', code=2) == exact
        for bad in ('', 'invalid\n', reply(Transient='no'), reply(RuntimeDirectory='private'), reply(SyslogIdentifier='outpost-job-' + '0' * 32),
                    reply('alias'), reply(SyslogIdentifier='*'), reply(LoadState='masked'), reply(LoadState='not-found'),
                    reply() + 'Id=other.service\n', reply() + '\n' + reply(), reply(ActiveState='unknown')):
            assert job(action, 'checks', units=bad, code=2) == exact
    journal = ['journalctl', '--user', '--quiet', '--no-pager', '--lines=100', '--output=cat',
               '_TRANSPORT=stdout', '_UID=1234', 'SYSLOG_IDENTIFIER=' + directory]
    (work / 'output').write_bytes(b'private' + b'a' * 65534 + b'\x1b\n')
    assert job('log', 'checks', units=reply(**expired), stdout='a' * 65534 + '?\n') == exact + [journal]
    assert job('log', 'checks', units=reply(), fail='journalctl', code=2) == exact + [journal]

    # A separate invocation can pin the start acknowledgement, including for
    # journal reads. A reused name must never reveal the replacement's output.
    guard_id = ['--expect-id', job_id]
    other_id = 'b' * 32
    other = dict(RuntimeDirectory='outpost-job-' + other_id, SyslogIdentifier='outpost-job-' + other_id)
    assert job('log', 'checks', *guard_id, units=reply(), stdout='a' * 65534 + '?\n') == exact + [journal]
    for action in ('status', 'wait', 'log', 'stop'):
        assert job(action, 'checks', *guard_id, units=reply(**other), code=2,
                   detail='Job ID mismatch. Check outpost-job list.\n') == exact
    query = show[:-1] + [show[-1] + ',ExecMainStartTimestampMonotonic,ExecMainExitTimestampMonotonic,MemoryPeak']
    single, many = [query + [unit]], [query + ['outpost-job-*.service']]
    mismatch = dict(failure=dict(reason='id-mismatch'))
    for action in ('status', 'wait', 'stop'):
        assert structured(action, 'checks', '--json', *guard_id, units=reply(**other), code=2) == (mismatch, single)
        assert structured(action, 'checks', *guard_id, '--json', units=missing, code=3) == (
            dict(name='checks', job_id=None, state='missing'), single)
    (work / 'next').write_text(reply(**done, **other))
    assert structured('wait', 'checks', '--json', *guard_id, units=reply(), code=2) == (mismatch, single * 2)

    # Only the invocation-specific object may be stopped or reset. Losing
    # that object to a concurrent stop must never trigger a name-based retry.
    bus = ['busctl', '--user', '--allow-interactive-authorization=no', '--timeout=5s', 'call', 'org.freedesktop.systemd1']
    lookup = bus + ['/org/freedesktop/systemd1', 'org.freedesktop.systemd1.Manager', 'GetUnitByInvocationID',
                    'ay', '16', *map(str, bytes.fromhex(invocation))]
    target = bus + ['/org/freedesktop/systemd1/unit/_3' + invocation, 'org.freedesktop.systemd1.Unit']
    stop, reset = target + ['Stop', 's', 'replace'], target + ['ResetFailed']
    cancel = ('stop', 'checks', *guard_id, '--json')
    stopped = dict(name='checks', job_id=job_id, state='stopped', previous_state='running')
    uncertain = dict(failure=dict(reason='stop-unconfirmed'))
    for fields, method, previous in [({}, stop, 'running'), (done, stop, 'succeeded'),
                                     (failed, reset, 'failed'), (expired, reset, 'timeout')]:
        (work / 'next').write_text(missing)
        expected = [lookup, method]
        assert structured(*cancel, units=reply(**fields)) == (dict(stopped, previous_state=previous), single + expected + single)
        assert structured(*cancel, units=reply(**fields), fail=method[8], code=2) == (uncertain, single + expected)
    for malformed in ('', '0' * 32, 'a' * 31, 'private', 'A' * 32):
        assert structured(*cancel, units=reply(InvocationID=malformed), code=2) == (uncertain, single)
    for problem in ('path', 'busctl'):
        assert structured(*cancel, units=reply(), fail=problem, code=2) == (uncertain, single + [lookup])
    for problem, outcome in [('confirmation', missing), ('', 'private\n'), ('', reply(LoadState='not-found')),
                             ('', reply(**other, InvocationID='')), ('delayed', reply(ActiveState='deactivating'))]:
        (work / 'next').write_text(outcome)
        assert structured(*cancel, units=reply(), fail=problem, code=2) == (uncertain, single + [lookup, stop] + single)
    (work / 'next').write_text(reply(**other, InvocationID='c' * 32))
    assert structured(*cancel, units=reply()) == (stopped, single + [lookup, stop] + single)
    (work / 'next').write_text(reply(**failed))
    (work / 'after').write_text(missing)
    assert structured(*cancel, units=reply()) == (stopped, single + [lookup, stop] + single + [reset] + single)
    (work / 'next').write_text(reply(ActiveState='deactivating'))
    (work / 'after').write_text(missing)
    assert job('stop', 'checks', units=reply(), stdout='checks stopped\n') == exact + [lookup, stop] + exact * 2
    (work / 'next').write_text(missing)
    calls_by_id = job('stop', 'checks', *guard_id, units=reply(InvocationID='a' * 32), stdout='checks stopped\n')
    assert calls_by_id[2][6] == '/org/freedesktop/systemd1/unit/' + 'a' * 32

    live = dict(ExecMainStartTimestampMonotonic='1234000', ExecMainExitTimestampMonotonic='0', MemoryPeak='4194304')
    finished = dict(live, ExecMainExitTimestampMonotonic='1357999')
    running = dict(name='checks', job_id=job_id, state='running', duration_ms=8642, peak_memory_bytes=4194304, failure=None)
    success = dict(running, state='succeeded', duration_ms=123)
    assert structured('status', 'checks', *guard_id, '--json', units=reply(**live)) == (running, single)
    result, polls = structured('wait', 'checks', *guard_id, '--timeout', '1', '--json', units=reply(**live), code=10)
    assert result == running and len(polls) > 1 and polls == single * len(polls)
    (work / 'next').write_text(reply(**done, **finished))
    assert structured('wait', 'checks', '--json', *guard_id, units=reply(**live)) == (success, single * 2)
    for fields in ({}, dict(live, MemoryPeak='[not set]'),
                   dict(finished, ExecMainStartTimestampMonotonic='0', MemoryPeak=str((1 << 64) - 1)),
                   dict(finished, ExecMainExitTimestampMonotonic='1', MemoryPeak='-1'),
                   dict(finished, ExecMainExitTimestampMonotonic='private', MemoryPeak='9' * 5000)):
        assert structured('status', 'checks', '--json', units=reply(**done, **fields)) == (
            dict(success, duration_ms=None, peak_memory_bytes=None), single)
    for fields, why in [(expired, dict(reason='timeout')), (failed, dict(reason='exit-code', exit_code=7)),
                        (dict(failed, StatusText='Signal 15', ExecMainStatus='143'), dict(reason='signal', signal=15)),
                        (dict(done, ExecMainCode='3', ExecMainStatus='6'), dict(reason='signal', signal=6)),
                        (dict(failed, Result='watchdog'), dict(reason='watchdog')),
                        (dict(failed, Result='oom-kill', StatusText='private'), dict(reason='oom-kill')),
                        (dict(failed, StatusText='private', ExecMainStatus='private'), dict(reason='unknown')),
                        (dict(failed, StatusText='unknown'), dict(reason='storage-unknown')),
                        *((dict(failed, StatusText=key), dict(reason=key)) for key in ('memory', 'exec', 'space', 'inodes'))]:
        expected = dict(success, state='timeout' if fields == expired else 'failed', failure=why)
        assert structured('wait', 'checks', '--json', units=reply(**fields, **finished), code=1) == (expected, single)
    assert structured('list', '--json') == (dict(jobs=[]), many)
    units = '\n'.join([reply(**live), reply('old', **done, **finished, **other), reply('foreign', RuntimeDirectory='private'),
                       reply('broken', **failed, StatusText='private', **finished)])
    broken = dict(success, name='broken', state='failed', failure=dict(reason='exit-code', exit_code=7))
    assert structured('list', '--json', units=units) == (
        dict(jobs=[running, dict(success, name='old', job_id=other_id), broken]), many)
    assert structured('list', '--json', fail='systemctl', code=2) == (dict(failure=dict(reason='manager')), many)
    assert structured('list', '--json', units=units + '\n' + reply(StatusText='private', SyslogIdentifier='private'),
                      code=2) == (dict(failure=dict(reason='error')), many)

    # Exercise the real supervisor with a private notification socket. Only
    # the test children run here. No signal goes to a unit or another job.
    with socket.socket(socket.AF_UNIX, socket.SOCK_DGRAM) as manager:
        address = str(Path(tmp) / 'notify')
        manager.bind(address)
        manager.setblocking(False)

        def guard(child, code=0, detail='', stdout='', mock='', executable=sys.executable, memory='0'):
            env = dict(PATH='/usr/bin', HOME='/home/dev', TMPDIR=scratch, NOTIFY_SOCKET=address, WATCHDOG_USEC='5000000')
            body = "import os\nos.environ['WATCHDOG_PID'] = str(os.getpid())\n" + mock + script
            helper.write_text(body.replace('os.getuid()', '1234').replace('os.geteuid()', '1234'))
            p = subprocess.run([sys.executable, '-ISB', helper, '--guard', memory, executable, '-ISB', '-c',
                                child, *literal], cwd=work, env=env, capture_output=True, text=True, timeout=5)
            assert (p.returncode, p.stdout, p.stderr) == (code, stdout, detail), p
            messages = []
            while True:
                try:
                    messages.append(manager.recv(512).decode())
                except BlockingIOError:
                    return messages

        assert guard('''import sys, os, json
assert not any(k in os.environ for k in ('NOTIFY_SOCKET', 'WATCHDOG_USEC', 'WATCHDOG_PID'))
print(json.dumps(sys.argv[1:]))''', stdout=json.dumps(literal) + '\n') == ['READY=1']
        assert guard('', code=2, executable='./private-missing',
                     detail='Cannot execute the job command. Check its name, permissions and interpreter.\n') == ['STATUS=exec']
        # Do not run the payload if the user manager ignored the requested ceiling.
        (work / 'cgroup').write_text('0::/private.slice/build.scope\n')
        for value in ('max', '1', '268435456', None):
            if value is None:
                (leaf / 'memory.max').unlink()
            else:
                (leaf / 'memory.max').write_text(value)
            assert guard('raise AssertionError', code=2, memory='134217728',
                         detail='Cannot verify the requested job memory limit.\n') == ['STATUS=memory']
        (leaf / 'memory.max').write_text('134217728\n')
        assert guard('', memory='134217728') == ['READY=1']
        assert guard('raise SystemExit(125)', code=125) == ['READY=1']
        assert guard('import os; os.kill(os.getpid(), 15)', code=143) == ['READY=1', 'STATUS=Signal 15']
        # A grandchild in a new session must keep the supervisor checking,
        # without replacing the original command's exit code.
        messages = guard('''import os, time
if os.fork():
    os._exit(7)
os.setsid()
if os.fork():
    os._exit(0)
time.sleep(.4)''', code=7)
        assert messages[0] == 'READY=1' and 'WATCHDOG=1' in messages, messages
        for path in (scratch, '/run/user/1234'):
            for problem, detail in errors.items():
                pressure.write_text(f'{path}:{problem}')
                assert guard('raise AssertionError', code=2, detail=detail) == [f'STATUS={problem}']
                pressure.unlink()
                child = f"import pathlib; pathlib.Path('pressure').write_text({path!r} + ':{problem}')"
                assert guard(child, code=1, detail=detail) == ['READY=1', f'STATUS={problem}\nWATCHDOG=trigger']
                pressure.unlink()

        # Keep a simulated writer running until the next poll. There is no
        # live manager to stop a real process when the watchdog triggers.
        writer = '''
def spawn(*args, **kwargs):
    with open('pressure', 'w') as f:
        f.write('.:space')
    return 42
os.posix_spawnp = spawn
os.waitpid = lambda *args: (0, 0)
'''
        assert guard('', code=1, detail=errors['space'], mock=writer) == ['READY=1', 'STATUS=space\nWATCHDOG=trigger']
