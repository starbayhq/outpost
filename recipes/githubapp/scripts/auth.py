
import base64
import datetime
from http.client import HTTPSConnection
import json
import pwd
import time

PRIVATE = f"{OWNER}/{REPO}"
MARKER = f"outpost github-app {SLUG} {PRIVATE}\n".encode()
WRITE = {"contents": "write"}
METADATA = {"metadata": "read"}


def parse(data):
    require(data.startswith(MARKER))
    app_id, pem = data[len(MARKER):].split(b"\n", 1)
    require(re.fullmatch(rb"[1-9][0-9]{0,18}", app_id))
    require(re.fullmatch(rb"-----BEGIN (RSA PRIVATE KEY|PRIVATE KEY)-----\r?\n"
                         rb"[a-zA-Z0-9+/=\r\n]+\n-----END \1-----\r?\n?", pem))
    return int(app_id), pem


def b64(data):
    return base64.urlsafe_b64encode(data).rstrip(b"=")


def jwt(app_id, pem):
    now = int(time.time())
    claims = json.dumps({"iat": now - 60, "exp": now + 480, "iss": app_id}).encode()
    message = b64(b'{"alg":"RS256","typ":"JWT"}') + b"." + b64(claims)
    # Neither the message nor the key travels in argv or the environment.
    with os.fdopen(os.memfd_create("key"), "wb") as key:
        key.write(pem)
        key.flush()
        fd = key.fileno()
        sig = subprocess.run(["/usr/bin/openssl", "dgst", "-sha256", "-binary",
                              "-passin", "pass:", "-sign", f"/proc/self/fd/{fd}"],
                             pass_fds=(fd,), input=message, env={}, check=True, timeout=10,
                             stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout
    return (message + b"." + b64(sig)).decode("ascii")


def unique(pairs):
    result = dict(pairs)
    require(len(result) == len(pairs))
    return result


def github(auth, path, payload=None):
    # No proxy, pagination or redirect handling. Require the exact response.
    conn = HTTPSConnection("api.github.com", timeout=15)
    try:
        headers = {"User-Agent": "starbay-outpost", "Authorization": "Bearer " + auth,
                   "Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2026-03-10"}
        if payload is None:
            conn.request("GET", path, headers=headers)
        else:
            headers["Content-Type"] = "application/json"
            conn.request("POST", path, json.dumps(payload), headers)
        response = conn.getresponse()
        require(response.status == (200 if payload is None else 201) and not response.getheader("Link"))
        data = response.read((2 << 20) + 1)
        require(len(data) <= 2 << 20)
        return json.loads(data, object_pairs_hook=unique)
    finally:
        conn.close()


def number(value):
    require(type(value) is int and value > 0)
    return value


def account(user):
    require(user["type"] == "User" and user["login"] == OWNER)
    return number(user["id"])


def repository(repos, owner_id):
    require(type(repos) is list and len(repos) == 1)
    repo = repos[0]
    require(repo["full_name"] == PRIVATE and repo["name"] == REPO
            and account(repo["owner"]) == owner_id and repo["private"] is True
            and repo["fork"] is False and repo.get("visibility", "private") == "private"
            and not repo.get("parent") and not repo.get("source"))
    return number(repo["id"])


def access(data):
    app_id, pem = parse(data)
    bearer = jwt(app_id, pem)
    app = github(bearer, "/app")
    require(number(app["id"]) == app_id and app["slug"] == SLUG
            and app["permissions"] in (WRITE, WRITE | METADATA)
            and number(app.get("installations_count", 1)) == 1)
    owner_id = account(app["owner"])
    installation, = github(bearer, "/app/installations?per_page=2")
    require(number(installation["app_id"]) == app_id and installation["app_slug"] == SLUG
            and account(installation["account"]) == owner_id
            and number(installation["target_id"]) == owner_id and installation["target_type"] == "User"
            and installation["suspended_at"] is None and installation["repository_selection"] == "selected"
            and installation["permissions"] in (WRITE, WRITE | METADATA))
    path = f"/app/installations/{number(installation['id'])}/access_tokens"

    def issue(permissions, **scope):
        result = github(bearer, path, {"permissions": permissions, **scope})
        require(result["permissions"] in (permissions, permissions | METADATA)
                and result.get("repository_selection", "selected") == "selected")
        expires = datetime.datetime.strptime(result["expires_at"], "%Y-%m-%dT%H:%M:%SZ")
        remaining = expires.replace(tzinfo=datetime.timezone.utc).timestamp() - time.time()
        require(0 < remaining <= 3900 and re.fullmatch(r"ghs_[A-Za-z0-9._-]{36,8192}", result["token"]))
        if "repositories" in result or scope:
            repo_id = repository(result["repositories"], owner_id)
            require(not scope or scope["repository_ids"] == [repo_id])
        return result["token"]

    # Filtering by repository up front would conceal a wider installation.
    probe = issue(METADATA)
    listing = github(probe, "/installation/repositories?per_page=2")
    require(number(listing["total_count"]) == 1)
    repo_id = repository(listing["repositories"], owner_id)
    return issue(WRITE, repository_ids=[repo_id])


def developer_access():
    home = developer_home(Path(pwd.getpwuid(os.geteuid()).pw_dir))
    path = home / CREDENTIAL
    return access(read_file(path, credential_info(path)))
