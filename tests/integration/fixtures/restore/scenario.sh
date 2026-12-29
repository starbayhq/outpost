#!/usr/bin/env bash
# Restore a developer's checkpoint on a second disposable guest.
set -euo pipefail
# shellcheck source=/dev/null
source /mnt/guard
[[ $PWD == /fixture && $2 == /transfer && $(cat /etc/outpost-it-machine) == outpost-it-*-"$1" ]]
[[ $1 == backup || $1 == restore ]]
useradd -m -s /bin/bash dev
install -m 0755 outpost-checkpoint /usr/local/bin/
if [[ $1 == backup ]]; then
    install -d -m 0700 -o dev -g dev /transfer/checkpoint
fi
runuser -u dev -- bash -euo pipefail -s -- "$1" <<'CHECK'
cd /home/dev
transfer=/transfer/checkpoint
if [[ $1 == backup ]]; then
    mkdir source
    cd source
    git init -q
    echo original >tracked
    git add tracked
    git -c user.name=dev -c user.email=dev@example.com commit -qm 'test(workspace): seed a checkpoint'
    git rev-parse HEAD >"$transfer/head"
    echo staged >tracked
    git add tracked
    echo unstaged >tracked
    echo selected >new
    echo omitted >other
    /usr/local/bin/outpost-checkpoint save "$transfer/work.bundle" new >"$transfer/receipt"
else
    read -r label digest <"$transfer/receipt"
    [[ $label == SHA256 ]]
    /usr/local/bin/outpost-checkpoint restore "$transfer/work.bundle" "$digest" recovered
    cd recovered
    [[ $(git rev-parse HEAD) == "$(cat "$transfer/head")" && $(git rev-parse --abbrev-ref HEAD) == HEAD ]]
    git show HEAD:tracked | cmp - <(echo original)
    git show :tracked | cmp - <(echo staged)
    cmp tracked <(echo unstaged)
    cmp new <(echo selected)
    [[ $(git ls-files --others) == new && ! -e other ]]
fi
CHECK
