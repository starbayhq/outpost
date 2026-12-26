# shellcheck shell=bash
# shellcheck disable=SC2154
# Appended only to developer actions. Never run the CLI during inspection.
cli=$HOME/.local/bin/t3
verify_unit
"$cli" status --json | jq -se 'length == 1 and
    (.[0] | .lan.enabled == false and .connect.enabled == false and .service.installed == false)' >/dev/null || {
    echo 'Review existing T3 Code access and service settings.' >&2
    exit 1
}

wait_ready() {
    local i
    for ((i=0; i<30; i++)); do
        unit_state
        if loaded && ready; then return 0; fi
        sleep 1
    done
    echo 'T3 Code did not become ready on 127.0.0.1:3773.' >&2
    return 1
}

setup() {
    local listeners
    listeners=$(ss -H -ltn 'sport = :3773')
    unit_state
    if [[ -n $listeners ]] || active; then
        if ! loaded || ! ready; then
            echo 'Check the existing T3 Code service and port 3773.' >&2
            exit 1
        fi
    fi
    systemctl --user daemon-reload
    unit_state
    loaded || { echo 'Review the T3 Code unit path and drop-ins.' >&2; exit 1; }
    systemctl --user enable --now "$unit"
    wait_ready
}

update() {
    local version running
    unit_state
    if ! loaded || ! ready; then
        echo 'Verify the T3 Code user service before updating.' >&2
        exit 1
    fi
    "$cli" --version
    "$cli" update --channel stable
    version=$("$cli" --version)
    verify_unit
    unit_state
    loaded || exit 1
    running=$(jq -er '.serverVersion | strings | select(length > 0)' "$runtime")
    if [[ $version != "t3 v$running" ]]; then
        systemctl --user restart "$unit"
        wait_ready
        running=$(jq -er .serverVersion "$runtime")
    else
        ready || exit 1
    fi
    [[ $version == "t3 v$running" ]]
    echo "$version ready on 127.0.0.1:3773"
}
