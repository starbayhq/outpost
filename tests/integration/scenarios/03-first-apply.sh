#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"

! getent passwd dev >/dev/null || exit 1
if [[ ${1:-} == agent-vps ]]; then
    cmp "$config" /mnt/coding-box.toml
else
    sed -i 's/^rootless = true$/rootless = false/' "$config"
    for switch in ssh firewall tuning rootless; do grep -Fxq "$switch = false" "$config"; done
fi
# OrbStack omits the Ubuntu sshd package. Use its stock settings, only in this fixture.
if [[ ! -x /usr/sbin/sshd ]]; then
    apt-get -qq update >"$work/ssh-setup" 2>&1
    DEBIAN_FRONTEND=noninteractive apt-get -qq install -y --no-install-recommends openssh-server >>"$work/ssh-setup" 2>&1
fi
install -d -m 0755 /run/sshd
/usr/sbin/sshd -T -C user=root >"$work/sshd-settings"
grep -Eq '^permitrootlogin (yes|prohibit-password|without-password)$' "$work/sshd-settings"
grep -Fxq 'pubkeyauthentication yes' "$work/sshd-settings"
[[ ! -s /root/.ssh/authorized_keys && ! -L /root/.ssh/authorized_keys && ! -s /root/.ssh/authorized_keys2 && ! -L /root/.ssh ]]
if [[ ! -e /root/.ssh ]]; then install -d -m 0700 /root/.ssh; fi
[[ -d /root/.ssh && $(stat -c %u /root/.ssh) == 0 && -z $(find /root/.ssh -maxdepth 0 -perm /022 -print) ]]
# Keep the disposable client identity through a guest reboot.
keys=$(runuser -u ituser -- mktemp -d /home/ituser/login.XXXXXXXX)
printf '%s\n' "$keys" >"$work/key-fixture-dir"
for key in plain restricted; do
    runuser -u ituser -- ssh-keygen -q -t ed25519 -N '' -C '' -f "$keys/$key"
done
{ cat "$keys/plain.pub"; printf 'restrict '; cat "$keys/restricted.pub"; } >/root/.ssh/authorized_keys
chmod 0600 /root/.ssh/authorized_keys
# Keep a private search pattern for both key blobs. Print only the assertion result.
awk '{print $2}' "$keys/plain.pub" "$keys/restricted.pub" >"$work/key-blobs"
check_keys_absent() {
    local rc=0
    grep -Fqf "$work/key-blobs" "$@" || rc=$?
    [[ $rc == 1 ]] || { echo 'Could not confirm fixture keys were absent from output and logs.' >&2; exit 1; }
}
call 10 root plan --exit-code --json
plan=$(python3 -IB -c '
import json, sys
r = json.load(sys.stdin)
assert r["complete"] and r["command"] == "plan" and r["exit_code"] == 10
assert any(row["id"] == "account/user-account:dev" and row["state"] == "pending" for row in r["resources"])
print(r["plan_id"])' <"$out")
[[ $plan =~ ^[0-9a-f]{64}$ ]]
check_keys_absent "$out"
dpkg-query -W -f='${binary:Package}\t${db:Status-Status}\n' | awk '$2 == "installed" {print $1}' | sort >"$work/installed-before"
sources() { find /etc/apt \( -path /etc/apt/sources.list -o -path '/etc/apt/sources.list.d/*' \) -type f -print0 | sort -z | xargs -0 -r sha256sum; }
sources >"$work/sources-before"
call 0 root apply --yes --expect-plan "$plan"
sources >"$work/sources-after"
cmp -s "$work/sources-before" "$work/sources-after"
[[ $(id -u dev) -ge 1000 && $(id -nG dev) == dev ]]
keyfile=/home/dev/.ssh/authorized_keys
[[ -f $keyfile && ! -L $keyfile && $(stat -c '%u:%g:%a' "$keyfile") == "$(id -u dev):$(id -g dev):600" ]]
# Field expressions are passed to awk inside the guest.
# shellcheck disable=SC2016
as_dev awk 'NF {print $1,$2}' "$keyfile" >"$work/seeded"
awk '{print $1,$2}' "$keys/plain.pub" >"$work/eligible"
cmp -s "$work/eligible" "$work/seeded"
shopt -s nullglob
logs=(/var/lib/outpost/logs/*)
((${#logs[@]} > 0))
check_keys_absent "$out" "${logs[@]}"
if [[ ${1:-} != agent-vps ]]; then
    python3 -IB "$guest/check-commands.py" "$work/installed-before"
fi
