#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"
[[ $(systemd-detect-virt) == kvm && $OUTPOST_IT_ARCH == amd64 ]]
if [[ $1 == after-reboot ]]; then
    [[ $(cat /proc/sys/kernel/random/boot_id) != "$(cat "$work/boot-id")" ]]
    # Linger must bring the manager back before the developer logs in.
    manager="user@$(id -u dev).service"
    for ((i=0; i<100; i++)); do
        if systemctl is-active --quiet "$manager"; then break; fi
        sleep 0.2
    done
    systemctl is-active --quiet "$manager"
    cli=/usr/local/bin/agent-outpost
    call 0 root info --json
    python3 -IB - "$out" <<'PY'
import json, sys
with open(sys.argv[1]) as stream:
    r = json.load(stream)
assert r["complete"] and r["trusted_inputs"] and r["jobs_status"] == "available" and r["jobs"] == []
m = r["maintenance"]
assert m["reboot_requested"] is False and m["active_jobs"] == 0
assert m["t3_agent_slice"] == "unknown" and m["work"] == "unknown"
PY
    echo 'PASS reboot' >/dev/ttyS1
    exit 0
fi
cp /proc/sys/kernel/random/boot_id "$work/boot-id"
[[ ! -e $config && ! -e /home/dev && ! -s /root/.ssh/authorized_keys ]]
install -m 0755 /mnt/agent-outpost /usr/local/bin/agent-outpost
printf '%s  /usr/local/bin/agent-outpost\n' "$1" | sha256sum --check --strict -
install -m 0755 /mnt/outpost-job /usr/local/bin/outpost-job
call 0 root init --developer dev
printf 'schema_version = 1\n[machine]\ndeveloper = "dev"\ncreate_developer = true\n' >"$config"
call 10 root plan --exit-code --json
python3 -IB - "$cli" "$out" <<'PY'
import json, pathlib, signal, subprocess, sys
cli, path = sys.argv[1:]
plan = json.loads(pathlib.Path(path).read_text())
assert plan["complete"] and plan["exit_code"] == 10
args = [cli, "apply", "--yes", "--expect-plan", plan["plan_id"]]
with subprocess.Popen(args, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True) as child:
    for line in child.stdout:
        if line.strip() == "Applying core/apt-packages:tools":
            child.send_signal(signal.SIGINT)
            break
    else:
        raise AssertionError("did not reach the package step")
    rest = child.communicate(timeout=30)[0]
    assert child.returncode == 1 and "cancel" in rest.lower(), (child.returncode, rest[-150:])
retry = subprocess.run(args, capture_output=True, text=True)
assert retry.returncode == 1 and "plan changed" in retry.stderr
review = subprocess.run([cli, "plan", "--exit-code", "--json"], capture_output=True)
assert review.returncode == 10
current = json.loads(review.stdout)
assert current["complete"] and current["plan_id"] != plan["plan_id"]
states = {item["id"]:item["state"] for item in current["resources"]}
assert states["account/user-account:dev"] == "present" and states["core/apt-packages:tools"] == "pending"
PY
echo 'PASS interrupted apply and stale plan refusal'
loginctl enable-linger dev
systemctl start "user@$(id -u dev).service"
as_dev env XDG_RUNTIME_DIR="/run/user/$(id -u dev)" bash -seu <<'SH'
cd "$HOME"
systemd-run --user --quiet --unit=recovery-worker --slice=app-t3code-agents.slice sleep 120
systemctl --user set-property --runtime app-small.slice MemorySwapMax=0
/usr/local/bin/outpost-job start preview --timeout 120 --json -- sleep 100 >preview.json
systemd-run --user --scope --quiet --slice=app-small.slice /usr/local/bin/outpost-job start small --memory-mib 96 --timeout 30 -- \
    python3 -ISB -c 'import time; time.sleep(.5); data = bytearray(160 << 20)'
SH
rc=0
as_dev /usr/local/bin/outpost-job wait small --timeout 30 --json >"$out" || rc=$?
[[ $rc == 1 ]]
before=$(snapshot)
for user in root dev; do
    cli=/usr/local/bin/agent-outpost
    call 0 "$user" info --json
    python3 -IB - "$out" <<'PY'
import json, pathlib, sys
r = json.loads(pathlib.Path(sys.argv[1]).read_text())
assert r["complete"] and r["trusted_inputs"] and r["jobs_status"] == "available"
jobs = {item["name"]: item for item in r["jobs"]}
assert jobs["preview"]["job_id"] == json.loads(pathlib.Path("/home/dev/preview.json").read_text())["job_id"]
assert jobs["preview"]["state"] == "running"
assert jobs["small"]["failure"] == {"reason":"oom-kill"}
assert jobs["small"]["peak_memory_bytes"] > 0 and jobs["small"]["duration_ms"] > 0
assert "stop-expect-id" in next(t["capabilities"] for t in r["tools"] if t["name"] == "outpost-job")
m = r["maintenance"]
assert m["active_jobs"] == 1 and m["work"] == "busy" and m["t3_agent_slice"] == "populated"
PY
done
[[ $(snapshot) == "$before" ]]
# An interrupted helper update must not hide the live worker or run different code.
printf '\n# interrupted replacement\n' >>/usr/local/bin/outpost-job
call 0 root info --json
python3 -IB - "$out" <<'PY'
import json, sys
with open(sys.argv[1]) as stream:
    r = json.load(stream)
assert r["complete"] and r["jobs_status"] == "unavailable" and r["jobs"] is None
tool = next(t for t in r["tools"] if t["name"] == "outpost-job")
assert tool["state"] == "drifted" and "capabilities" not in tool
assert r["maintenance"]["active_jobs"] is None and r["maintenance"]["work"] == "busy"
PY
install -m 0755 /mnt/outpost-job /usr/local/bin/outpost-job
as_dev env XDG_RUNTIME_DIR="/run/user/$(id -u dev)" bash -seu <<'SH'
cd "$HOME"
id=$(python3 -IB -c 'import json; print(json.load(open("preview.json"))["job_id"])')
/usr/local/bin/outpost-job stop preview --expect-id "$id" --json >/dev/null
systemctl --user stop recovery-worker.service
SH
[[ ! -e /run/reboot-required ]]
touch /run/reboot-required
call 0 dev info --json
python3 -IB - "$out" <<'PY'
import json, sys
with open(sys.argv[1]) as stream:
    r = json.load(stream)
assert r["complete"] and r["jobs_status"] == "available"
assert [item["name"] for item in r["jobs"]] == ["small"]
m = r["maintenance"]
assert m["active_jobs"] == 0 and m["reboot_requested"] is True
assert (m["t3_agent_slice"], m["work"]) in (("empty", "no_activity_observed"), ("unknown", "unknown"))
PY
