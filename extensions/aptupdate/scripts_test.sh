#!/bin/bash
# Run the update against fake systemd-run and apt-get commands.
set -euo pipefail
cd "${BASH_SOURCE[0]%/*}"
work=$(mktemp -d)
trap 'rm -r -- "$work"' EXIT
export work
systemd-run() {
    printf '%s\n' "$@" >"$work/unit"
    if [[ ${busy-} ]]; then return 1; fi
    while [[ $1 == --* ]]; do
        if [[ $1 == --setenv=* ]]; then export "${1#--setenv=}"; fi
        shift
    done
    "$@"
}
apt-get() {
    echo "$DEBIAN_FRONTEND $NEEDRESTART_MODE $*" >>"$work/apt"
    [[ " $* " != *" ${fail-none} "* ]]
}
export -f systemd-run apt-get
sed "s|/run/reboot-required|$work/reboot|" scripts/update >"$work/update"
update() { rm -f "$work/apt"; bash "$work/update" >"$work/out" 2>"$work/err"; }

update
grep -Fxq -- --unit=outpost-update-packages "$work/unit"
grep -Fxq -- --wait "$work/unit"
# Without --collect a failed unit keeps its name and blocks the next update.
grep -Fxq -- --collect "$work/unit"
[[ $(<"$work/apt") == "noninteractive l --error-on=any update
noninteractive l upgrade --with-new-pkgs --no-remove --assume-yes -o DPkg::Lock::Timeout=300 -o Dpkg::Options::=--force-confold" ]]
if grep -q reboot "$work/out"; then exit 1; fi
touch "$work/reboot"
update
grep -q reboot "$work/out"

# Stale lists stop the upgrade. A failed upgrade or a running unit is never reported as done.
if fail=update update; then exit 1; fi
[[ $(wc -l <"$work/apt") == 1 ]]
if fail=upgrade update; then exit 1; fi
if grep -q 'Packages updated' "$work/out"; then exit 1; fi
if busy=1 update; then exit 1; fi
[[ ! -e $work/apt ]]
grep -q 'still running' "$work/err"
