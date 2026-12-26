#!/bin/bash
# Only exported fakes and shell builtins are available to either child.
set -u
cd "${BASH_SOURCE[0]%/*}" || exit 1
export PATH=/dev/null
unset BASH_ENV
export OUTPOST_DEVELOPER=dev-alt

grep() {
    printf 'grep %s\n' "$*" >&3
    printf '%s\n' "$record"
    return "$lookup"
}
gnutest() {
    printf 'gnutest %s\n' "$*" >&3
    # -f also returns 1 for a directory or failed stat. The Go guard
    # must catch these before dispatching either script.
    [[ $fake_marker == file ]]
}
loginctl() {
    printf 'loginctl %s\n' "$*" >&3
    return "$linger"
}
systemctl() {
    printf 'systemctl %s\n' "$*" >&3
    if [[ $1 == list-units ]]; then
        printf '%s\n' "$row"
        if (( query )); then printf 'query failed\n' >&2; fi
        return "$query"
    fi
    return "$start"
}
export -f grep gnutest loginctl systemctl
export lookup=0 fake_marker=file linger=0 query=0 start=0
export record='dev-alt:x:1234:1234::/home/dev-alt:/bin/bash'
export row='user@1234.service loaded active running User Manager for UID 1234'

# fd 3 records every child command. Unexpected output also fails the comparison.
expect() {
    local actual code template
    template=$(<"scripts/$1")
    actual=$(/bin/bash -c "${template//@GNU@/gnu}" 3>&1 2>&1)
    code=$?
    if [[ $code != "$2" || $actual != "$3" ]]; then
        printf '%s exit %s (want %s)\n%s\nexpected\n%s\n' "$1" "$code" "$2" "$actual" "$3" >&2
        exit 1
    fi
}

account='grep ^dev-alt: /etc/passwd'
units='systemctl list-units --all --plain --no-legend --no-pager --full user@1234.service'
file='gnutest -f /var/lib/systemd/linger/dev-alt'
enable='loginctl --no-ask-password enable-linger 1234'
run='systemctl --no-ask-password start user@1234.service'
probe="$account
$units"
setup="$account
$file"

expect enable.check 0 "$probe
$file"
row='user@1234.service loaded reloading running' expect enable.check 0 "$probe
$file"
fake_marker=missing expect enable.check 1 "$probe
$file"
row='' expect enable.check 1 "$probe"
row='user@1234.service loaded inactive dead' expect enable.check 1 "$probe"
row='user@1234.service loaded failed failed' expect enable.check 1 "$probe"
row="$row
$row" expect enable.check 2 "$probe"
row='user@1234.service masked inactive dead' expect enable.check 2 "$probe"
row='user@1234.service loaded active' expect enable.check 2 "$probe"
row='user@1234.service loaded unknown dead' expect enable.check 2 "$probe"
row='user@0.service loaded active running' expect enable.check 2 "$probe"
query=1 expect enable.check 2 "$probe"
query=3 row='' expect enable.check 2 "$probe"
lookup=1 record='' expect enable.check 1 "$account"
lookup=2 record='' expect enable.check 2 "$account"
lookup=1 expect enable.check 2 "$account"
for script in enable.check enable; do
    OUTPOST_DEVELOPER='' expect "$script" 2 ''
    for bad in '' 'root:x:1000:1000::/root:/bin/bash' 'dev-alt:x:0:0::/root:/bin/bash' 'dev-alt:x:999:999::/:/bin/bash' \
               'dev-alt:x:invalid:1234::/home/dev-alt:/bin/bash' 'dev-alt:x:4294967295:0::/:/bin/bash'; do
        record="$bad" expect "$script" 2 "$account"
    done
done

lookup=1 record='' expect enable 1 "$account"
fake_marker=missing linger=1 expect enable 1 "$setup
$enable"
fake_marker=missing expect enable 0 "$setup
$enable
$run"
# A pre-seeded marker or a retry after a failed start needs only the start.
start=1 expect enable 1 "$setup
$run"
expect enable 0 "$setup
$run"
