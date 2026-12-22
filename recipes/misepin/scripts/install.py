import tempfile


def apply(name, target):
    try:
        versions, files = pins()
        old = versions.get(name)
        path = SOURCE[name]
        if target is None:
            require(old)
            target = subprocess.check_output([MISE, "latest", name], text=True).strip()
            require(numbers(target) >= numbers(old))
            print(f"{name} {old}, target {target}", flush=True)
            if target == old:
                return
        elif name == "lazygit" and old:
            target = old

        PARTS.mkdir(parents=True, exist_ok=True)
        # Resolve the proposed selection in isolation before switching the live fragment.
        with tempfile.TemporaryDirectory(dir=CONFIG.parent) as stage:
            candidate = Path(stage) / "mise/conf.d" / path.name
            candidate.parent.mkdir(parents=True)
            for src, data in files.items():
                (Path(stage) / src.relative_to(CONFIG.parent)).write_bytes(data)
            content = f'[tools]\n{name} = "{target}"\n'.encode() if old != target else files[path]
            candidate.write_bytes(content)
            env = dict(os.environ, XDG_CONFIG_HOME=stage, MISE_AUTO_INSTALL="0", MISE_NO_HOOKS="1")
            subprocess.run([MISE, "install", f"{name}@{target}"], env=env, check=True)
            exe = executable(name, target)
            require(exe and shim_ready(name) and subprocess.check_output([MISE, "which", name], env=env).strip() == bytes(exe))
            if name == "go":
                require(go_version(exe) == target)
            else:
                info = subprocess.check_output([exe, "--version"], text=True)
                require(re.search(r"(?:^|[,\s])version=" + re.escape(target) + r"(?:$|[,\s])", info))
                print(info, end="")
            require(pins()[1] == files and present(candidate) and candidate.read_bytes() == content)
            if old != target:
                candidate.chmod(0o600)
                (os.replace if old else os.link)(candidate, path)
    except Exception:
        sys.exit(f"Cannot install {name}. Check the pin, mise and the requested version.")
