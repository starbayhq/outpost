#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"

grep -Fxq 'tuning = false' "$config"
before=$(snapshot --repeat)
call 0 root plan --exit-code
call 0 root status --exit-code
repeat_apply "$before"
# The developer withdrew the only seeded file. Root still has an eligible public key.
as_dev rm -- /home/dev/.ssh/authorized_keys
call 0 root apply --yes
[[ ! -e /home/dev/.ssh/authorized_keys && ! -L /home/dev/.ssh/authorized_keys ]]
# The public guidance identifies where to add the key manually.
grep -Fq 'authorized_keys' "$out"
