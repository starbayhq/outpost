#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"

[[ $OUTPOST_IT_IMAGE == noble && ! -e $config && ! -L $config ]]
# Even an explicit experimental opt-in cannot admit an older Ubuntu release.
flags=(--allow-experimental-platform)
before=$(snapshot)
call 0 ituser version
for cmd in doctor plan status init; do call 3 root "$cmd"; done
call 3 root apply --yes
[[ $(snapshot) == "$before" ]]
