#!/bin/bash
# Execute only fixture programs, with a private HOME, PATH and install tree.
set -euo pipefail
export PATH=/usr/bin:/bin
cd "${BASH_SOURCE[0]%/*}"
tmp=$(mktemp -d "$PWD/.test.XXXXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
home="$tmp/home/dev-alt"
data="$home/.local/share/mise"
tool="$data/installs/github-discourse-dv"
pending="$tool/.outpost-dv.pending"
shim="$data/shims/dv"
config="$home/.config/mise"
pin="$config/conf.d/dv.toml"
mise="$tmp/usr/local/bin/mise"
target="$tmp/opt/outpost/mise-2026.12.6/mise"
version=1.0.116
exe="$tool/$version/dv"
amd=b9825e6792ad90bda5573076581a6b39de658dac6dabd247530683a89546169e
arm=ab4db24c163f217f890af046fc415cba56687c448c358a42d30fb04afff69bd4

mkdir -p "$home" "${target%/*}" "${mise%/*}"
# Replace the transport, including the import, before running the operation.
cat > "$tmp/feed" <<'FEED'
class HTTPSConnection:
    def __init__(self, host, timeout):
        assert host == "api.github.com" and timeout == 30

    def request(self, method, path, headers):
        assert (method, path) == ("GET", "/repos/discourse/dv/releases/latest")
        assert headers == {"User-Agent": "starbay-outpost"}
        with (Path(os.environ["FIXTURE"]) / "calls").open("a") as log:
            print("latest", file=log)

    def getresponse(self):
        self.status = 302 if os.environ["FAIL"] == "redirect" else 200
        return self

    def read(self, limit):
        assert limit == (2 << 20) + 1
        fail, version, arch = map(os.environ.get, ("FAIL", "VERSION", "ARCH"))
        name = f"dv_{version}_linux_{arch}.tar.gz"
        asset = dict(name=name, state="uploaded", digest="sha256:" + os.environ["SHA"],
                     browser_download_url=f"https://github.com/discourse/dv/releases/download/v{version}/{name}")
        release = dict(tag_name="v" + version, draft=False, prerelease=False, assets=[asset])
        if fail == "oversized": return b" " * limit
        if fail == "invalid": return b"{"
        if fail == "tag": release["tag_name"] = version
        if fail in ("draft", "prerelease"): release[fail] = True
        if fail == "flags": del release["draft"]
        if fail == "duplicate": release["assets"].append(asset)
        if fail == "platform": asset["name"] = name.replace(arch, "other")
        if fail == "state": asset["state"] = "new"
        if fail == "url": asset["browser_download_url"] += "?other"
        if fail == "digest": del asset["digest"]
        if fail == "algorithm": asset["digest"] = "sha512:" + os.environ["SHA"]
        return json.dumps(release).encode()

    def close(self):
        pass
FEED

for script in dv dv.check update-dv; do
    sources=(scripts/common.py)
    if [[ $script != dv.check ]]; then sources+=(scripts/action.py); fi
    # Use only fixture paths and verifier bytes. Simulate an abrupt stop
    # immediately after a successful rename, without Python cleanup.
    sed -e 's@Path("/usr/local/bin/mise")@Path(os.environ["FIXTURE"]) / "usr/local/bin/mise"@' \
        -e 's@str(MISE.readlink())@str(MISE.readlink())[len(os.environ["FIXTURE"]):]@' \
        -e 's@MISE_DIGESTS\[arch\]@os.environ["EXPECTED_MISE"]@' \
        -e '/if rename(-100/i\    if os.environ["FAIL"] == "occupy" and target == PIN: target.write_bytes(b"occupied")' \
        -e '/raise OSError(ctypes.get_errno()/a\    if os.environ["STOP"] == target.name: os._exit(137)' \
        -e 's@os.uname().machine@os.environ["MACHINE"]@' \
        -e "/^from http.client import HTTPSConnection$/r $tmp/feed" \
        -e '/^from http.client import HTTPSConnection$/d' \
        -e '/os.replace(candidate, PIN)/i\        if os.environ["STOP"] == "before": os._exit(137)' \
        -e '/os.replace(candidate, PIN)/a\        if os.environ["STOP"] == "after": os._exit(137)' \
        "${sources[@]}" "scripts/$script" > "$tmp/$script"
    if grep -q 'http.client' "$tmp/$script"; then exit 1; fi
    grep -Fxq 'MISE = Path(os.environ["FIXTURE"]) / "usr/local/bin/mise"' "$tmp/$script"
    chmod 700 "$tmp/$script"
done

cat > "$tmp/binary" <<'BINARY'
#!/bin/bash
set -eu
[[ $# == 1 && $1 == version && $DV_SKIP_UPDATE_CHECK == 1 && $USER == dev-alt ]]
[[ $0 == */installs/github-discourse-dv/*/dv ]]
printf 'version %s\n' "$0" >> "$FIXTURE/calls"
printf 'diagnostic\n' >&2
dir=${0%/*}
VERSION=${dir##*/}
case $FAIL in
    bad-version) if [[ $VERSION == 1.0.117 ]]; then VERSION=1.0.116; fi ;;
    child) exit 1 ;;
    extra) printf 'unexpected line\n' ;;
    wrong) VERSION=${VERSION}0 ;;
esac
printf 'dv version %s (commit: a1b2c3d, built: 2026-01-01T00:00:00Z)\n' "$VERSION"
BINARY
cat > "$target" <<'FAKE'
#!/bin/bash
set -eu
printf 'mise %s\n' "$*" >> "$FIXTURE/calls"
printf 'diagnostic\n' >&2
[[ $PWD == "$HOME" && $USER == dev-alt && $MISE_AUTO_INSTALL == 0 && $MISE_NO_HOOKS == 1 && $MISE_SELF_UPDATE_AUTO == 0 ]]
if [[ $1 != --no-config ]]; then
    live=$PIN
    if [[ -n ${XDG_CONFIG_HOME:-} ]]; then
        PIN="$XDG_CONFIG_HOME/mise/conf.d/dv.toml"
        [[ $PIN != "$live" && $MISE_OFFLINE == 1 ]]
        for fragment in "$HOME/.config/mise/config.toml" "$HOME/.config/mise/conf.d/"*.toml; do
            if [[ -f $fragment && $fragment != "$live" ]]; then
                cmp "$fragment" "$XDG_CONFIG_HOME/${fragment#"$HOME/.config/"}"
            fi
        done
        grep -Fxq "version = \"$VERSION\"" "$PIN"
        if grep -Fxq "version = \"$VERSION\"" "$live"; then exit 1; fi
        printf 'candidate %s\n' "$1" >> "$FIXTURE/calls"
        if [[ $FAIL == candidate-query ]]; then exit 1; fi
        if [[ $FAIL == candidate-source ]]; then FAIL=override; fi
        if [[ $FAIL == candidate-which ]]; then FAIL=which; fi
        if [[ $1 == which ]]; then
            case $FAIL in
                shadow) touch "$HOME/.local/bin/dv" ;;
                replace) cp "$live" "$live.new"; mv "$live.new" "$live" ;;
                edit) printf 'foreign\n' > "$live" ;;
                staged-edit) printf 'foreign\n' > "$PIN" ;;
                change) printf 'foreign\n' > "$HOME/.local/share/mise/installs/github-discourse-dv/$VERSION/dv" ;;
            esac
        fi
    fi
    VERSION=$(sed -n 's/^version = "\(.*\)"$/\1/p' "$PIN")
fi
case "$1" in
    --no-config)
        [[ $HOME == "$FIXTURE/home/dev-alt/.local/share/mise/"* && $MISE_DATA_DIR == "$HOME/.local/share/mise" ]]
        [[ $# == 3 && $2 == install && $3 == "github:discourse/dv[asset_pattern=dv_${VERSION}_linux_${ARCH}.tar.gz,checksum=sha256:$SHA]@$VERSION" ]]
        dir="$MISE_DATA_DIR/installs/github-discourse-dv"
        mkdir -p "$dir/$VERSION"
        [[ $FAIL != checksum ]] || exit 1
        cp "$FIXTURE/binary" "$dir/$VERSION/dv"
        if [[ $VERSION == 1.0.117 ]]; then printf '# new binary\n' >> "$dir/$VERSION/dv"; fi
        touch "$dir/.mise.backend.toml" "$dir/$VERSION/LICENSE" "$dir/$VERSION/README.md"
        if [[ $FAIL == race ]]; then printf 'foreign\n' > "$PIN"; fi
        if [[ $FAIL == incomplete ]]; then rm "$dir/$VERSION/dv"; fi
        ;;
    ls)
        [[ $* == 'ls --current --json github:discourse/dv' && $MISE_OFFLINE == 1 && -f $PIN ]]
        [[ $FAIL != query ]] || exit 1
        if [[ $FAIL == override ]]; then PIN="$HOME/.mise.toml"; fi
        printf '[{"source":{"path":"%s"},"version":"%s","requested_version":"%s","active":true}]\n' "$PIN" "$VERSION" "$VERSION"
        ;;
    which)
        [[ $* == 'which dv' && $HOME == "$FIXTURE/home/dev-alt" && $MISE_OFFLINE == 1 ]]
        if [[ $FAIL == which ]]; then printf '%s/.local/bin/dv\n' "$HOME"; exit; fi
        printf '%s/.local/share/mise/installs/github-discourse-dv/%s/dv\n' "$HOME" "$VERSION"
        ;;
    *) exit 4 ;;
esac
FAKE
chmod 700 "$tmp/binary" "$target"
expected_mise=$(sha256sum "$target")
other="$tmp/opt/outpost/mise-2026.12.5/mise"
mkdir -p "${other%/*}"
cp "$target" "$other"

snapshot() {
    (cd "$home" && find . -printf '%p %y %l %m %U %G %s %T@ %C@ %i %n\n' -type f -exec sha256sum {} +)
}

expect() {
    local before code=0
    : > "$tmp/calls"
    if [[ $1 == dv.check ]]; then before=$(snapshot); fi
    (cd "$home" && /usr/bin/env -i HOME="$home" USER=dev-alt XDG_RUNTIME_DIR="$tmp/run/user/1234" \
        PATH="$home/.local/bin:$data/shims:${mise%/*}:/usr/bin:/bin" LANG=C.UTF-8 LC_ALL=C.UTF-8 \
        FIXTURE="$tmp" PIN="$pin" VERSION="$version" MACHINE="${machine:-x86_64}" ARCH="${arch:-amd64}" \
        EXPECTED_MISE="${expected_mise%% *}" STOP="${stop:-}" \
        SHA="${sha:-$amd}" FAIL="${fail:-}" "$tmp/$1" </dev/null) >"$tmp/out" 2>"$tmp/err" || code=$?
    if [[ $code != "$2" || -s $tmp/out ]] || { [[ $1 == dv.check ]] &&
        { [[ -s $tmp/err || $(snapshot) != "$before" ]] || grep -q '^mise ' "$tmp/calls"; }; }; then
        printf '%s line %s got %s, expected %s\n' "$1" "${BASH_LINENO[0]}" "$code" "$2" >&2
        cat "$tmp/err" "$tmp/calls" >&2
        exit 1
    fi
}

# Workbench can supply a missing launcher and seed. Never substitute a foreign one.
expect dv.check 1
touch "$mise"
expect dv.check 2
rm "$mise"
ln -s "$other" "$mise"
expect dv.check 2
expect dv 1
[[ ! -s $tmp/calls ]]
rm "$mise"
ln -s "$target" "$mise"
expected_mise=wrong expect dv.check 2
expected_mise=wrong expect dv 1
[[ ! -s $tmp/calls ]]
mkdir -p "$config/conf.d" "$home/.local/bin"
printf '[tools]\nnode = "26.15.0"\n' > "$config/config.toml"
go="$config/conf.d/go.toml"
lazy="$config/conf.d/lazygit.toml"
printf '[tools]\ngo = "1.27.5"\n' > "$go"
printf '[tools]\nlazygit = "0.60.0"\n' > "$lazy"
pins() { stat -c '%i %y %a' "$go" "$lazy"; sha256sum "$go" "$lazy"; }
saved=$(pins)
expect dv.check 1
mkdir -p "$tool"
expect dv.check 2
expect dv 1
rmdir "$tool"
fragment="$config/conf.d/other.toml"
for bad in '"dv" = "1.2.3"' '"github:discourse/dv" = "1.2.3"' 'go = "1.2.3"' 'golang = "1.2.3"' \
           'node = "1.2.3"' 'bad = "latest"' 'bad = "1.2.3' $'ok = "1.2.3"\n[hooks]\nenter = "false"'; do
    printf '[tools]\n%s\n' "$bad" > "$fragment"
    expect dv.check 2
    expect dv 1
    [[ ! -s $tmp/calls ]]
done
rm "$fragment"
ln -s "$go" "$fragment"
expect dv.check 2
rm "$fragment"
ln "$go" "$tmp/hard"
expect dv.check 2
rm "$tmp/hard"
touch "$home/.mise.toml"
expect dv.check 2
rm "$home/.mise.toml"
fail=checksum expect dv 1
[[ ! -e $pin && ! -e $exe ]]
fail=incomplete expect dv 1
[[ ! -e $pin && ! -e $exe ]]
fail=wrong expect dv 1
[[ ! -e $pin && ! -e $exe ]]
fail=race expect dv 1
[[ $(cat "$pin") == foreign ]]
expect dv.check 2
rm "$pin"
fail=occupy expect dv 1
[[ $(cat "$pin") == occupied && ! -e $exe ]]
rm "$pin"
stop=dv.toml expect dv 137
[[ -f $pin && $(stat -c %h "$pin") == 1 && ! -e $exe ]]
original=$(stat -c '%i %y' "$pin")
expect dv.check 1
stop=LICENSE expect dv 137
[[ -f $pending && ! -e $exe ]]
expect dv.check 1
stop=dv expect dv 137
[[ -f $pending && -x $exe && ! -e $shim ]]
expect dv.check 1
fail=override expect dv 1
expect dv.check 1
expect dv 0
[[ ! -e $pending && $(pins) == "$saved" ]]
[[ $(stat -c '%i %y' "$pin") == "$original" && -x $exe && -L $shim ]]
grep -Fxq "checksum = \"sha256:$amd\"" "$pin"

# Neither cold nor stale update/tracking state can cause a mise or shim dispatch.
expect dv.check 0
[[ $(cat "$tmp/calls") == "version $exe" ]]
ln -sfn "$other" "$mise"
expect dv.check 0
[[ $(cat "$tmp/calls") == "version $exe" ]]
ln -sfn "$target" "$mise"
printf '[tools]\n"rust" = "1.90.0"\n' > "$fragment"
expect dv.check 0
grep -Fxq '"rust" = "1.90.0"' "$fragment"
mkdir -p "$home/.local/state/mise/tracked-configs" "$home/.cache/mise" "$home/.config/dv"
touch -t 200001010000 "$home/.local/state/mise/tracked-configs/stale" "$home/.config/dv/update-state.json"
expect dv.check 0
for fail in wrong extra child; do expect dv.check 2; done
unset fail
chmod 600 "$exe"
expect dv.check 2
chmod 700 "$exe"
ln "$exe" "$tmp/hard"
expect dv.check 2
rm "$tmp/hard"
mv "$exe" "$tmp/old"
printf '#!/bin/bash\nexit 0\n' > "$exe"
chmod 700 "$exe"
expect dv.check 2
expect dv 1
[[ ! -s $tmp/calls ]]
rm "$exe"
ln -s "$tmp/old" "$exe"
expect dv.check 2
rm "$exe"
expect dv.check 1
stop=dv expect dv 137
[[ -L $shim && -x $exe && -f $pending && $(stat -c %h "$exe") == 1 ]]
expect dv.check 1
ln "$pending" "$tmp/hard"
expect dv.check 2
expect dv 1
rm "$tmp/hard"
mv "$pending" "$tmp/retry"
printf 'foreign\n' > "$pending"
expect dv.check 2
expect dv 1
[[ $(cat "$pending") == foreign ]]
mv "$tmp/retry" "$pending"
for fail in query which; do
    expect dv 1
    expect dv.check 1
    [[ -f $pending && -x $exe ]]
done
unset fail
expect dv 0
grep -Fxq 'mise which dv' "$tmp/calls"
if grep -q ' install ' "$tmp/calls"; then exit 1; fi
[[ ! -e $pending && $(pins) == "$saved" ]]
expect dv.check 0
rm "$shim"
expect dv.check 1
expect dv 0
if grep -q ' install ' "$tmp/calls"; then exit 1; fi
ln -s "$exe" "$home/.local/bin/dv"
expect dv.check 2
expect dv 1
rm "$home/.local/bin/dv" "$shim"
ln -s "$exe" "$shim"
expect dv.check 2
rm "$shim"
ln -s "$mise" "$shim"

for path in "$pin" "$config/conf.d" "$config" "$home/.config" "$data" "$tool" "$tool/$version" "$data/shims"; do
    mv "$path" "$tmp/save"
    ln -s "$tmp/save" "$path"
    expect dv.check 2
    expect dv 1
    rm "$path"
    mv "$tmp/save" "$path"
done
ln "$pin" "$tmp/hard"
expect dv.check 2
rm "$tmp/hard"
cp "$pin" "$tmp/good"
# The literal substitution must stay inert in both programs.
# shellcheck disable=SC2016
for change in 's/1.0.116/latest/g' 's/amd64/arm64/g' 's/1.0.116/0.0.1/g' "s/$amd/$arm/" 's/1.0.116/$(touch PWN)/g'; do
    sed "$change" "$tmp/good" > "$pin"
    expect dv.check 2
    expect dv 1
    [[ ! -e $home/PWN && ! -s $tmp/calls ]]
done
cp "$tmp/good" "$pin"
printf '\0' >> "$pin"
expect dv.check 2

# A later canonical pin selects its own verified asset even on a repair.
version=1.0.999
sha=$(printf 'a%.0s' {1..64})
sed -e "s/1.0.116/$version/g" -e "s/$amd/$sha/" "$tmp/good" > "$pin"
original=$(stat -c '%i %y' "$pin")
expect dv.check 1
expect dv 0
expect dv.check 0
[[ $(stat -c '%i %y' "$pin") == "$original" && -x $exe && -x $tool/$version/dv ]]

mv "$home" "$tmp/first"
mkdir "$home"
version=1.0.116
machine=aarch64 arch=arm64 sha=$arm
expect dv 0
grep -Fxq "checksum = \"sha256:$arm\"" "$pin"
expect dv.check 0

# A new release for arm64. A stop after the rename leaves the complete new
# selection and the previous executable. Retry checks the pin without installing.
version=1.0.117
sha=$(printf 'b%.0s' {1..64})
stop=after expect update-dv 137
grep -Fxq "asset_pattern = \"dv_${version}_linux_arm64.tar.gz\"" "$pin"
grep -Fxq "checksum = \"sha256:$sha\"" "$pin"
expect dv.check 0
[[ $(cat "$tmp/calls") == "version $tool/$version/dv" && -x $exe ]]
before=$(snapshot)
expect update-dv 0
[[ $(snapshot) == "$before" ]]
if grep -q ' install ' "$tmp/calls"; then exit 1; fi

# Back to the original amd64 installation, including the other tools' pins.
mv "$home" "$tmp/arm"
mv "$tmp/first" "$home"
cp "$tmp/good" "$pin"
unset machine arch
next="$tool/$version"
no_download() {
    expect update-dv 1
    if grep -Eq '^(latest|mise .* install )' "$tmp/calls"; then exit 1; fi
}
expect dv.check 0
mv "$tool/.mise.backend.toml" "$tmp/no-backend"
expect dv.check 2
no_download
mv "$tmp/no-backend" "$tool/.mise.backend.toml"
ln -sfn "$other" "$mise"
no_download
if grep -q '^mise ' "$tmp/calls"; then exit 1; fi
ln -sfn "$target" "$mise"
expected_mise=wrong no_download
if grep -q '^mise ' "$tmp/calls"; then exit 1; fi
for fail in query override which wrong; do no_download; done
unset fail
cp "$pin" "$pending"
no_download
rm "$pending"
mv "$exe" "$tmp/missing"
no_download
mv "$tmp/missing" "$exe"
mv "$shim" "$tmp/missing"
no_download
mv "$tmp/missing" "$shim"
ln -s "$exe" "$home/.local/bin/dv"
no_download
rm "$home/.local/bin/dv"
printf '[hooks]\nenter = "false"\n' > "$fragment"
no_download
rm "$fragment"
ln "$pin" "$tmp/hard"
no_download
rm "$tmp/hard"
mv "$pin" "$tmp/missing"
no_download
mv "$tmp/missing" "$pin"

# Only one fixed lookup. Reject conflicting, ambiguous or unverified releases.
bad_release() {
    expect update-dv 1
    [[ $(grep -cx latest "$tmp/calls") == 1 ]]
    if grep -q ' install ' "$tmp/calls"; then exit 1; fi
}
before=$(snapshot)
for fail in redirect oversized invalid tag draft prerelease flags duplicate platform state url digest algorithm; do
    bad_release
done
unset fail
for bad in 1.0.9 1.0.116 1.00.117 1.0.117-rc1 1.0.117.0 1.0.1234567890; do
    version=$bad bad_release
done
sha=bad bad_release
sha=${sha%?}z bad_release
[[ $(snapshot) == "$before" ]]

# Keep the working installation through failed downloads and publication.
old() {
    cmp "$tmp/good" "$pin"
    [[ -x $exe && ! -e $pending && $(pins) == "$saved" ]]
    expect dv.check 0
    [[ $(cat "$tmp/calls") == "version $exe" ]]
}
for fail in checksum incomplete bad-version; do
    expect update-dv 1
    [[ $(grep -c ' install ' "$tmp/calls") == 1 && ! -e $next ]]
    old
done
unset fail
ln -s "$tool/1.0.116" "$next"
expect update-dv 1
[[ -L $next ]]
rm "$next"
mkdir "$next"
touch "$next/foreign"
expect update-dv 1
[[ -f $next/foreign && ! -e $next/dv ]]
rm "$next/foreign"
rmdir "$next"
fail=race expect update-dv 1
[[ $(cat "$pin") == foreign && ! -e $next ]]
cp "$tmp/good" "$pin"
stop=$version expect update-dv 137
[[ -x $next/dv ]]
old
for fail in candidate-query candidate-source candidate-which staged-edit; do
    expect update-dv 1
    grep -Fxq 'candidate ls' "$tmp/calls"
    old
done
unset fail
fail=shadow expect update-dv 1
rm "$home/.local/bin/dv"
old
fail=edit expect update-dv 1
[[ $(cat "$pin") == foreign ]]
cp "$tmp/good" "$pin"
fail=replace expect update-dv 1
old
cp "$next/dv" "$tmp/verified"
fail=change expect update-dv 1
expect update-dv 1
[[ $(cat "$next/dv") == foreign ]]
if grep -Fq "version $next/dv" "$tmp/calls"; then exit 1; fi
cp "$tmp/verified" "$next/dv"
stop=before expect update-dv 137
old
original=$(stat -c %i "$pin")
expect update-dv 0
[[ $(stat -c %i "$pin") != "$original" && $(stat -c '%a %h' "$pin") == '600 1' ]]
[[ $(grep -cx latest "$tmp/calls") == 1 && $(grep -c ' install ' "$tmp/calls") == 1 ]]
grep -Fxq 'candidate which' "$tmp/calls"
grep -Fxq "version $next/dv" "$tmp/calls"
hash=$(sha256sum "$next/dv")
grep -Fxq "# dv sha256:${hash%% *}" "$pin"
grep -Fxq "checksum = \"sha256:$sha\"" "$pin"
expect dv.check 0
[[ $(cat "$tmp/calls") == "version $next/dv" && -x $exe && $(pins) == "$saved" ]]
sha=$amd bad_release
version=1.0.116 sha=$amd bad_release

# Setup repairs the updated selection without contacting the release feed.
cp "$pin" "$tmp/updated"
rm "$next/dv"
expect dv.check 1
no_download
expect dv 0
cmp "$tmp/updated" "$pin"
cmp "$tmp/verified" "$next/dv"
expect dv.check 0
[[ $(cat "$tmp/calls") == "version $next/dv" && -x $exe && $(pins) == "$saved" ]]
