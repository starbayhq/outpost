"""Run both installers with a synthetic home and fake mise. Never fetch a release."""
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory

scripts = Path(__file__).parent / "scripts"
with TemporaryDirectory() as tmp:
    home = Path(tmp).resolve()
    mise = home / "fake-mise"
    mise.write_text("""#!/bin/sh
set -eu
case "$1" in
  latest) cat "$HOME/latest" ;;
  install)
    test ! -e "$HOME/fail"
    dir="$HOME/.local/share/mise/installs/${2%@*}/${2#*@}"
    case "$2" in
      go@*) dir="$dir/bin"; output="go version go${2#*@} linux/amd64" ;;
      *) output="version=${2#*@}"; test ! -e "$HOME/wrong" || output=version=0.0.1 ;;
    esac
    mkdir -p "$dir"
    exe="$dir/${2%@*}"
    printf '#!/bin/sh\\necho %s\\n' "$output" > "$exe"
    chmod 755 "$exe"
    shims="$HOME/.local/share/mise/shims"
    mkdir -p "$shims"
    if [ ! -e "$shims/${2%@*}" ]; then ln -s "$0" "$shims/${2%@*}"; fi
    echo "$exe" > "$HOME/which" ;;
  which)
    test -f "$XDG_CONFIG_HOME/mise/conf.d/$2.toml"
    cat "$HOME/which" ;;
  *) exit 2 ;;
esac
""")
    mise.chmod(0o700)
    probe = (scripts / "probe.py").read_text().replace("/usr/local/bin/mise", str(mise))
    install = (scripts / "install.py").read_text()

    shims, local = home / ".local/share/mise/shims", home / ".local/bin"
    local.mkdir(parents=True)

    def snapshot():
        return {p: p.lstat().st_ctime_ns for p in [home, *home.rglob("*")]}

    def run(call, code=0):
        # Publication must not create a second link, even for a moment.
        action = call.startswith(("apply", "publish"))
        body = probe + (install + "\nos.link = None\n" if action else "") + call
        if not action:
            before = snapshot()
        r = subprocess.run([sys.executable, "-ISB", "-c", body], cwd=home, capture_output=True,
                           env={"HOME": str(home), "PATH": f"{local}:{shims}:/usr/bin:/bin", "NODE_OPTIONS": "bad"}, timeout=10)
        assert r.returncode == code, (call, r.returncode, r.stdout, r.stderr)
        if not action:
            assert not r.stdout + r.stderr and snapshot() == before, (call, r.stdout, r.stderr)

    def check_shim(name, call):
        shim = shims / name
        run(call)
        shim.unlink()
        run(call, 1)
        shim.symlink_to("/bin/false")
        run(call, 2)
        shim.unlink()
        shim.symlink_to(mise)
        (local / name).symlink_to("/bin/false")
        run(call, 2)
        (local / name).unlink()

    # A killed publication must leave either no pin or one with a single link.
    (home / "candidate").touch()
    run("publish(Path('candidate'), Path('pin'))")
    assert not (home / "candidate").exists() and (home / "pin").stat().st_nlink == 1
    (home / "candidate").write_text("new")
    run("publish(Path('candidate'), Path('pin'))", 1)
    assert (home / "pin").read_text() == "" and (home / "candidate").exists()

    pins = home / ".config/mise/conf.d"
    go, lazy = pins / "go.toml", pins / "lazygit.toml"
    run("check('go', '1.2.3')", 1)
    run("apply('go', '1.2.3')")
    check_shim("go", "check('go', '1.2.3')")
    (local / "go").symlink_to("/bin/false")
    run("apply('go', '1.2.4')", 1)
    assert go.read_text() == '[tools]\ngo = "1.2.3"\n'
    (local / "go").unlink()
    (home / "fail").touch()
    run("apply('go', '1.2.4')", 1)
    assert go.read_text() == '[tools]\ngo = "1.2.3"\n'
    (home / "fail").unlink()
    extra = '[tools]\ngo = "1.2.3"\nruby = "1.2.3"\n'
    go.write_text(extra)
    run("check('go', '1.2.4')", 2)
    run("apply('go', '1.2.4')", 1)
    assert go.read_text() == extra
    go.unlink()
    run("apply('lazygit', '1.1.0')")
    check_shim("lazygit", "check('lazygit', '1.1.0')")
    original = '[tools]\nlazygit="1.1.0"\n'
    lazy.write_text(original)
    (home / "latest").write_text("1.2.0")
    (home / "wrong").touch()
    run("apply('lazygit', None)", 1)
    assert lazy.read_text() == original
    (home / "wrong").unlink()
    for version in ("", "latest", "1.2.0-rc1", "1.0.0", "1.1.0", "1.2.0"):
        (home / "latest").write_text(version)
        run("apply('lazygit', None)", int(version not in ("1.1.0", "1.2.0")))
        if version != "1.2.0":
            assert lazy.read_text() == original
    run("apply('lazygit', '1.1.0')")
    assert lazy.read_text() == '[tools]\nlazygit = "1.2.0"\n'

    (pins.parent / "config.toml").write_text('[tools]\nnode = "26.15.0"\n')
    node = home / ".local/share/mise/installs/node/26.15.0/bin/node"
    node.parent.mkdir(parents=True)
    (shims / "node").symlink_to(mise)
    for body, code in (
        ("#!/bin/false", 2),
        ("echo v26.15.0", 2),  # No interpreter. Never retry with a shell.
        ("#!/bin/sh\necho v26.15.1", 1),
        ("#!/bin/sh\necho v26.15.0-rc1", 2),
        ("#!/bin/sh\necho v26.15.0; exit 1", 2),
    ):
        node.write_text(body + "\n")
        node.chmod(0o755)
        run("check('node')", code)
    node.write_text("""#!/bin/sh
set -eu
test "$#" = 1 && test "$1" = --version || exit 3
test "$PATH" = /usr/bin:/bin
test "$PWD" = /
test -z "${HOME+x}${NODE_OPTIONS+x}"
echo diagnostic >&2
echo v26.15.0
""")
    check_shim("node", "check('node')")
