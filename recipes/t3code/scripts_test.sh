#!/bin/bash
set -euo pipefail
cd "${BASH_SOURCE[0]%/*}"
HOME=$(mktemp -d)
trap 'rm -rf -- "$HOME"' EXIT
export HOME PATH="$HOME/mock:/usr/bin:/bin"
mkdir -p "$HOME/mock" "$HOME/fixture"
cat > "$HOME/fixture/t3" <<'CLI'
#!/bin/bash
set -eu
case $1 in
    --version) echo "t3 v0.1.16" ;;
    install)
        [[ ! -e $HOME/fail ]]
        launcher=$HOME/.local/bin/t3
        printf '#!/bin/sh\nexec '\''%s'\'' "$@"\n' "$0" > "$launcher"
        chmod +x "$launcher" ;;
    *) exit 2 ;;
esac
CLI
chmod +x "$HOME/fixture/t3"
tar -czf "$HOME/archive" -C "$HOME" fixture
printf '#!/bin/bash\ncp "%s/archive" archive\n' "$HOME" > "$HOME/mock/curl"
printf '#!/bin/bash\necho 1000\n' > "$HOME/mock/id"
printf '#!/bin/bash\necho x86_64\n' > "$HOME/mock/uname"
chmod +x "$HOME"/mock/*
check() {
    local result=0
    bash scripts/cli.check || result=$?
    [[ $result == "$1" ]]
}
check 1
if bash scripts/cli; then exit 1; fi
check 1
sed "s/^sha=.*/sha=$(sha256sum < "$HOME/archive" | cut -d' ' -f1)/" scripts/cli > "$HOME/setup"
touch "$HOME/fail"
if bash "$HOME/setup"; then exit 1; fi
check 1
rm "$HOME/fail"
touch "$HOME/.t3/runtime/versions/0.1.16/foreign"
if bash "$HOME/setup" 2>/dev/null; then exit 1; fi
rm "$HOME/.t3/runtime/versions/0.1.16/foreign"
bash "$HOME/setup"
check 0
launcher=$HOME/.local/bin/t3
printf 'exit 0\n' >> "$launcher"
check 2
printf 'touch "%s/executed"\n' "$HOME" > "$launcher"
check 2
if bash "$HOME/setup" 2>/dev/null; then exit 1; fi
[[ ! -e $HOME/executed && $(cat "$launcher") == "touch \"$HOME/executed\"" ]]
rm "$launcher"
ln -s missing "$launcher"
check 2
