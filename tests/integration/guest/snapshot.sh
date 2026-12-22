#!/usr/bin/env bash
# Report one digest. Raw home contents, key hashes and socket addresses stay in the fixture.
set -euo pipefail
# shellcheck source=tests/integration/guest/guard.sh
source "$(dirname -- "$0")/guard.sh"
[[ $(id -u) == 0 ]]
roots=(/etc /opt /usr/local /home/dev /root/.ssh /var/lib/apt/lists /var/cache/apt /var/lib/outpost)
case ${1:-} in ''|--repeat) ;; *) exit 2 ;; esac
skip=()
logs=/var/lib/outpost/logs
if [[ ${1:-} == --repeat ]]; then
    # Traverse the directory, omitting only its volatile metadata and the new apply log.
    [[ -d $logs && ! -L $logs ]]
    skip=(-path "$logs" -o)
    if (( $# == 2 )); then
        [[ $2 =~ ^$logs/apply-[0-9]{8}T[0-9]{6}Z-[A-Z2-7]{26}\.log$ ]]
        [[ -f $2 && ! -L $2 && $(stat -c '%u:%g:%a:%h' "$2") == 0:0:640:1 ]]
        skip+=(-path "$2" -o)
    fi
fi
{
    if [[ ${1:-} == --repeat ]]; then stat -c '%d:%i %u:%g %a %h' "$logs"; fi
    dpkg-query -W -f='${binary:Package}\t${Version}\t${db:Status-Abbrev}\n' | sort
    systemctl list-unit-files --no-legend --no-pager | sort
    ss -H -tuln | sort
    for path in "${roots[@]}"; do
        if [[ -e $path || -L $path ]]; then
            find "$path" "${skip[@]}" -printf '%p\t%y\t%m\t%U:%G\t%i\t%n\t%s\t%T@\t%C@\t%l\0' | sort -z
            find "$path" "${skip[@]}" -type f -print0 | sort -z | xargs -0 -r sha256sum --
        else
            printf 'absent %s\n' "$path"
        fi
    done
} | sha256sum | cut -d' ' -f1
