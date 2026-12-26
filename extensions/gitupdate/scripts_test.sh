#!/bin/bash
set -euo pipefail
cd "${BASH_SOURCE[0]%/*}"
HOME=$(mktemp -d)
trap 'rm -r -- "$HOME"' EXIT
unset "${!GIT_@}"
export HOME GIT_ALLOW_PROTOCOL=file GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
export GIT_AUTHOR_NAME=dev GIT_AUTHOR_EMAIL=dev@example.com GIT_COMMITTER_NAME=dev GIT_COMMITTER_EMAIL=dev@example.com
sed 's|# checkouts|app ../../upstream|' scripts/update >"$HOME/update"
cd "$HOME"
git init -qb main upstream
git -C upstream commit -q --allow-empty -m initial
git clone -q upstream projects/app
git -C projects/app remote set-url origin ../../upstream
git -C upstream commit -q --allow-empty -m next

touch projects/app/draft
[[ $(bash update) == SKIP* ]]
[[ $(git -C projects/app rev-parse HEAD) != "$(git -C upstream rev-parse HEAD)" ]]
rm projects/app/draft
[[ $(bash update) == UPDATED* ]]
[[ $(git -C projects/app rev-parse HEAD) == "$(git -C upstream rev-parse HEAD)" ]]

# FOLDER/NAME selects a checkout outside ~/projects and is reported in full.
sed 's|^app .*|&\nwork/app ../../upstream|' update >both
git clone -q upstream work/app
git -C work/app remote set-url origin ../../upstream
git -C upstream commit -q --allow-empty -m later
[[ $(bash both | awk '{print $1, $2}') == $'UPDATED app\nUPDATED work/app' ]]
for checkout in projects/app work/app; do
    [[ $(git -C "$checkout" rev-parse HEAD) == "$(git -C upstream rev-parse HEAD)" ]]
done

# A linked folder is refused without stopping the other checkouts.
mv work elsewhere
ln -s elsewhere work
[[ $(bash both | awk '{print $1, $2}') == $'CURRENT app\nFAIL work/app' ]]
