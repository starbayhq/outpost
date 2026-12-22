#!/usr/bin/env bash
# Sourced before any guest script reads test inputs or changes the machine.
if [[ $(uname -s) != Linux || ! -f /etc/outpost-it-machine || -L /etc/outpost-it-machine ]]; then
    echo "This script requires a disposable Linux machine with the integration-test sentinel." >&2
    exit 1
fi
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
if [[ ! $(cat /etc/outpost-it-machine) =~ ^outpost-it-[a-z0-9][a-z0-9-]*$ ||
    $(stat -c %u /etc/outpost-it-machine) != 0 ]] ||
    ! marker_mode=$(stat -c %a /etc/outpost-it-machine) || (( 8#$marker_mode & 022 )); then
    echo "The guest sentinel has an invalid name, owner or write permissions." >&2
    exit 1
fi
