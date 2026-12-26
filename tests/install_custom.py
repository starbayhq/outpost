"""Run the custom installer in an isolated Linux filesystem fixture as the test user."""
import fcntl
from hashlib import sha256
import json
import os
from pathlib import Path
import platform
import re
import subprocess
from tempfile import TemporaryDirectory
import unittest

repo = Path(__file__).resolve().parents[1]
arch = {"x86_64": "amd64", "aarch64": "arm64"}.get(platform.machine())
uid, gid = os.getuid(), os.getgid()


def digest(data):
    return sha256(data).hexdigest()


# Rebase absolute host paths and ownership in the fixture, never in the installed script.
script = (repo / "packaging/install-custom.sh").read_text()
script = re.sub(r"/(usr|etc|opt|proc|var)\b", r"./\1", script.replace(" / ", " ./ "))
script = script.replace("PATH=./usr/sbin:./usr/bin:", "PATH=/usr/sbin:/usr/bin:")
script = script.replace("EUID == 0", f"EUID == {uid}")
script = script.replace('stat -c %u "$path") == 0', f'stat -c %u "$path") == {uid}')
script = script.replace("0:0:", f"{uid}:{gid}:").replace("chown 0:0", f"chown {uid}:{gid}")
script = script.replace("-o root -g root", f"-o {uid} -g {gid}")
# Intercept staged commands. Only offline version probes may reach a real binary.
script = re.sub(r'"\$stage/\$name" (?=[a-z])', 'candidate ', script)
script = """
dpkg() { echo "$ARCH"; return "$DPKG_STATUS"; }
candidate() {
    echo "$*" >> calls
    [[ $* == version || $* == 'version --json' ]] || return 99
    if [[ $* == 'version --json' && -f report ]]; then
        cat report
        return "$REPORT_STATUS"
    fi
    "$stage/$name" "$@"
}
mv() {
    command mv "$@"
    if [[ ${!#} == "$INTERRUPT" ]]; then exit 19; fi
}
""" + script


@unittest.skipUnless(arch, "requires a supported Linux CPU")
class CustomInstall(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with TemporaryDirectory() as build:
            binary = Path(build) / "ops-outpost"

            def compile_example(*options):
                subprocess.run(["go", "build", "-mod=readonly", *options, "-o", binary, "-ldflags",
                                "-X github.com/starbayhq/outpost/internal/paths.Command=ops-outpost", "./machines/dev"],
                               cwd=repo / "examples/personal", check=True,
                               env=dict(os.environ, CGO_ENABLED="0", GOWORK="off", GOPROXY="off"))
                return binary.read_bytes()

            cls.first = compile_example()
            cls.second = cls.first + b"second"
            cls.third = cls.first + b"third"
            cls.report = subprocess.check_output([binary, "version", "--json"], cwd=build)
            cls.version = subprocess.check_output([binary, "version"], cwd=build)
            overlay = Path(build) / "profile.json"
            overlay.write_text(json.dumps({"Replace": {
                str(repo / "internal/distro/ubuntu.go"): str(repo / "packaging/testdata/distro_test.go")
            }}))
            cls.other = compile_example("-overlay", overlay)
            cls.other_version = subprocess.check_output([binary, "version"], cwd=build)

    def setUp(self):
        work = TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.host = Path(work.name)
        for path in ("etc", "proc/1", "opt", "usr/local/bin", "var/lib"):
            (self.host / path).mkdir(parents=True)
        for path in self.host.rglob("*"):
            path.chmod(0o755)
        (self.host / "etc/os-release").write_text('ID=ubuntu\nVERSION_ID="26.04"\n')
        (self.host / "proc/1/comm").write_text("systemd\n")
        self.bin = self.host / "usr/local/bin"
        self.target = self.bin / "ops-outpost"
        self.backup = self.bin / "ops-outpost.previous"
        self.receipt = self.bin / ".ops-outpost.outpost.sha256"

    def install(self, data=b"", *, name="ops-outpost", expected=None, code=0, machine=arch,
                experimental=None, interrupt=None, dpkg_status=0, report_status=0):
        args = [name, digest(data) if expected is None else expected]
        if experimental is None:
            experimental = machine == "arm64"
        if experimental:
            args.append("--allow-experimental-platform")
        stop = "./" + str(interrupt.relative_to(self.host)) if interrupt else ""
        result = subprocess.run(["/bin/bash", "-c", script, "install-custom.sh", *args], cwd=self.host,
                                env={"ARCH": machine, "INTERRUPT": stop, "DPKG_STATUS": str(dpkg_status), "BASHOPTS": "nocasematch",
                                     "REPORT_STATUS": str(report_status)}, input=data,
                                capture_output=True, timeout=10)
        self.assertEqual(result.returncode, code, result.stderr)
        if code == 0:
            self.assertIn(b"Starbay Outpost ", result.stdout)
            self.assertIn(b"workspace", result.stdout)
        self.assertFalse(list(self.bin.glob(".outpost.????????")))

    def check(self, active, backup=None):
        self.assertEqual(self.target.read_bytes(), active)
        self.assertEqual(self.target.stat().st_mode & 0o7777, 0o755)
        self.assertEqual(self.receipt.stat().st_mode & 0o7777, 0o600)
        self.assertEqual(self.receipt.read_text(), f"{digest(active)} {digest(backup) if backup else ''}\n")
        if backup is None:
            self.assertFalse(self.backup.exists())
        else:
            self.assertEqual(self.backup.read_bytes(), backup)
            self.assertEqual(self.backup.stat().st_mode & 0o7777, 0o600)

    def test_install_update_replay_and_return_to_previous_build(self):
        self.install(self.first)
        self.check(self.first)
        self.install(self.second)
        self.check(self.second, self.first)
        before = {f: f.stat().st_ino for f in self.bin.iterdir()}
        self.install(self.second)
        self.assertEqual({f: f.stat().st_ino for f in self.bin.iterdir()}, before)
        self.install(self.backup.read_bytes(), expected=digest(self.first))
        self.check(self.first, self.second)

    def test_interrupted_publication(self):
        self.install(self.first, interrupt=self.receipt, code=19)
        self.assertFalse(self.target.exists())
        self.install(self.second, code=1)
        self.install(self.first)
        self.check(self.first)
        self.install(self.second, interrupt=self.backup, code=19)
        self.assertEqual(self.target.read_bytes(), self.first)
        self.install(self.second, interrupt=self.receipt, code=19)
        self.assertEqual(self.target.read_bytes(), self.first)
        self.install(self.third, code=1)
        self.install(self.second)
        self.check(self.second, self.first)
        self.install(self.third, interrupt=self.target, code=19)
        self.install(self.third)
        self.check(self.third, self.second)

    def test_refuse_stale_receipt_even_if_requested_binary_matches(self):
        self.install(self.first)
        old = self.receipt.read_bytes()
        self.install(self.second)
        self.receipt.write_bytes(old)
        self.install(self.third, code=1)
        self.install(self.second, code=1)
        self.assertEqual(self.receipt.read_bytes(), old)
        self.assertEqual(self.target.read_bytes(), self.second)
        self.assertEqual(self.backup.read_bytes(), self.first)

    def test_refuse_bad_input_before_replacement(self):
        self.install(self.first)
        self.install(b"truncated", expected=digest(self.second), code=1)
        self.install(b"#!/bin/sh\nexit 0\n", code=3)
        self.install(Path("/usr/bin/false").read_bytes(), code=1)
        self.install(Path("/usr/bin/true").read_bytes(), code=1)
        self.install(self.second, machine="arm64" if arch == "amd64" else "amd64", code=3)
        self.check(self.first)

    def test_refuse_different_compiled_target_before_publication(self):
        self.assertEqual(self.version, self.other_version)
        self.install(self.other, code=3)
        self.assertFalse(list(self.bin.iterdir()))
        self.install(self.first)
        self.install(self.second)
        config = self.host / "etc/outpost/config.toml"
        config.parent.mkdir()
        config.write_text("schema_version = 1\n")
        paths = [self.target, self.backup, self.receipt, config]
        before = [path.stat().st_ino for path in paths]
        calls = self.host / "calls"
        calls.write_text("")
        self.install(self.other, code=3)
        self.assertEqual(calls.read_text().splitlines(), ["version", "version --json"])
        self.assertEqual([path.stat().st_ino for path in paths], before)
        self.assertEqual(config.read_text(), "schema_version = 1\n")
        self.check(self.second, self.first)

    def test_additive_version_fields_and_escaped_component_names(self):
        data = json.loads(self.report)
        data["extra_components"] = ['Demo café', 'quoted "name"', 'one,two', '🛠']
        data["new_field"] = True
        body = json.dumps(dict(reversed(data.items())), ensure_ascii=False, separators=(",", ":"))
        (self.host / "report").write_text(body + "\n")
        self.install(self.first)
        self.check(self.first)

    def test_require_complete_matching_report(self):
        self.install(self.first)
        report = self.host / "report"
        for field in ("id", "version_id", "required_init", "stable_arch", "experimental_arch"):
            with self.subTest(field=field):
                data = json.loads(self.report)
                data["target"][field] += "0"
                report.write_text(json.dumps(data, separators=(",", ":")) + "\n")
                self.install(self.second, code=3)
        for data, status in ((b"", 0), (b"{}\n", 0), (self.report[:-2] + b"\n", 0), (self.report * 2, 0),
                             (self.report.replace(b'"target":', b'"target":{},"target":'), 0),
                             (self.report.replace(b'"ubuntu"', b'"ubuntu\x00"'), 0),
                             (self.report.replace(b'"ubuntu"', b'"Ubuntu"'), 0),
                             (self.report.replace(b'"workspace"', b'broken'), 0),
                             (self.report.replace(b'workspace', b'\xff'), 0),
                             (self.report.replace(b'workspace', b'\xf4\x90\x80\x80'), 0),
                             (self.report.replace(b'workspace', b'\xf8\x88\x80\x80\x80'), 0),
                             (self.report.replace(b'"exit_code":0', b'"exit_code":1'), 0),
                             (self.report.replace(b'"complete":true', b'"complete":false'), 0),
                             (self.report, 1), (self.report, 2), (b"", 1), (b"", 2), (b"\n", 2)):
            with self.subTest(data=data, status=status):
                report.write_bytes(data)
                self.install(self.second, code=3, report_status=status)
        self.check(self.first)

    def test_invalid_names_and_platform(self):
        for name in ("-option", "../other", "X", "a" * 64, "fd", "mise", "gh", "rex", "tree-sitter", "codex",
                     "outpost-job", "outpost-browser", "outpost-desktop", "outpost-workspace", "outpost-checkpoint"):
            self.install(name=name, code=2)
        self.install(expected="0" * 63, code=2)
        self.install(name="ls", code=1)
        self.install(machine="arm64", experimental=False, code=3)
        self.install(machine="other", code=3)
        self.install(machine="amd64", dpkg_status=1, code=3)
        (self.host / "proc/1/comm").write_text("other\n")
        self.install(code=3)
        (self.host / "proc/1/comm").write_text("systemd\n")
        for release in ('ID=ubuntu\nVERSION_ID="24.04"', 'ID=debian\nVERSION_ID=13',
                        'ID=other\nID=ubuntu\nVERSION_ID=26.04',
                        'ID=ubuntu\nVERSION_ID=26.04\nVERSION_ID=13'):
            (self.host / "etc/os-release").write_text(release + "\n")
            self.install(code=3)
        self.assertFalse(list(self.bin.iterdir()))

    def test_refuse_unmanaged_and_unsafe_paths(self):
        stock = self.bin / "starbay-outpost"
        stock.symlink_to("/opt/outpost/current/bin/starbay-outpost")
        self.install(name="starbay-outpost", code=1)
        self.assertTrue(stock.is_symlink())
        self.target.write_bytes(self.first)
        self.target.chmod(0o755)
        self.install(self.first, code=1)
        self.target.unlink()
        self.bin.chmod(0o775)
        self.install(code=1)
        self.bin.chmod(0o755)
        for path in (self.target, self.receipt, self.backup):
            path.symlink_to("missing")
            self.install(code=1)
            self.assertTrue(path.is_symlink())
            path.unlink()

    def test_refuse_changed_files_and_corrupt_receipts(self):
        self.install(self.first)
        self.install(self.second)
        for path in (self.target, self.backup, self.receipt):
            original = path.read_bytes()
            os.link(path, self.host / "link")
            self.install(code=1)
            (self.host / "link").unlink()
            mode = path.stat().st_mode
            path.chmod(0o666)
            self.install(code=1)
            path.chmod(mode)
            for data in (b"invalid", original + b"\n", original + b"\x00"):
                path.write_bytes(data)
                self.install(self.third, code=1)
                self.assertEqual(path.read_bytes(), data)
            path.write_bytes(original)
        self.check(self.second, self.first)

    def test_locks(self):
        state = self.host / "var/lib/outpost"
        state.mkdir(mode=0o755)
        lock = state / "lock"
        os.mkfifo(lock, mode=0o600)
        self.install(code=1)
        lock.unlink()
        lock.touch(mode=0o600)
        for path in (self.host / "opt", self.bin, lock):
            fd = os.open(path, os.O_RDONLY)
            try:
                fcntl.flock(fd, fcntl.LOCK_EX)
                self.install(code=4)
            finally:
                os.close(fd)
        self.install(self.first)


if __name__ == "__main__":
    unittest.main()
