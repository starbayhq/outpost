"""Hold a real T3 Code and Codex turn across a server restart in scenario 14."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import subprocess
from threading import Event, Thread
import time


requested, release = Event(), Event()


class Model(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        if self.path != "/v1/responses" or "Authorization" in self.headers:
            self.send_error(400)
            return
        self.rfile.read(int(self.headers["Content-Length"]))
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()

        def emit(event, **fields):
            data = json.dumps(dict(type=event, **fields))
            self.wfile.write(f"event: {event}\ndata: {data}\n\n".encode())

        try:
            emit("response.created", response=dict(id="resp_fixture"))
            requested.set()
            if release.wait(90):
                emit("response.output_item.done", item=dict(id="msg_fixture", type="message",
                     role="assistant", content=[dict(type="output_text", text="fixture finished")]))
                emit("response.completed", response=dict(id="resp_fixture", status="completed"))
        except ConnectionError:
            # The first Codex process disconnects when its server stops.
            pass


def run(*args):
    # Keep CLI output, including any session details, off the serial console.
    return subprocess.run(args, check=True, capture_output=True, timeout=30).stdout


def snapshot():
    report = json.loads(run("starbay-outpost", "info", "--json"))
    assert report["complete"] and report["trusted_inputs"] and report["jobs_status"] == "available"
    return report["maintenance"], report["jobs"]


def maintenance(active):
    m, jobs = snapshot()
    assert m["active_jobs"] == active and m["t3_agent_slice"] == "populated" and m["work"] == "busy"
    assert run("systemctl", "--user", "list-units", "--no-legend", "--state=active", "t3code-codex-*.scope")
    return jobs


def check():
    project = Path.home() / "projects" / "trial"
    run("git", "init", "-q", "-b", "main", project)
    run("t3", "project", "add", project)
    start = json.loads(run("t3", "thread", "start", project, "fixture request", "--title", "Fixture",
                           "--provider", "codex", "--model", "gpt-6.2-sol", "--json"))
    thread = start["threadId"]

    def reconnect():
        result = json.loads(run("t3", "thread", "show", thread, "--json"))
        assert result["thread"]["threadId"] == thread and not result["error"]
        return result

    # The launch client has exited. The agent alone must make the report busy.
    assert requested.wait(30)
    first = reconnect()["thread"]
    assert first["status"] == "running" and first["activeRunId"] == start["runId"]
    assert maintenance(0) == []
    assert b"T3 agent processes present" in run("starbay-outpost", "info", "--no-color")
    job = json.loads(run("outpost-job", "start", "trial", "--timeout", "90", "--json", "--", "sleep", "75"))
    assert maintenance(1)[0]["job_id"] == job["job_id"]
    assert b"active jobs" in run("starbay-outpost", "info", "--no-color")
    run("outpost-job", "stop", "trial", "--expect-id", job["job_id"], "--json")
    assert maintenance(0) == []
    assert reconnect()["thread"]["activeRunId"] == first["activeRunId"]
    print("PASS T3 disconnect and job interruption", flush=True)

    run("systemctl", "--user", "stop", "outpost-t3code.service")
    requested.clear()
    run("systemctl", "--user", "start", "outpost-t3code.service")
    assert requested.wait(30)
    resumed = reconnect()["thread"]
    assert resumed["status"] == "running" and resumed["activeRunId"] != first["activeRunId"]
    assert maintenance(0) == []
    release.set()
    for _ in range(20):
        result = reconnect()
        if result["thread"]["status"] == "completed":
            break
        time.sleep(0.25)
    assert result["thread"]["status"] == "completed"
    assert result["thread"]["latestRunId"] == resumed["activeRunId"]
    assert [m["text"] for m in result["messages"] if m["role"] == "assistant"] == ["fixture finished"]
    print("PASS T3 restart and continuation", flush=True)
    # T3 can retain a shared Codex process after the last turn has settled.
    m, jobs = snapshot()
    assert jobs == [] and m["active_jobs"] == 0
    expected = {"populated": "busy", "empty": "no_activity_observed", "unknown": "unknown"}
    assert m["work"] == expected[m["t3_agent_slice"]]
    print("T3 after completion:", m["t3_agent_slice"], m["work"], flush=True)


if __name__ == "__main__":
    assert os.geteuid() != 0 and Path.home() == Path("/home/dev")
    assert Path("/etc/outpost-it-machine").read_text().startswith("outpost-it-")
    os.chdir(Path.home())
    os.umask(0o077)
    with ThreadingHTTPServer(("127.0.0.1", 0), Model) as server:
        with Path(".codex/config.toml").open("x") as config:
            config.write(f'''model_provider = "fixture"
[model_providers.fixture]
name = "Local fixture"
base_url = "http://127.0.0.1:{server.server_port}/v1"
wire_api = "responses"
requires_openai_auth = false
''')
        Thread(target=server.serve_forever, daemon=True).start()
        check()
