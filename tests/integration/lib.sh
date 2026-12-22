#!/usr/bin/env bash
# Host-side functions. The runner sets the cleanup trap before calling machine_create.
created_machine=
created_user=

guard_test_user() {
    [[ $1 != root && $1 =~ ^[a-z_][a-z0-9_-]{0,31}$ ]] || {
        echo "Expected a non-root test account name." >&2
        return 1
    }
}

guard_name() {
    [[ $1 =~ ^outpost-it-[a-z0-9][a-z0-9-]*$ ]] || {
        echo "Refusing a machine name outside the integration-test namespace." >&2
        return 1
    }
}

guard_created() {
    guard_name "$1" && [[ $1 == "$created_machine" ]] || {
        echo "This run did not create the requested test machine." >&2
        return 1
    }
}

machine_create() {
    local name=$1 arch=$2 image=$3 user=${4:-dev} existing
    local network=()
    if [[ ${5:-false} == true ]]; then network=(--isolate-network); fi
    guard_name "$name" || return 1
    guard_test_user "$user" || return 1
    [[ -z $created_machine && ( $arch == amd64 || $arch == arm64 ) &&
        ( $image == resolute || $image == noble ) ]] || return 1
    existing=$(orb list -q) || return 1
    if grep -Fxq -- "$name" <<<"$existing"; then
        echo "Refusing to reuse an existing machine." >&2
        return 1
    fi
    printf 'Creating isolated Ubuntu %s (%s) machine %s.\n' "$image" "$arch" "$name"
    guard_name "$name" || return 1
    orb create --isolated ${network[@]+"${network[@]}"} -a "$arch" -u "$user" "ubuntu:$image" "$name" || return 1
    created_machine=$name
    created_user=$user
    # Sole bootstrap exception: only a fresh Linux guest may acquire the sentinel.
    guard_created "$name" || return 1
    orb run -m "$name" -u root -w / /bin/sh -ceu '
        [ "$(uname -s)" = Linux ]
        [ ! -e /etc/outpost-it-machine ] && [ ! -L /etc/outpost-it-machine ] || exit 1
        set -C
        umask 022
        printf "%s\n" "$1" > /etc/outpost-it-machine
    ' sh "$name"
}

machine_exec() {
    local name=$1 user=$2
    shift 2
    [[ $user == root || $user == dev || $user == "$created_user" ]] || return 1
    guard_created "$name" || return 1
    orb run -m "$name" -u "$user" -w / /bin/sh -ceu '
        [ "$(uname -s)" = Linux ] && [ -f /etc/outpost-it-machine ] &&
            [ ! -L /etc/outpost-it-machine ] &&
            [ "$(cat /etc/outpost-it-machine)" = "$1" ] || {
                echo "The Linux test-machine sentinel is missing or incorrect." >&2
                exit 1
            }
        shift
        exec "$@"
    ' sh "$name" "$@"
}

# Arguments after the name are local source files followed by a guest destination.
machine_push() {
    local name=$1
    shift
    guard_created "$name" || return 1
    orb push -m "$name" "$@"
}

machine_delete() {
    guard_created "$1" || return 1
    orb delete -f "$1" || return 1
    printf 'Deleted %s.\n' "$1"
    created_machine=
    created_user=
}

list_remaining() {
    local names
    names=$(orb list -q) || return 1
    echo "Remaining integration machines:"
    awk '/^outpost-it-/ {print; count++} END {if (!count) print "(none)"}' <<<"$names"
}
