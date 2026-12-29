#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"

dpkg-query -W -f='${binary:Package}\t${db:Status-Status}\n' | awk '$2 == "installed" {print $1}' | sort >"$work/installed-after"
for pkg in git curl ca-certificates jq unzip ripgrep fd-find fzf neovim gcc g++ make; do
    grep -Fxq -e "$pkg" -e "$pkg:$OUTPOST_IT_ARCH" "$work/installed-after"
done
comm -23 "$work/installed-before" "$work/installed-after" >"$work/removed"
[[ ! -s $work/removed ]]
[[ -L /usr/local/bin/fd && $(readlink /usr/local/bin/fd) == /usr/bin/fdfind ]]
while read -r launcher folder; do
    link=/usr/local/bin/$launcher
    if [[ $launcher == rex && ${1:-} == preserve-rex ]]; then
        [[ $(readlink "$link") == /usr/bin/false && ! -e /opt/outpost/$folder ]]
        continue
    fi
    dir=/opt/outpost/$folder
    [[ -L $link && $(stat -c '%u:%g' "$link") == 0:0 && -d $dir && ! -L $dir ]]
    real=$(realpath -e "$link")
    [[ $real == "$dir/"* && -f $real && -x $real && $(stat -c '%u:%g' "$real") == 0:0 ]]
    [[ -z $(find "$dir" ! -type l \( ! -uid 0 -o -perm /022 \) -print -quit) ]]
done <<'TOOLS'
mise mise-2026.12.6
tree-sitter tree-sitter-0.27.2
gh gh-2.106.1
rex rex-1.0.1
codex codex-0.175.0
TOOLS
if [[ ${1:-} != preserve-rex ]]; then
    as_dev /usr/local/bin/rex version | grep -Fx 'rex 1.0.1'
fi
as_dev python3 -IB - <<'PY'
import os, tomllib
from pathlib import Path
h = Path("/home/dev")
for p in ("projects", ".local/bin", ".config", ".config/mise/config.toml", ".codex/AGENTS.md", ".config/nvim/LICENSE"):
    assert (h/p).lstat().st_uid == os.getuid()
with (h/".config/mise/config.toml").open("rb") as f:
    assert tomllib.load(f)["tools"]["node"] == "26.15.0"
instructions = (h/".codex/AGENTS.md").read_text()
for phrase in ("only when the owner explicitly asks", "doctor --json", "outpost-job", "outpost-browser",
               "outpost-workspace", "outpost-desktop", "outpost-checkpoint",
               "status --exit-code", "run --help", "an explicit request and an authorized session"):
    assert phrase in instructions
PY
# Hash the seeded tree as its owner, using an unrelated temporary index and object store.
tree=$(as_dev bash -ceu '
    cd /home/dev/.config/nvim
    t=$(mktemp -d)
    trap '\''rm -rf -- "$t"'\'' EXIT
    export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
    git init -q --bare "$t"
    export GIT_DIR="$t" GIT_WORK_TREE="$PWD"
    git add --force --all -- .
    [[ $(git ls-files | wc -l) == 11 ]]
    git write-tree
')
[[ $tree == 40894316c01237389aab089ca65cd8ec1b27500b ]]
