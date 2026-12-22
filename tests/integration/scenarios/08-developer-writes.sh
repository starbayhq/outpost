#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"

# Isolate new home writes from package setup. The fresh case uses unrestricted root.
as_dev rmdir /home/dev/projects
as_dev mv /home/dev/.config/mise/config.toml /home/dev/.config/mise/fixture-original
as_dev mkdir -p /home/dev/.codex
as_dev bash -ceu 'printf "existing developer instructions\n" > /home/dev/.codex/AGENTS.md'
ln -sT /usr/bin/false /usr/local/bin/codex
printf '\n[shell]\npath_block = true\n[agents]\ncodex = true\n' >>"$config"
grep -Fxq 'tuning = false' "$config"
cp /home/dev/.bashrc "$work/original-bashrc"
stamp=$(stat -c '%d:%i %u:%g %a %y %z' /home/dev/.codex/AGENTS.md)
# Preserve metadata traversal for root preflight. Only the developer can create a name here.
as_dev chmod 0711 /home/dev /home/dev/.config /home/dev/.config/mise
restricted=(setpriv '--bounding-set=-dac_override,-dac_read_search')
"${restricted[@]}" test -x /home/dev
if "${restricted[@]}" test -w /home/dev; then echo 'Root could write to the fixture home.' >&2; exit 1; fi
as_dev test -w /home/dev
call 0 root plan
grep -Fq '.bashrc' "$out"
grep -Eq '(^|[^0-9])0600([^0-9]|$)' "$out"
"${restricted[@]}" "$cli" apply --yes "${flags[@]}" >"$out" 2>&1
uid=$(id -u dev) gid=$(id -g dev)
for path in projects .config/mise/config.toml .bashrc; do
    [[ $(stat -c '%u:%g' "/home/dev/$path") == "$uid:$gid" ]]
done
[[ $(stat -c %a /home/dev/.bashrc) == 600 && -d /home/dev/projects ]]
tail -c "$(stat -c %s "$work/original-bashrc")" /home/dev/.bashrc | cmp -s - "$work/original-bashrc"
[[ $stamp == "$(stat -c '%d:%i %u:%g %a %y %z' /home/dev/.codex/AGENTS.md)" ]]
[[ $(as_dev cat /home/dev/.codex/AGENTS.md) == 'existing developer instructions' ]]
# A linked startup file calls for manual setup on an otherwise converged machine.
as_dev mv -- /home/dev/.bashrc /home/dev/fixture-bashrc
as_dev ln -s -- fixture-bashrc /home/dev/.bashrc
before=$(snapshot --repeat)
for cmd in plan status; do
    call 0 root "$cmd" --exit-code
    grep -Fq '# >>> outpost PATH >>>' "$out"
    grep -Fq '# <<< outpost PATH <<<' "$out"
done
repeat_apply "$before"
# A writable-to-root-only destination distinguishes an actual developer write from a final chown.
as_dev mv /home/dev/.config/mise/config.toml /home/dev/.config/mise/fixture-seeded
chown root:root /home/dev/.config/mise
chmod 0755 /home/dev/.config/mise
if as_dev test -w /home/dev/.config/mise; then exit 1; fi
call 1 root apply --yes
[[ ! -e /home/dev/.config/mise/config.toml && ! -L /home/dev/.config/mise/config.toml ]]
