"""Linux-only offline tests. Only temporary paths, generated keys and local Git."""
import base64
from contextlib import redirect_stderr, redirect_stdout
from copy import deepcopy
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
from types import SimpleNamespace
import unittest
from unittest.mock import patch

SCRIPTS = Path(__file__).resolve().parent / "scripts"
RUN, LSTAT, FSTAT = subprocess.run, Path.lstat, os.fstat
PUBLIC = "https://github.com/example/project.git"
PRIVATE = "https://github.com/dev/example-private.git"
QUERY = b"protocol=https\nhost=github.com\npath=dev/example-private.git\n"
APP_ID = b"7000123\n"
READ_TOKEN = "ghs_" + "a" * 36
WRITE_TOKEN = "ghs_fixture_" + ".".join(["x-Y_" * 42] * 3)
MARKER = b"outpost github-app example-app dev/example-private\n"
OPTIONS = """SLUG, OWNER, REPO = "example-app", "dev", "example-private"
ORIGIN, CHECKOUT = "example/project", "projects/project"
CREDENTIAL = ".outpost-github-app/credential"
"""
GIT_ENV = {"PATH": "/usr/bin:/bin", "HOME": "/dev/null", "GIT_CONFIG_GLOBAL": "/dev/null",
           "GIT_CONFIG_NOSYSTEM": "1", "GIT_ALLOW_PROTOCOL": "file", "GIT_TERMINAL_PROMPT": "0"}


def script(name):
    return (SCRIPTS / name).read_text().replace("@GNU@", "gnu")


def fixture_git(*args, **kwargs):
    return RUN(["/usr/bin/git", "-c", "core.hooksPath=/dev/null", *args], cwd="/",
               env=GIT_ENV, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, **kwargs)


def responses():
    owner = dict(id=11, login="dev", type="User")
    write = {"contents": "write", "metadata": "read"}
    repo = dict(name="example-private", full_name="dev/example-private", owner=owner.copy(),
                private=True, fork=False, visibility="private", id=23)
    app = dict(id=int(APP_ID), slug="example-app", owner=owner.copy(), permissions=write.copy())
    installation = dict(id=17, app_id=int(APP_ID), app_slug=app["slug"], target_id=11,
                        target_type="User", account=owner.copy(), permissions=write.copy(),
                        suspended_at=None, repository_selection="selected")
    expires = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + 3000))
    return {
        "app": app,
        "installations": [installation],
        "metadata": dict(token=READ_TOKEN, permissions={"metadata": "read"},
                         expires_at=expires),
        "listing": dict(total_count=1, repositories=[repo]),
        "write": dict(token=WRITE_TOKEN, permissions=write.copy(), expires_at=expires,
                      repository_selection="selected", repositories=[deepcopy(repo)]),
    }


class Extension(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.pem = RUN(["/usr/bin/openssl", "genpkey", "-algorithm", "RSA",
                       "-pkeyopt", "rsa_keygen_bits:2048"], check=True, env={},
                      stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout
        cls.record = MARKER + APP_ID + cls.pem

    def setUp(self):
        # Git interprets the helper as a command. Give it a single-word path
        # like the installed helper, even when the caller's TMPDIR has spaces.
        tmp = tempfile.TemporaryDirectory(dir="/tmp")
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name).resolve()
        self.home = self.tmp / "developer home"
        self.home.mkdir(mode=0o755)
        self.projects = self.home / "projects"
        self.projects.mkdir(mode=0o755)
        self.target = self.projects / "project"
        self.key = self.home / ".outpost-github-app/credential"
        self.secret = self.tmp / "root/secret"
        self.secret.parent.mkdir(mode=0o755)
        self.secret.write_bytes(self.pem)
        self.secret.chmod(0o600)
        self.system_config = self.tmp / "gitconfig"
        self.helper = self.tmp / "root/credential"
        # The Git subprocess can run only the parser and a fixed synthetic reply.
        self.helper.write_text(script("common.py") + OPTIONS +
                               "PRIVATE = OWNER + '/' + REPO\ndef developer_access(): return 'fixture'\n" +
                               script("credential"))
        self.helper.chmod(0o755)
        self.digest = hashlib.sha256(self.helper.read_bytes()).hexdigest()
        self.user = SimpleNamespace(pw_uid=1234, pw_name="dev", pw_dir=str(self.home))
        self.api = responses()
        self.calls, self.commands, self.handoffs = [], [], []
        self.failure = ""
        self.options = OPTIONS
        self.foreign = None

    def status(self, path, info):
        # A synthetic root/developer ownership split also works under an unprivileged CI user.
        fields = list(info)
        if path in self.tmp.parents:
            fields[0] = 0o40755
        fields[4] = fields[5] = 1234 if path.is_relative_to(self.home) else 0
        if path == self.foreign:
            fields[4] = 1235
        return os.stat_result(fields)

    def connection(self, host, timeout):
        self.assertEqual((host, timeout), ("api.github.com", 15))
        case = self

        class Connection:
            def request(self, method, path, body=None, headers=None):
                case.assertEqual(headers["X-GitHub-Api-Version"], "2026-03-10")
                case.assertEqual(headers["User-Agent"], "starbay-outpost")
                self.status = 200
                if path == "/app/installations/17/access_tokens":
                    case.assertEqual(method, "POST")
                    self.status = 201
                    payload = json.loads(body)
                    if "repository_ids" in payload:
                        case.assertEqual(payload, {"permissions": {"contents": "write"},
                                                   "repository_ids": [23]})
                        self.name = "write"
                    else:
                        case.assertEqual(payload, {"permissions": {"metadata": "read"}})
                        self.name = "metadata"
                else:
                    case.assertEqual(method, "GET")
                    self.name = {"/app": "app", "/app/installations?per_page=2": "installations",
                                 "/installation/repositories?per_page=2": "listing"}[path]
                auth = headers["Authorization"]
                if self.name == "listing":
                    case.assertTrue(auth == "Bearer " + READ_TOKEN)
                else:
                    case.assertTrue(auth.startswith("Bearer ") and auth.count(".") == 2)
                case.calls.append(self.name)
                if case.failure == "redirect":
                    self.status = 302

            def getresponse(self):
                return self

            def getheader(self, name):
                return "next" if case.failure == "pagination" else None

            def read(self, limit):
                case.assertEqual(limit, (2 << 20) + 1)
                if case.failure == "oversize":
                    return b"x" * limit
                if case.failure == "invalid":
                    return b"{"
                data = json.dumps(case.api[self.name]).encode()
                return b'{"id":9,' + data[1:] if case.failure == "duplicate" else data

            def close(self):
                pass

        return Connection()

    def command(self, argv, **kw):
        self.commands.append(argv)
        if argv[0] == "/usr/bin/openssl":
            self.assertEqual(kw["env"], {})
            header, payload = kw["input"].split(b".")
            self.assertEqual(json.loads(base64.urlsafe_b64decode(header + b"=="))["alg"], "RS256")
            claims = json.loads(base64.urlsafe_b64decode(payload + b"=="))
            self.assertTrue(claims["iss"] == int(APP_ID))
            self.assertEqual(claims["exp"] - claims["iat"], 540)
            return RUN(argv, **kw)
        if argv[0] == "/usr/sbin/runuser":
            self.assertEqual(argv[1:], ["-u", "dev", "--", "/usr/bin/gnuenv", "-i",
                                        "HOME=" + str(self.home), "USER=dev",
                                        str(self.tmp / "install-key"), "--receive"])
            self.assertIs(kw["stdout"], subprocess.DEVNULL)
            self.assertIs(kw["stderr"], subprocess.DEVNULL)
            self.handoffs.append(kw["input"])
            return
        self.assertEqual(argv[:5], ["/usr/bin/git", "-c", "http.followRedirects=false",
                                    "-c", "core.hooksPath=/dev/null"])
        self.assertEqual({**kw["env"], "GIT_ALLOW_PROTOCOL": "file"},
                         {**GIT_ENV, "GIT_OPTIONAL_LOCKS": "0", "GIT_NO_LAZY_FETCH": "1"})
        self.assertEqual(kw["env"]["GIT_ALLOW_PROTOCOL"],
                         "https" if "ls-remote" in argv or "clone" in argv else "")
        kw["env"]["GIT_ALLOW_PROTOCOL"] = "file"
        args = argv[5:]
        if args == ["--version"]:
            version = b"2.39.0" if self.failure == "old-git" else b"2.53.0"
            return SimpleNamespace(stdout=b"git version " + version + b"\n")
        if "ls-remote" in args:
            self.assertEqual(args, ["-c", "http.proactiveAuth=basic", "-c", "credential.interactive=false",
                                    "-c", "credential.useHttpPath=true", "-c", "credential.helper=",
                                    "-c", "credential.helper=" + str(self.helper), "ls-remote", "--", PRIVATE])
            if self.failure == "remote":
                raise OSError()
            return SimpleNamespace(stdout=b"discarded")
        if args[0] == "clone":
            self.assertEqual(args[:-1], ["clone", "--template=", "--origin", "origin", "--", PUBLIC])
            if self.failure == "clone":
                raise OSError()
            if self.failure == "race":
                self.target.mkdir()
            stage, source = args[-1], self.tmp / "source"
            fixture_git("init", "--template=", "--initial-branch=main", source, check=True)
            fixture_git("-C", source, "-c", "user.name=dev", "-c", "user.email=dev",
                        "commit", "--allow-empty", "-m", "fixture", check=True)
            result = RUN([*argv[:-2], source, stage], **kw)
            fixture_git("-C", stage, "remote", "set-url", "origin", PUBLIC, check=True)
            return result
        self.assertTrue(args[0] == "config" or args[0] == "-C" and args[2] in ("config", "rev-parse"))
        return RUN(argv, **kw)

    def invoke(self, name, expected, *args, data=b"", root=False):
        code = script("common.py") + self.options
        if name in ("checkout", "checkout.check", "verify"):
            code += f"HELPER, DIGEST = Path({str(self.helper)!r}), {self.digest!r}\n"
            code += script("git.py").replace('Path("/etc/gitconfig")', f"Path({str(self.system_config)!r})")
        if name in ("credential", "install-key"):
            code += script("auth.py")
        if name in ("install-key", "checkout"):
            code += script("publish.py")
        if name == "install-key":
            code += f"SECRET = Path({str(self.secret)!r})\n"
        code += script(name)
        program = str(self.tmp / name)
        out, err = io.StringIO(), io.StringIO()
        self.calls.clear()
        self.commands.clear()
        self.handoffs.clear()
        status = 0
        mask = os.umask(0o022)
        try:
            with (patch.dict(os.environ, {"HOME": str(self.home), "USER": "dev",
                                         "OUTPOST_DEVELOPER": "dev"}, clear=True),
                  patch.object(sys, "argv", [program, *args]),
                  patch.object(sys, "stdin", io.TextIOWrapper(io.BytesIO(data))),
                  redirect_stdout(out), redirect_stderr(err),
                  patch("os.geteuid", return_value=0 if root else 1234),
                  patch("pwd.getpwnam", return_value=self.user), patch("pwd.getpwuid", return_value=self.user),
                  patch.object(Path, "lstat", lambda p: self.status(p, LSTAT(p))),
                  patch("os.fstat", lambda fd: self.status(Path(os.readlink(f"/proc/self/fd/{fd}")), FSTAT(fd))),
                  patch("subprocess.run", self.command), patch("http.client.HTTPSConnection", self.connection),
                  patch("socket.socket.connect", side_effect=AssertionError("network disabled"))):
                try:
                    exec(compile(code, program, "exec"), {"__file__": program})
                except SystemExit as exit_:
                    status = exit_.code
                    if isinstance(status, str):
                        err.write(status)
                        status = 1
        finally:
            os.umask(mask)
        protected = (APP_ID.strip().decode(), "PRIVATE KEY", READ_TOKEN, WRITE_TOKEN, "discarded")
        self.assertFalse(any(value in str(self.commands) + err.getvalue() for value in protected))
        self.assertEqual(status, expected, f"{name} calls {self.calls}")
        if name != "credential" or expected != 0 or args != ("get",):
            self.assertEqual(len(out.getvalue()), 0)
        if name in ("credential", "checkout.check") or expected == 0:
            self.assertEqual(len(err.getvalue()), 0)
        return out.getvalue()

    def receive(self):
        self.invoke("install-key", 0, "--receive", data=self.record)

    def test_handoff_rotation_and_modes(self):
        self.invoke("install-key", 0, root=True, data=APP_ID)
        self.assertEqual(self.calls, ["app", "installations", "metadata", "listing", "write"])
        self.assertTrue(self.handoffs == [self.record])
        self.assertFalse(self.key.exists())
        self.receive()
        self.assertTrue(self.key.read_bytes() == self.record)
        self.assertEqual(self.key.stat().st_mode & 0o777, 0o600)
        self.assertEqual(self.key.parent.stat().st_mode & 0o777, 0o700)
        old = self.key.stat().st_ino
        self.api["app"]["slug"] = "another"
        self.invoke("install-key", 1, root=True, data=APP_ID)
        self.assertFalse(self.handoffs)
        self.assertEqual(self.key.stat().st_ino, old)
        self.receive()
        self.assertNotEqual(self.key.stat().st_ino, old)
        for bad in (b"", b"0\n", b"01\n", b"7", b"7\r\n", b"+1\n", b"7\n\n", b"7\nx", b"1"*20 + b"\n"):
            self.invoke("install-key", 1, root=True, data=bad)
            self.assertFalse(self.commands or self.calls)

    def test_protected_paths(self):
        self.receive()
        for path in (self.secret, self.key):
            def refuse():
                if path == self.secret:
                    self.invoke("install-key", 1, root=True, data=APP_ID)
                else:
                    self.invoke("install-key", 1, "--receive", data=self.record)
                    self.invoke("credential", 1, "get", data=QUERY)
                self.assertFalse(self.calls)
            path.chmod(0o644)
            refuse()
            path.chmod(0o600)
            self.foreign = path
            refuse()
            self.foreign = None
            save = self.tmp / "saved"
            os.link(path, save)
            refuse()
            save.unlink()
            path.rename(save)
            path.symlink_to(save)
            refuse()
            path.unlink()
            save.rename(path)
            path.parent.rename(save)
            path.parent.symlink_to(save)
            refuse()
            path.parent.unlink()
            save.rename(path.parent)
        self.key.write_bytes(b"foreign")
        self.invoke("install-key", 1, "--receive", data=self.record)
        self.assertTrue(self.key.read_bytes() == b"foreign")
        self.secret.write_bytes(self.pem + b"extra")
        self.invoke("install-key", 1, root=True, data=APP_ID)
        self.assertFalse(self.calls)

    def test_scope_before_handoff(self):
        for failure in ("redirect", "pagination", "oversize", "duplicate", "invalid"):
            self.failure = failure
            self.invoke("install-key", 1, root=True, data=APP_ID)
            self.assertEqual(self.calls, ["app"])
            self.assertFalse(self.handoffs)
        self.failure = ""
        for section, key, value in (
            ("app", "id", 9), ("app", "owner", {"type": "Organization", "login": "dev", "id": 11}),
            ("app", "permissions", {"contents": "write", "actions": "read"}),
            ("app", "installations_count", 2),
            ("installations", "app_id", 7), ("installations", "app_slug", "other"),
            ("installations", "suspended_at", "now"), ("installations", "target_id", 12),
            ("installations", "account", {"type": "User", "login": "other", "id": 11}),
            ("installations", "repository_selection", "all"),
            ("installations", "permissions", {"contents": "read"}),
            ("metadata", "permissions", {"contents": "write"}),
            ("listing", "total_count", 2), ("listing", "total_count", True),
            ("listing", "repositories", []), ("repo", "private", False), ("repo", "fork", True),
            ("repo", "full_name", "other/example-private"), ("repo", "name", "elsewhere"),
            ("repo", "owner", {"type": "User", "login": "dev", "id": 12}),
            ("write", "permissions", {"contents": "write", "metadata": "write"}),
            ("write", "repositories", []), ("write", "token", "ghs_short"),
            ("write", "token", WRITE_TOKEN + "\nhost=example.com"),
            ("write", "expires_at", "2000-01-01T00:00:00Z"), ("write", "repository_selection", "all"),
            ("scoped", "id", 24), ("scoped", "private", False),
        ):
            self.api = responses()
            table = {**self.api, "installations": self.api["installations"][0],
                     "repo": self.api["listing"]["repositories"][0],
                     "scoped": self.api["write"]["repositories"][0]}
            table[section][key] = value
            self.invoke("install-key", 1, root=True, data=APP_ID)
            self.assertFalse(self.handoffs, (section, key))
            if section not in ("write", "scoped"):
                self.assertNotIn("write", self.calls)
        for field in ("installations", "listing", "write"):
            self.api = responses()
            group = self.api[field] if field == "installations" else self.api[field]["repositories"]
            group *= 2
            self.invoke("install-key", 1, root=True, data=APP_ID)
            self.assertFalse(self.handoffs)

    def test_credential_protocol(self):
        self.receive()
        for req in (QUERY, QUERY + b"\n", b"capability[]=state\n" + QUERY +
                    b'wwwauth[]=Basic realm="GitHub"\nusername=x-access-token\n\n'):
            answer = self.invoke("credential", 0, "get", data=req)
            self.assertTrue(answer == f"username=x-access-token\npassword={WRITE_TOKEN}\n\n")
        for action in ("store", "erase"):
            self.invoke("credential", 0, action, data=QUERY + b"password=fixture\n")
            self.assertFalse(self.commands or self.calls)
        for req in (b"", QUERY.replace(b"https", b"http"), QUERY.replace(b"github.com", b"github.com:443"),
                    QUERY.replace(b"github.com", b"github.com.example.com"), QUERY.replace(b"dev/", b"other/"),
                    QUERY.replace(b".git", b""), QUERY.replace(b".git", b".git/extra"),
                    QUERY + b"host=github.com\n", QUERY + b"username=dev\n", QUERY + b"url=bad\n",
                    QUERY + b"password=bad\n", QUERY.replace(b"dev/", b"dev/../"), QUERY + b"unknown\n"):
            self.invoke("credential", 1, "get", data=req)
            self.assertFalse(self.commands or self.calls)
        self.api["write"]["repositories"][0]["fork"] = True
        self.invoke("credential", 1, "get", data=QUERY)
        self.options = OPTIONS.replace("example-private", "another")
        self.invoke("credential", 1, "get", data=QUERY.replace(b"example-private", b"another"))
        self.assertFalse(self.commands or self.calls)

    def test_checkout_and_verification(self):
        self.receive()
        self.invoke("checkout.check", 1)
        self.invoke("verify", 1)
        self.assertFalse(self.calls or self.commands)
        self.failure = "clone"
        self.invoke("checkout", 1)
        self.assertFalse(self.target.exists())
        self.failure = ""
        self.invoke("checkout", 0)
        self.assertFalse(self.calls)
        self.assertEqual(sum("clone" in args for args in self.commands), 1)
        def snapshot():
            return [(p, p.lstat().st_mtime_ns, p.read_bytes() if p.is_file() else b"")
                    for p in sorted(self.home.rglob("*"))]
        before = snapshot()
        self.invoke("checkout.check", 0)
        self.assertFalse(self.calls)
        self.assertTrue(all(cmd[5:8] == ["config", "--file", "-"] or cmd[-3:] ==
                            ["rev-parse", "--verify", "HEAD^{commit}"] for cmd in self.commands))
        self.invoke("checkout", 1)
        self.assertFalse(any("clone" in cmd for cmd in self.commands))
        self.assertTrue(snapshot() == before)
        def local(*args, **kwargs):
            return fixture_git("-C", self.target, *args, **kwargs)
        self.assertEqual(local("remote", "get-url", "--push", "origin").stdout, b"disabled://origin\n")
        self.assertEqual(local("remote", "get-url", "--push", "private").stdout, PRIVATE.encode() + b"\n")
        self.assertEqual(local("config", "push.default").stdout, b"nothing\n")
        self.assertEqual(local("config", "http.followRedirects").stdout, b"false\n")
        reply = local("credential", "fill", input=QUERY + b"\n", check=True).stdout
        self.assertTrue(b"password=fixture\n" in reply)
        self.assertNotEqual(local("credential", "fill", input=b"url=" + PUBLIC.encode() + b"\n\n").returncode, 0)
        self.invoke("verify", 0)
        self.assertFalse(self.calls)  # Only Git's helper mints tokens.
        self.assertEqual(sum("ls-remote" in cmd for cmd in self.commands), 1)
        self.failure = "old-git"
        self.invoke("verify", 1)
        self.assertFalse(any("ls-remote" in cmd for cmd in self.commands))
        self.failure = "remote"
        self.invoke("verify", 1)
        self.failure = ""
        head = self.target / ".git/HEAD"
        for bad in ("", "ref: refs/heads/missing\n", "1" * 40 + "\n"):
            head.write_text(bad)
            self.invoke("checkout.check", 2)
            self.invoke("verify", 1)
            self.assertFalse(any("ls-remote" in cmd for cmd in self.commands))

    def test_invalid_account(self):
        for uid in (0, 999, 65534):
            self.user.pw_uid = uid
            self.invoke("install-key", 1, root=True, data=APP_ID)
            self.assertFalse(self.calls or self.commands)
        self.user.pw_uid = 1234
        for path in ("/", "../dev", "/home/../dev", "/home//dev"):
            self.user.pw_dir = path
            self.invoke("install-key", 1, root=True, data=APP_ID)
            self.assertFalse(self.calls or self.commands)

    def test_conflicts_and_exclusive_publication(self):
        self.receive()
        for path in (self.home / ".gitconfig", self.system_config, self.home / ".config/git/config"):
            path.parent.mkdir(mode=0o755, parents=True, exist_ok=True)
            for conflict in ('[url "https://example.com/"]\n insteadOf = https://github.com/',
                             '[credential]\n helper = store', '[http]\n followRedirects = true',
                             '[include]\n path = /dev/zero', '[remote "origin"]\n pushurl = bad'):
                path.write_text(conflict)
                path.chmod(0o600)
                self.invoke("checkout.check", 2)
                self.invoke("checkout", 1)
                self.assertFalse(any("clone" in cmd for cmd in self.commands))
            path.write_text("[user]\n name = dev\n")
        self.invoke("checkout.check", 1)
        self.target.symlink_to(self.tmp / "missing")
        self.invoke("checkout.check", 2)
        self.target.unlink()
        self.failure = "race"
        self.invoke("checkout", 1)
        self.assertEqual(list(self.target.iterdir()), [])
        self.invoke("checkout.check", 2)
        self.target.rmdir()
        self.failure = ""
        self.invoke("checkout", 0)
        path = self.target / ".git/config"
        valid = path.read_text()
        for bad in (valid + '\n[credential]\n helper = store\n', valid.replace(PRIVATE, PUBLIC),
                    valid.replace("disabled://origin", PUBLIC), valid.replace("nothing", "current"),
                    valid + '\n[remote "private"]\n pushurl = bad\n'):
            path.write_text(bad)
            self.invoke("checkout.check", 2)
            self.invoke("verify", 1)
            self.assertFalse(self.calls)
            self.assertEqual(path.read_text(), bad)
        path.write_text(valid)
        for name in ("commondir", "config.worktree"):
            override = path.parent / name
            override.write_text("elsewhere")
            self.invoke("checkout.check", 2)
            override.unlink()
        self.helper.write_bytes(b"foreign")
        self.invoke("verify", 1)
        self.assertFalse(self.calls)
        self.invoke("checkout.check", 1)


if __name__ == "__main__":
    unittest.main()
