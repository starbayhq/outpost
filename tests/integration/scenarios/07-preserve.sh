#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"

! getent passwd dev >/dev/null || exit 1
groupadd itteam
useradd -m -G itteam -s /bin/bash dev
uid=$(id -u dev)
[[ $uid -ge 1000 ]]
chmod 0700 /home/dev
install -d -m 0755 /etc/outpost
printf 'schema_version = 1\n[machine]\ndeveloper = "dev"\n[baseline]\ntuning = false\n' >"$config"
chmod 0644 "$config"
for tool in fd mise tree-sitter gh; do ln -sT /usr/bin/false "/usr/local/bin/$tool"; done
(set -C; printf 'foreign launcher\n' >/usr/local/bin/rex)
chmod 0755 /usr/local/bin/rex
as_dev bash -ceu '
    cd /home/dev
    mkdir -p .config/{mise,nvim} .ssh
    printf "user settings\n" >.config/mise/config.toml
    printf "user key fixture\n" >.ssh/authorized_keys
    chmod 0600 .config/mise/config.toml .ssh/authorized_keys
'
preserved=(/home/dev/.config/mise/config.toml /home/dev/.ssh/authorized_keys /home/dev/.bashrc
           /usr/local/bin/fd /usr/local/bin/rex /usr/local/bin/mise /usr/local/bin/tree-sitter /usr/local/bin/gh)
record() {
    stat -c '%d:%i %u:%g %a %y %z %N' "${preserved[@]}" /home/dev/.config/nvim
    sha256sum -- "${preserved[@]}"
    getent passwd dev
    id -G dev
}
record >"$work/preserved"
call 0 root plan
grep -Fiq 'present, not installed by Outpost' "$out"
call 0 root apply --yes
record >"$work/after-preserve"
cmp -s "$work/preserved" "$work/after-preserve"
[[ -d /home/dev/projects && -z $(as_dev ls -A /home/dev/.config/nvim) ]]
for path in /usr/local/bin/codex /opt/outpost/codex-* /home/dev/.codex/AGENTS.md; do
    [[ ! -e $path && ! -L $path ]]
done
