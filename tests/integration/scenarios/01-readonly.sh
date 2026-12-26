#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"

[[ ! -e $config && ! -L $config ]]
before=$(snapshot)
for user in ituser root; do
    call 0 "$user" version
    [[ -s $out ]]
    call 0 "$user" init --print --developer dev
    call '0 1' "$user" doctor
    grep -Fq 'starbay-outpost init' "$out"
    call '0 1' "$user" doctor --json
    python3 -IB - "$out" <<'PY'
import json, sys
with open(sys.argv[1]) as stream:
    report = json.load(stream)
assert report["complete"] and len(report["findings"]) == 19
m = report["measurements"]
assert {"/", "/var", "/home", "/tmp"} == m["filesystems"].keys()
assert 0 <= m["swap_free_kib"] <= m["swap_total_kib"] and m["mem_available_kib"] >= 0
PY
    call 2 "$user" doctor --config "$config"
    for cmd in plan status; do call 2 "$user" "$cmd"; done
done
call 2 root apply --yes
if [[ $OUTPOST_IT_ARCH == arm64 ]]; then
    flags=()
    call 3 root doctor
    call 3 root init --developer dev
fi
[[ $(snapshot) == "$before" ]]
