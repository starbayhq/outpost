#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"

call 0 root init --developer dev
sed -i -E 's/^(ssh|firewall|tuning) = true$/\1 = false/' "$config"
grep -Fxq 'tuning = false' "$config"
install -d -m 0755 /var/lib/outpost
install -m 0600 /dev/null /var/lib/outpost/lock
inode=$(stat -c '%d:%i' /var/lib/outpost/lock)
exec 9<>/var/lib/outpost/lock
flock -n 9
rc=0
timeout 10 "$cli" apply --yes "${flags[@]}" 9>&- >"$out" 2>&1 || rc=$?
[[ $rc == 4 && $(stat -c '%d:%i' /var/lib/outpost/lock) == "$inode" ]]
flock -u 9
exec 9>&-
# Missing developer, explicit refusal to create. A retry after unlock must reach that conflict.
! getent passwd dev >/dev/null || exit 1
printf 'schema_version = 1\n[machine]\ndeveloper = "dev"\ncreate_developer = false\n[baseline]\ntuning = false\n' >"$config"
call 1 root apply --yes
grep -Fq 'dev' "$out"
! getent passwd dev >/dev/null || exit 1
[[ ! -e /home/dev && $(stat -c '%d:%i' /var/lib/outpost/lock) == "$inode" ]]
