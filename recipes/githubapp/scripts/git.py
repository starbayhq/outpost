
import hashlib

PUBLIC_URL = f"https://github.com/{ORIGIN}.git"
PRIVATE_URL = f"https://github.com/{OWNER}/{REPO}.git"
SETTINGS = {
    "remote.origin.pushurl": "disabled://origin",
    "protocol.disabled.allow": "never",
    "push.default": "nothing",
    "remote.private.url": PRIVATE_URL,
    "remote.private.fetch": "+refs/heads/*:refs/remotes/private/*",
    "http.followredirects": "false",
    "credential.helper": "",
    "credential.interactive": "false",
    "credential.usehttppath": "true",
    f"credential.{PRIVATE_URL}.helper": str(HELPER),
}
PERSONAL = {"user.name", "user.email", "init.defaultbranch", "core.editor", "color.ui", "pull.rebase"}


def git(*args, data=b"", timeout=15, https=False):
    env = {"PATH": "/usr/bin:/bin", "HOME": "/dev/null", "GIT_CONFIG_GLOBAL": "/dev/null",
           "GIT_CONFIG_NOSYSTEM": "1", "GIT_ALLOW_PROTOCOL": "https" if https else "", "GIT_TERMINAL_PROMPT": "0",
           "GIT_OPTIONAL_LOCKS": "0", "GIT_NO_LAZY_FETCH": "1"}
    return subprocess.run(["/usr/bin/git", "-c", "http.followRedirects=false",
                           "-c", "core.hooksPath=/dev/null", *args],
                          cwd="/", env=env, input=data, check=True, timeout=timeout,
                          stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout


def settings(path, uid):
    # Use Git's parser on a bounded file. Never discover a repository or
    # follow includes from the developer's configuration during a check.
    data = read_file(path, regular(path, uid))
    raw = git("config", "--file", "-", "--no-includes", "--null", "--list", data=data)
    values = {}
    for entry in raw.decode().split("\0")[:-1]:
        key, value = entry.split("\n", 1)
        require(key not in values)
        values[key] = value
    return values


def check_tree(path):
    uid = os.geteuid()
    for item in (path, path / ".git", path / ".git/objects", path / ".git/refs"):
        directory(item, uid)
    for override in ("commondir", "config.worktree"):
        require(metadata(path / ".git" / override) is None)
    require(regular(path / ".git/HEAD", uid).st_size > 0)
    values = settings(path / ".git/config", uid)
    for key, value in {**SETTINGS, "remote.origin.url": PUBLIC_URL,
                       "remote.origin.fetch": "+refs/heads/*:refs/remotes/origin/*",
                       "core.repositoryformatversion": "0", "core.bare": "false"}.items():
        require(values.pop(key) == value)
    for key, value in values.items():
        require(key in PERSONAL or key in ("core.filemode", "core.logallrefupdates")
                or re.fullmatch(r"branch\..+\.remote", key) and value in ("origin", "private")
                or re.fullmatch(r"branch\..+\.merge", key) and value.startswith("refs/heads/"))
    git("-C", path, "rev-parse", "--verify", "HEAD^{commit}")


def inspect():
    home = developer_home(Path(os.environ["HOME"]))
    credential_info(home / CREDENTIAL)  # Never read credential bytes here.
    target = home / CHECKOUT
    uid = os.geteuid()
    for parent in (home / ".config", home / ".config/git", target.parent):
        if metadata(parent) is not None:
            directory(parent, uid)
    require(metadata(home / ".netrc") is None)
    for path, owner in ((Path("/etc/gitconfig"), 0), (home / ".gitconfig", uid),
                        (home / ".config/git/config", uid)):
        if metadata(path) is not None:
            require(settings(path, owner).keys() <= PERSONAL)
    occupied = metadata(target) is not None
    if occupied:
        check_tree(target)

    # An earlier owned-file resource may still need to install or repair the helper.
    trusted_parents(HELPER)
    info = metadata(HELPER)
    ready = False
    if info is not None:
        require(info.st_gid == 0 and regular(HELPER, 0) == info)
        ready = (stat.S_IMODE(info.st_mode) == 0o755 and info.st_size <= 65536
                 and hashlib.sha256(read_file(HELPER, info)).hexdigest() == DIGEST)
    return target, occupied, ready
