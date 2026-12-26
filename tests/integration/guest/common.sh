#!/usr/bin/env bash
# Shared by the lean scenarios, all invoked through the guest sentinel.
set -euo pipefail
guest=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
# shellcheck source=tests/integration/guest/guard.sh
source "$guest/guard.sh"
[[ $(id -u) == 0 && $(dpkg --print-architecture) == "$OUTPOST_IT_ARCH" ]]
work=/var/lib/outpost-it/private
install -d -m 0700 "$work"
out=$work/output
# Shared with the individual scenarios.
# shellcheck disable=SC2034
config=/etc/outpost/config.toml
cli=/usr/local/bin/starbay-outpost
if [[ $OUTPOST_IT_IMAGE == noble ]]; then cli=/var/lib/outpost-it/bin/starbay-outpost; fi
flags=()
if [[ $OUTPOST_IT_ARCH == arm64 ]]; then flags=(--allow-experimental-platform); fi
trap 'printf "Case %s stopped at line %s (exit %s).\n" "${0##*/}" "$LINENO" "$?" >&2' ERR
export NO_COLOR=1
unset SUDO_USER SUDO_UID SUDO_GID
as_dev() { runuser -u dev -- "$@"; }
call() {
    local allowed=$1 user=$2 command=$3 rc=0
    shift 3
    local invoke=()
    if [[ $user != root ]]; then invoke=(runuser -u "$user" --); fi
    "${invoke[@]}" "$cli" "$command" "${flags[@]}" "$@" >"$out" 2>&1 || rc=$?
    [[ " $allowed " == *" $rc "* ]] || {
        printf '%s as %s exited %s, expected %s.\n' "$command" "$user" "$rc" "$allowed" >&2
        return 1
    }
}
snapshot() {
    local digest
    # The final hash can still be printed when an earlier pipeline stage fails.
    digest=$(bash "$guest/snapshot.sh" "$@") && printf '%s\n' "$digest"
}
repeat_apply() {
    local log after
    call 0 root apply --yes
    log=$(sed -n 's/^Command log: //p' "$out")
    after=$(snapshot --repeat "$log") || { echo 'Cannot snapshot repeat apply.' >&2; return 1; }
    [[ $after == "$1" ]] || { echo 'Repeat apply changed the host snapshot.' >&2; return 1; }
}
