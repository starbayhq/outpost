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
