"""macOS integration test. Run with a freshly built CLI as the only argument."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
from urllib.error import HTTPError
from urllib.request import build_opener, ProxyHandler, Request


def exercise(home, start):
    directory = home / "code/demo/node_modules"
    directory.mkdir(parents=True)
    (directory.parent / "package.json").write_text("{}")
    script = home / "vite.py"
    script.write_text("""
import signal, sys, time, subprocess
if 'ignore' in sys.argv:
    child = subprocess.Popen(['/bin/sleep', '90'])
    print(child.pid, flush=True)
    signal.signal(signal.SIGTERM, signal.SIG_IGN)
if 'write' in sys.argv:
    def finish(*args):
        open('.env', 'w').close()
        sys.exit(0)
    signal.signal(signal.SIGTERM, finish)
print('ready', flush=True)
time.sleep(120)
""")
    server = start([str(Path(sys.argv[1]).resolve()), "web", "--addr", "127.0.0.1:0"], home)
    url = server.stdout.readline().strip()
    assert url.startswith("http://127.0.0.1:")
    http = build_opener(ProxyHandler({}))
    boot = http.open(url + "/boot.js").read().decode()
    token = json.loads(boot.split("=", 1)[1].strip().rstrip(";"))["token"]

    def call(route, body=None, expected=200):
        data = None if body is None else json.dumps(body).encode()
        req = Request(url + "/api/" + route, data, {
            "Origin": url, "Content-Type": "application/json", "X-AJK-Token": token})
        try:
            response = http.open(req, timeout=60)
        except HTTPError as error:
            response = error
        raw = response.read()
        assert b"FAKE_SECRET" not in raw
        assert response.code == expected, (route, response.code, raw[:120])
        return json.loads(raw)

    def fixture(mode):
        proc = start([sys.executable, str(script), mode, "--token=FAKE_SECRET"], directory)
        expected = {proc.pid}
        if mode == "ignore":
            expected.add(int(proc.stdout.readline()))
        assert proc.stdout.readline().strip() == "ready"
        call("scan", {})
        while call("progress")["scan"]["status"] == "running":
            time.sleep(0.1)
        result = call("state")["result"]
        item = next(i for i in result["items"] if i["path"] == str(directory))
        q = dict(scanId=result["scanId"], id=item["id"])
        holders = call("holders", q)["holders"]
        assert {h["pid"] for h in holders} == expected
        assert holders[0]["canStop"]
        return proc, dict(q, holders=holders)

    other = start(["/bin/sleep", "180"], home)
    proc, q = fixture("ignore")
    h = q["holders"][0]
    assert call("stop", dict(q, force=True), 409)["code"] == "not_asked"
    for bad in (dict(h, started="0"), dict(h, pid=other.pid)):
        assert call("stop", dict(q, holders=[bad]), 409)["code"] == "holders_changed"
    pending = call("stop", q)
    assert pending["status"] == "alive"
    assert len(pending["alive"]) == 2, "child stopped before its parent"
    assert call("stop", dict(q, force=True))["status"] == "free"
    proc.wait(timeout=5)
    assert other.poll() is None and directory.exists()
    plan = call("plan", dict(scanId=q["scanId"], ids=[q["id"]]))
    call("clean", dict(planId=plan["planId"]))
    while call("progress")["run"]["status"] == "running":
        time.sleep(0.1)
    assert not directory.exists()

    directory = directory.parent / ".next"
    directory.mkdir()
    proc, q = fixture("write")
    result = call("stop", q)
    assert result["status"] == "free" and "密钥" in result["protected"], result
    assert (directory / ".env").exists()
    for path in (home / "CACHE").rglob("*.json"):
        assert b"FAKE_SECRET" not in path.read_bytes()


if __name__ == "__main__":
    if sys.platform != "darwin" or not __debug__:
        sys.exit("requires macOS and Python assertions")
    with tempfile.TemporaryDirectory() as tmp:
        home = Path(tmp).resolve()
        env = dict(os.environ, HOME=str(home))
        for key in ("STATE", "CACHE", "CONFIG", "DATA"):
            env[f"XDG_{key}_HOME"] = str(home / key)
        children = []

        def start(args, cwd):
            child = subprocess.Popen(args, cwd=cwd, env=env, stdout=subprocess.PIPE, text=True)
            children.append(child)
            return child

        try:
            exercise(home, start)
            print("holder checks passed")
        finally:
            for child in children:
                if child.poll() is None:
                    child.kill()
                child.wait()
