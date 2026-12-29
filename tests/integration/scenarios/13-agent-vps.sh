#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"
[[ $(systemd-detect-virt) == kvm && $OUTPOST_IT_ARCH == amd64 ]]
cd /var/lib/outpost-it

if [[ $1 == after-reboot ]]; then
    [[ $(cat /proc/sys/kernel/random/boot_id) != "$(cat "$work/boot-id")" ]]
    cmp "$work/host-key" /etc/ssh/ssh_host_ed25519_key.pub
    # Check linger and the editor before any developer login could start them.
    for ((i=0; i<60; i++)); do
        if curl -qfs --noproxy '*' --max-time 2 http://127.0.0.1:3773/api/auth/session >/dev/null; then break; fi
        sleep 1
    done
    systemctl is-active --quiet "user@$(id -u dev).service"
    call 0 root status t3code/service --exit-code --json
    jq -e '.complete and .resources[0].check == "healthy"' "$out" >/dev/null
    bash scenarios/05-path.sh
    call 0 root plan --exit-code
    call 0 root status --exit-code
    echo 'PASS reconnect' >/dev/ttyS1
    bash scenarios/14-t3code.sh
    echo 'PASS T3' >/dev/ttyS1
    exit 0
fi

[[ $1 == preserve-rex || $1 == install-rex ]]
[[ ! -e $config && ! -L $config && ! -e /home/dev ]]
cp /proc/sys/kernel/random/boot_id "$work/boot-id"
cp /etc/ssh/ssh_host_ed25519_key.pub "$work/host-key"
bash /mnt/install-custom.sh starbay-outpost "$2" </mnt/agent-outpost
printf '%s  %s\n' "$2" "$cli" | sha256sum --check --strict -
call 0 root version --json
python3 -IB -c '
import json, sys
r = json.load(sys.stdin)
assert r["complete"] and r["extra_components"] == ["user-manager", "agents", "t3code"]' <"$out"
install -D -m 0644 /mnt/coding-box.toml "$config"
if [[ $1 == preserve-rex ]]; then
    # Exercise foreign launcher preservation without downloading or running Rex.
    ln -sT /usr/bin/false /usr/local/bin/rex
fi
bash scenarios/03-first-apply.sh agent-vps
bash scenarios/04-workbench.sh "$1"
bash scenarios/05-path.sh
echo 'PASS provision' >/dev/ttyS1
call 0 root plan --exit-code --json
jq -e '.complete and .exit_code == 0 and (.resources | all(.state == "present"))' "$out" >/dev/null
call 0 root status --exit-code
call 0 root apply --yes
grep -Fxq 'Nothing to change.' "$out"
if grep -q '^Applying ' "$out"; then exit 1; fi
call 0 root plan --exit-code
echo 'PASS repeat' >/dev/ttyS1
