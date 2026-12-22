#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"

call 0 ituser init --print --developer dev
cp -- "$out" "$work/starter"
call 0 root init --developer dev
cmp -s "$config" "$work/starter"
[[ $(stat -c '%u:%g:%a' "$config") == 0:0:644 ]]
python3 -IB - "$config" <<'PY'
import sys, tomllib
with open(sys.argv[1], "rb") as f:
    c = tomllib.load(f)
assert type(c["schema_version"]) is int and c["schema_version"] == 1
assert c["machine"]["developer"] == "dev" and c["machine"]["create_developer"] is True
assert all(type(value) is bool for section in ("shell", "agents", "baseline", "docker") for value in c[section].values())
assert c["shell"] == {"path_block": True} and c["agents"] == {"codex": True}
assert c["baseline"] == {"ssh": True, "firewall": True, "tuning": True, "tailscale": False} and c["docker"] == {"rootless": True}
PY
# Keep the M1 scenarios off the SSH, firewall and shared-kernel tuning paths.
sed -i -E 's/^(ssh|firewall|tuning) = true$/\1 = false/' "$config"
for switch in ssh firewall tuning; do grep -Fxq "$switch = false" "$config"; done
bad=/var/lib/outpost-it/invalid.toml
sed '/^\[agents\]$/a claude_code = true' "$config" >"$bad"
chmod 0644 "$bad"
before=$(snapshot)
call 0 root init
call 1 ituser doctor --config "$bad"
grep -Fqi 'claude_code' "$out"
grep -Eqi 'platform|systemd|dpkg' "$out"
for cmd in plan status; do call 2 root "$cmd" --config "$bad"; done
call 2 root apply --yes --config "$bad"
call 10 root plan --exit-code
call 10 root status --exit-code
[[ $(snapshot) == "$before" ]]
chmod 0600 "$bad"
before=$(snapshot)
call 2 ituser doctor --config "$bad"
[[ $(snapshot) == "$before" ]]
