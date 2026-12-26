"""Offline end-to-end regression and optional benchmark. Run on macOS/Linux."""

import argparse
import json
import os
import sqlite3
import subprocess
import sys
import tempfile
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CLIENTS = (ROOT / "scan.go").read_text().split('const clients = "')[1].split('"')[0]
CLAUDE = ".claude/projects/mock/log.jsonl"
MIRROR = ".openclaw/agents/main/sessions/session.jsonl"


def write(home, path, rows):
    path = home / path
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(
        "".join(json.dumps(row, separators=(",", ":")) + "\n" for row in rows)
    )


def generate(home, count, pad):
    for i in range(count):
        thread = f"00000000-0000-4000-8000-{i:012d}"
        day = ["2026-01-31", "2026-02-01", "2026-02-25"][i % 3]

        def row(t, p, day=day):
            return dict(timestamp=day + "T16:02:01Z", type=t, payload=p)

        rows = [
            row(
                "session_meta",
                dict(
                    id=thread,
                    originator="Codex Desktop",
                    source="cli",
                    model_provider="openai",
                    cwd="/synthetic/project",
                ),
            ),
            row("turn_context", dict(turn_id="turn-1", model="gpt-5.2-codex")),
        ]
        for n in range(1, 51):
            rows.append(
                row(
                    "response_item",
                    dict(
                        type="message",
                        role="user",
                        content=[
                            dict(
                                type="input_text", text="SYNTHETIC-CONTENT" + "z" * pad
                            )
                        ],
                    ),
                )
            )

            def usage(m, index=i):
                return dict(
                    input_tokens=(1000 + index) * m,
                    cached_input_tokens=700 * m,
                    output_tokens=50 * m,
                )

            rows.append(
                row(
                    "event_msg",
                    dict(
                        type="token_count",
                        info=dict(
                            last_token_usage=usage(1), total_token_usage=usage(n)
                        ),
                    ),
                )
            )
        write(
            home,
            ".codex/sessions/rollout-" + day + "T16-02-00-" + thread + ".jsonl",
            rows,
        )
    write(
        home,
        CLAUDE,
        [
            dict(
                type="assistant",
                timestamp="2026-01-31T15:59:00Z",
                sessionId="sample",
                requestId="req_1",
                message=dict(
                    id="msg_1",
                    role="assistant",
                    model="claude-sonnet-4-6",
                    usage=dict(
                        input_tokens=200,
                        cache_creation_input_tokens=15,
                        cache_read_input_tokens=50,
                        output_tokens=80,
                    ),
                ),
            )
        ],
    )
    write(
        home,
        MIRROR,
        [
            dict(
                type="message",
                id="a",
                message=dict(
                    role="assistant",
                    model="gpt-5.2-codex",
                    provider="openai",
                    timestamp=1769875321000,
                    usage=dict(input=300, cacheRead=700, output=50),
                    idempotencyKey="codex-app-server:00000000-0000-4000-8000-000000000000:turn-1:assistant",
                    __openclaw=dict(
                        mirrorOrigin="codex-app-server",
                        mirrorIdentity="turn-1:assistant",
                    ),
                ),
            )
        ],
    )
    print(
        "bytes",
        sum(x.stat().st_size for x in home.rglob("*") if x.is_file()),
        flush=True,
    )


def comparable(report):
    # Allow for float summation order at the engine boundary.
    return sorted(
        (
            r["date"],
            r["agent"],
            r["model"],
            r["input"],
            r["read"],
            r["write"],
            r["output"],
            r.get("partial", False),
            round(r["usd"], 10) if r["usd"] else None,
        )
        for r in report["rows"]
    ), report["nights"]


def verify(root, engine, large):
    home = root / "home"
    generate(home, 800 if large else 4, 100000 if large else 100)
    trace = root / "calls"
    # New app and engine processes for every measurement. No user environment,
    # real accounts, network pricing or shared cache. Trace only the CLI filter.
    env = dict(
        HOME=str(home),
        PATH=os.environ["PATH"],
        TZ="Asia/Shanghai",
        TRACE=str(trace),
        ENGINE=str(engine),
        XDG_CACHE_HOME=str(home / ".cache"),
    )
    cache = (
        home
        / ("Library/Caches" if sys.platform == "darwin" else ".cache")
        / "AI-Usage-Receipt"
    )
    app = root / "receipt"
    subprocess.run(["go", "build", "-o", app, "."], cwd=ROOT, check=True)
    wrapper = root / "tokscale"
    wrapper.write_text('#!/bin/sh\necho "$1 $5" >> "$TRACE"\nexec "$ENGINE" "$@"\n')
    wrapper.chmod(0o700)
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

    def run(label, expected, action="check"):
        trace.write_text("")
        start = time.perf_counter()
        proc = subprocess.Popen(
            [app, "--no-open"], env=env, stdout=subprocess.PIPE, text=True
        )
        try:
            url = proc.stdout.readline().strip()
            with opener.open(url, timeout=10) as page:
                html = page.read().decode()
            ready = time.perf_counter()
            headers = {"Origin": url.rsplit("/", 2)[0], "X-Receipt": action}
            with opener.open(
                urllib.request.Request(url, data=b"", headers=headers), timeout=310
            ) as response:
                result = json.load(response)
            elapsed = time.perf_counter() - ready
        finally:
            proc.terminate()
            proc.wait()
        calls = trace.read_text().splitlines()
        size = sum(p.stat().st_size for p in cache.rglob("*") if p.is_file())
        print(
            f"{label}: html={ready - start:.4f}s post={elapsed:.4f}s bytes={size} {calls}",
            flush=True,
        )
        assert [c[6:] for c in calls if c.startswith("graph ")] == (
            [expected] if expected else []
        )
        if not expected:
            assert not calls
        if label.startswith("hot"):
            assert 'const previous={"generated"' in html
            assert len(calls) == 3
        assert "SYNTHETIC-CONTENT" not in html and str(home) not in html
        return result, elapsed

    def reference(result=None):
        start = time.perf_counter()
        out = root / "reference.html"
        subprocess.run([app, "--home", home, "--output", out], env=env, check=True)
        text = out.read_text().split("const embedded=", 1)[1]
        full = json.JSONDecoder().raw_decode(text)[0]
        if result is None:
            print(f"isolated full={time.perf_counter() - start:.4f}s", flush=True)
            return full
        assert comparable(result) == comparable(full), (
            comparable(result),
            comparable(full),
        )

    baseline = reference()
    cold, seconds = run("cold", CLIENTS)
    assert comparable(cold) == comparable(baseline)
    assert {r["agent"] for r in cold["rows"]} == {"codex", "claude"}
    assert sum(cold["nights"].values()) == (800 if large else 4) * 50
    for i in (1, 2):
        hot, elapsed = run(f"hot-{i}", CLIENTS, "scan")
        assert comparable(cold) == comparable(hot)
        if large:
            print(f"speedup={seconds / elapsed:.2f}x")
    assert comparable(run("skip", None)[0]) == comparable(cold)
    log = home / CLAUDE
    first = log.read_text()
    second = first.replace("req_1", "req_2").replace("msg_1", "msg_2")
    log.write_text(first + second)
    updated, _ = run("append", "claude")
    assert sum(r["input"] for r in updated["rows"] if r["agent"] == "claude") == 400
    reference(updated)
    if large:
        return

    # Rebuild with a test-only price change. The real source and the engine
    # stay untouched. A new rate table must invalidate even an unchanged bill.
    replacements = {}
    for table in (ROOT / "rates").glob("pricing-*.json"):
        catalog = json.loads(table.read_text())
        for model, prices in catalog["data"].items():
            if model.replace(".", "-").endswith("claude-sonnet-4-6"):
                prices["input_cost_per_token"] *= 2
        copy = root / table.name
        copy.write_text(json.dumps(catalog))
        replacements[str(table)] = str(copy)
    overlay = root / "overlay.json"
    overlay.write_text(json.dumps({"Replace": replacements}))
    subprocess.run(
        ["go", "build", "-overlay", overlay, "-o", app, "."], cwd=ROOT, check=True
    )
    repriced = run("new-rates", CLIENTS)[0]

    def cost(bill):
        return sum(r["usd"] for r in bill["rows"] if r["agent"] == "claude")

    assert cost(repriced) > cost(updated)
    reference(repriced)

    log.write_text(second)
    reference(run("rewrite", "claude")[0])
    mirror = home / MIRROR
    mirror.write_text(mirror.read_text().replace("turn-1", "another"))
    log.rename(log.with_name("rotated.jsonl"))
    multi = run("multi", "codex,openclaw,claude")[0]
    assert any(r["agent"] == "openclaw" for r in multi["rows"])
    reference(multi)

    db = home / ".local/share/opencode/opencode.db"
    db.parent.mkdir(parents=True)
    conn = sqlite3.connect(db)
    conn.execute("PRAGMA journal_mode=WAL")
    conn.execute(
        "CREATE TABLE session_message (id TEXT PRIMARY KEY, session_id TEXT, type TEXT, data TEXT)"
    )
    conn.execute(
        "CREATE TABLE session_v2 (id TEXT PRIMARY KEY, directory TEXT, title TEXT)"
    )
    conn.execute(
        "INSERT INTO session_v2 VALUES ('ses_1', '/synthetic/workspace', 'SYNTHETIC-TITLE')"
    )
    data = dict(
        model=dict(id="unlisted-model", providerID="claude-agent"),
        content=[dict(type="text", native=dict(sessionID="rotated", messageID="m1"))],
        tokens=dict(input=1, output=2, cache=dict(read=3, write=4)),
        time=dict(created=1700000000000),
    )
    conn.execute(
        "INSERT INTO session_message VALUES ('x','ses_1','assistant',?)",
        (json.dumps(data),),
    )
    conn.commit()
    added = run("new-db", "claude,opencode")[0]
    assert any(r["agent"] == "opencode" and r["usd"] is None for r in added["rows"])
    assert not any(r["agent"] == "claude" for r in added["rows"])
    shards = b"".join(path.read_bytes() for path in (cache / "parser").rglob("*.bin"))
    assert b"SYNTHETIC-TITLE" in shards and b"/synthetic/workspace" in shards
    assert b"SYNTHETIC-CONTENT" not in shards
    saved = (cache / "usage-v2.json").read_bytes()
    assert b"SYNTHETIC-TITLE" not in saved and b"/synthetic/workspace" not in saved
    reference(added)
    conn.execute("DELETE FROM session_message")
    conn.commit()
    deleted = run("wal-delete", "claude,opencode")[0]
    assert any(r["agent"] == "claude" for r in deleted["rows"])
    reference(deleted)
    conn.close()
    db.unlink()
    log.with_name("rotated.jsonl").unlink()
    reference(run("delete", "claude,opencode")[0])
    reference(run("repeat", CLIENTS, "scan")[0])
    shard = next((cache / "parser").rglob("*.bin"))
    shard.write_bytes(b"broken")
    reference(run("bad-shard", CLIENTS)[0])
    (cache / "usage-v2.json").write_text("{")
    reference(run("bad-snapshot", CLIENTS)[0])
    keep = cache / "other"
    keep.write_text("untouched")
    run("clear", None, "clear")
    assert keep.exists() and mirror.exists() and not (cache / "parser").exists()
    assert not (cache / "usage-v2.json").exists()
    reference(run("rebuild", CLIENTS)[0])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("engine", type=Path)
    parser.add_argument(
        "--large", action="store_true", help="generate ~4 GB of synthetic logs"
    )
    args = parser.parse_args()
    if sys.platform not in ("darwin", "linux"):
        parser.error("Isolated HOME and shell tracing require macOS or Linux")
    with tempfile.TemporaryDirectory() as temp:
        verify(Path(temp), args.engine.resolve(strict=True), args.large)
