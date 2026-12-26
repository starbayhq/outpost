#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"

export DEBIAN_FRONTEND=noninteractive
apt-get update >"$out" 2>&1
apt-get install --no-install-recommends --no-remove -y git python3-gi gir1.2-webkit-6.0 xvfb fonts-dejavu-core fonts-liberation \
    tigervnc-standalone-server xauth openbox scrot xdotool >>"$out" 2>&1
loginctl enable-linger ituser
systemctl start "user@$(id -u ituser).service"
# The helper files belong to the test account. Never run them as root.
runuser -u ituser -- bash -seu <<'SH'
cd ~/inbox
chmod 0755 outpost-job outpost-browser
cat >index.html <<'HTML'
<!doctype html>
<fieldset disabled><button>Click</button></fieldset>
<div class="result"></div>
<a id="next" href="/next">Same origin</a>
<a id="other" href="http://127.0.0.1:8766/">Other origin</a>
<script>
const button = document.querySelector('button');
if (localStorage.visited) button.remove();
localStorage.visited = 'yes';
setTimeout(() => { button.parentNode.disabled = false; }, 200);
button.onclick = () => setTimeout(async () => {
    await fetch('/?clicked=' + innerWidth);
    document.querySelector('.result').textContent = 'done';
}, 400);
</script>
HTML
./outpost-job start page --timeout 120 -- python3 -IB -m http.server 8765 --bind 127.0.0.1
# An agent scope can have stricter limits than an ordinary login.
XDG_RUNTIME_DIR=/run/user/$(id -u)
export XDG_RUNTIME_DIR
systemctl --user set-property --runtime app-measure.slice MemoryHigh=256M MemoryMax=384M CPUQuota=50% TasksMax=100
systemd-run --user --quiet --scope --slice=app-measure.slice ./outpost-job start capacity --memory-mib 320 -- ./outpost-job limits
systemd-run --user --quiet --scope --slice=app-agent.slice ./outpost-job start deadline --timeout 2 -- bash -c 'sleep 60 &'
[[ $(systemctl --user show -p Slice --value outpost-job-deadline.service) == app-agent.slice ]]
./outpost-job start broken --json -- bash -c 'echo sample-error >&2; exit 7' >broken.json
# Keep the test deterministic even if the guest has swap. Only the job sets a RAM ceiling.
systemctl --user set-property --runtime app-small.slice MemorySwapMax=0
systemd-run --user --quiet --scope --slice=app-small.slice ./outpost-job start small --timeout 30 --memory-mib 96 -- \
    python3 -ISB -c 'import time; time.sleep(.5); data = bytearray(160 << 20)'
SH

# Reconnect from a separate session.
runuser -u ituser -- python3 -IB - <<'PY'
from pathlib import Path
import http.client, json, os, stat, struct, subprocess, time

os.chdir(Path.home() / 'inbox')

def job(*args, code=0, detail=None):
    p = subprocess.run(['./outpost-job', *args], capture_output=True, text=True)
    assert p.returncode == code, (args, p.returncode, p.stdout, p.stderr)
    if detail is not None:
        assert p.stderr.strip() == detail, p.stderr
    return p.stdout.strip()

assert job('wait', 'capacity') == 'capacity succeeded'
peak = subprocess.check_output(['/usr/bin/systemctl', '--user', 'show', 'outpost-job-capacity.service',
                                '-p', 'MemoryPeak', '-p', 'MemoryMax'], text=True,
                               env={**os.environ, 'XDG_RUNTIME_DIR': f'/run/user/{os.getuid()}'})
memory = dict(row.split('=', 1) for row in peak.splitlines())
assert 0 < int(memory['MemoryPeak']) < int(memory['MemoryMax']) == 320 << 20, memory
finished = json.loads(job('status', 'capacity', '--json'))
assert finished['peak_memory_bytes'] == int(memory['MemoryPeak']) and finished['duration_ms'] > 0
for _ in range(40):
    if sample := job('log', 'capacity'):
        break
    time.sleep(.1)
limits = json.loads(sample)
assert 0 <= limits['memory_high_margin_bytes'] < 256 << 20
assert 0 <= limits['memory_max_margin_bytes'] < 320 << 20
assert 0 < limits['cpu_quota_cores'] <= .5 and 0 <= limits['tasks_margin'] < 100
assert limits['affinity_cpus'] > 0 and limits['open_files_soft'] > 0
job('stop', 'capacity')

assert job('wait', 'small', code=1, detail='The kernel killed a process in this job for lack of memory.') == 'small failed'
assert json.loads(job('wait', 'small', '--json', code=1))['failure'] == {'reason': 'oom-kill'}
job('stop', 'small')
assert job('status', 'page') == 'page running'
collision = json.loads(job('start', 'page', '--json', '--', 'true', code=2))
assert not collision['complete'] and collision['failure'] == {'reason': 'start-unconfirmed'}
stale = json.loads(job('status', 'page', '--json', '--expect-id', collision['attempted_job_id'], code=2))
assert stale['failure'] == {'reason': 'id-mismatch'} and 'job_id' not in stale
assert job('wait', 'page', '--timeout', '1', code=10) == 'page running'
refused = json.loads(job('start', 'missing', '--json', '--', './nonexistent-command', code=2))
retained = json.loads(job('status', 'missing', '--json', '--expect-id', refused['attempted_job_id'], code=1))
assert retained['failure'] == {'reason': 'exec'}
assert job('status', 'missing', code=1, detail='Cannot execute the job command. Check its name, permissions and interpreter.') == 'missing failed'
assert job('stop', 'missing') == 'missing stopped'
url = 'http://127.0.0.1:8765/'
for _ in range(50):
    server = http.client.HTTPConnection('127.0.0.1', 8765, timeout=2)
    try:
        server.request('HEAD', '/')
        assert server.getresponse().status == 200
        break
    except ConnectionRefusedError:
        time.sleep(.1)
    finally:
        server.close()
else:
    raise AssertionError('preview did not start')
sizes = ['1280x720', '390x844']
checks = [subprocess.Popen(['./outpost-browser', url, '--size', size, '--click', 'button',
                            '--wait-for', '.result'], stdout=subprocess.PIPE, text=True) for size in sizes]
images = set()
for size, check in zip(sizes, checks):
    output, _ = check.communicate(timeout=50)
    assert check.returncode == 0
    path = Path(output.strip())
    assert path.parent == Path('/tmp') and path not in images
    assert stat.S_IMODE(path.stat().st_mode) == 0o600
    png = path.read_bytes()
    assert png.startswith(b'\x89PNG\r\n\x1a\n') and struct.unpack('>II', png[16:24]) == tuple(map(int, size.split('x')))
    images.add(path)
for args, hint in [([url + 'missing'], 'HTTP response'), ([url, '--wait-for', '['], 'CSS selectors'),
                   ([url, '--click', '#next'], 'Blocked navigation'), ([url, '--click', '#other'], 'Blocked navigation')]:
    error = subprocess.run(['./outpost-browser', *args], capture_output=True, text=True)
    assert error.returncode == 1 and not error.stdout and hint in error.stderr, (hint, error.stderr)
log = job('log', 'page')
for width in (1280, 390):
    assert log.count(f'GET /?clicked={width} HTTP/') == 1
original = json.loads(Path('broken.json').read_text())['job_id']
guard = ('--expect-id', original)
jobs = json.loads(job('list', '--json'))['jobs']
assert {j['name']: j['job_id'] for j in jobs}['broken'] == original
failed = json.loads(job('wait', 'broken', *guard, '--json', code=1))
assert failed['job_id'] == original and failed['failure'] == {'reason': 'exit-code', 'exit_code': 7}
assert 'sample-error' in job('log', 'broken', *guard)
assert job('status', 'broken', code=1, detail='Exit code 7') == 'broken failed'
assert job('wait', 'deadline', '--timeout', '12', code=1) == 'deadline timeout'
for name in ('page', 'broken', 'deadline'):
    saved = next(j['job_id'] for j in jobs if j['name'] == name)
    released = json.loads(job('stop', name, '--expect-id', saved, '--json'))
    assert released['job_id'] == saved and released['state'] == 'stopped' and released['complete']
    assert released['previous_state'] == {'page': 'running', 'broken': 'failed', 'deadline': 'timeout'}[name]
assert not job('list')
assert job('status', 'broken', code=3) == 'broken missing'
# Reuse a cleared name. Literal arguments and logs belong to this invocation.
job('start', 'broken', '--', 'sh', '-c', 'sleep 1; echo "$1"', 'sh', '$HOME %i')
for action in ('wait', 'status', 'stop'):
    stale = json.loads(job(action, 'broken', *guard, '--json', code=2))
    assert not stale['complete'] and stale['failure'] == {'reason': 'id-mismatch'} and 'job_id' not in stale
assert not job('log', 'broken', *guard, code=2)
assert job('wait', 'broken') == 'broken succeeded'
for _ in range(40):
    if job('log', 'broken') == '$HOME %i':
        break
    time.sleep(.1)
else:
    raise AssertionError('unexpected result or journal entry after job reuse')
job('stop', 'broken')
assert not job('list')

# Force the name to change hands after the helper resolves the invocation
# but before systemd receives Stop or ResetFailed. Use the unmodified helper.
interleave = """
import runpy, subprocess, sys
method = sys.argv.pop(1)
def reuse(event, args):
    if event == 'subprocess.Popen' and args[0] == '/usr/bin/busctl' and method in args[1]:
        subprocess.check_output(['./outpost-job', *sys.argv[1:]])
        subprocess.check_output(['./outpost-job', 'start', 'race', '--', 'sleep', '40'])
sys.addaudithook(reuse)
runpy.run_path('./outpost-job', run_name='__main__')
"""
for method, command in [('Stop', ['sleep', '40']), ('ResetFailed', ['false'])]:
    old = json.loads(job('start', 'race', '--json', '--', *command))['job_id']
    if method == 'ResetFailed':
        assert job('wait', 'race', code=1) == 'race failed'
    p = subprocess.run(['/usr/bin/python3', '-ISB', '-c', interleave, method, 'stop', 'race',
                        '--expect-id', old, '--json'], capture_output=True, timeout=15)
    assert p.returncode == 2 and json.loads(p.stdout)['failure']['reason'] == 'stop-unconfirmed'
    current = json.loads(job('status', 'race', '--json'))
    assert current['state'] == 'running' and current['job_id'] != old
    job('stop', 'race', '--expect-id', current['job_id'])
assert not job('list')
PY

bash "$guest/job-storage.sh"
bash "$guest/workspace.sh"
runuser -u ituser -- python3 -IB /home/ituser/inbox/checkpoint_test.py
bash "$guest/desktop.sh"
