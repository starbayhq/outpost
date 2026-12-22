
import ctypes
import json
import tempfile


def mise(*args, **overrides):
    env = dict(os.environ, MISE_AUTO_INSTALL="0", MISE_SELF_UPDATE_AUTO="0",
               MISE_NO_HOOKS="1", **overrides)
    return subprocess.run([MISE, *args], cwd=env["HOME"], env=env, check=True,
                          stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL).stdout


def publish(source, target, tree=False):
    # Linux renameat2(AT_FDCWD, ..., RENAME_NOREPLACE). A kill cannot leave
    # the published inode linked to both the stage and the installation.
    require(directory(source) if tree else regular(source))
    rename = ctypes.CDLL(None, use_errno=True).renameat2
    if rename(-100, os.fsencode(source), -100, os.fsencode(target), 1):
        raise OSError(ctypes.get_errno(), "exclusive publication failed")


def stage(tmp, arch, version, checksum, binary=None):
    asset = f"dv_{version}_linux_{arch}.tar.gz"
    request = f"{TOOL}[asset_pattern={asset},checksum=sha256:{checksum}]@{version}"
    mise("--no-config", "install", request, HOME=tmp, PATH="/usr/local/bin:/usr/bin:/bin",
         MISE_DATA_DIR=str(Path(tmp) / DATA.relative_to(HOME)), MISE_SYSTEM_DATA_DIR=tmp + "/system")
    staged = Path(tmp) / INSTALLS.relative_to(HOME)
    source = staged / version / "dv"
    require(directory(staged) and directory(staged / version) and regular(source))
    actual = digest(source)
    require(binary is None or binary == actual)
    verify(source, version)
    return staged, actual


def resolve(version, pin_path=PIN, create_shim=False, **env):
    entry, = json.loads(mise("ls", "--current", "--json", TOOL, MISE_OFFLINE="1", **env))
    require(entry["source"]["path"] == str(pin_path) and entry["active"] is True
            and entry["version"] == entry["requested_version"] == version)
    path = INSTALLS / version / "dv"
    require(mise("which", "dv", MISE_OFFLINE="1", **env) == os.fsencode(path) + b"\n")
    if not shim_ready():
        require(create_shim)
        SHIM.parent.mkdir(parents=True, exist_ok=True)
        SHIM.symlink_to(MISE)
    require(shutil.which("dv") == str(SHIM))
