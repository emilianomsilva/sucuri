#!/usr/bin/env python3
"""Benchmark the LVGL sidecar against the Qt frontend (Go and Goose backends).

Measures:
- clean CMake build time (with --build) and produced binary sizes;
- idle process-tree RSS (main process + spawned bridge/worker helpers);
- feature latency: first listing, navigation/listing, text preview, search,
  and PTY command round-trip over each frontend's backend protocol path.

The Qt frontend binaries are optional; pass --qt-build pointing to a CMake
build directory that produced ``sucuri``/``libsucuri_ui.so``/
``libsucuri_core.so`` (and optionally --qt-prefix for a non-system Qt SDK).

Usage:
  python3 tools/benchmark_frontends.py
  python3 tools/benchmark_frontends.py --build --qt-build /path/to/qt-build \
      --qt-prefix /path/to/qt-prefix --json /tmp/bench.json
"""
from __future__ import annotations

import argparse
import json
import os
import queue
import shutil
import signal
import statistics
import struct
import subprocess
import sys
import tempfile
import threading
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TIMEOUT = 12.0


def frame(rid: str, method: str, params: dict) -> bytes:
    data = json.dumps(
        {"type": "request", "id": rid, "method": method, "params": params},
        separators=(",", ":"),
    ).encode()
    return struct.pack(">I", len(data)) + data


class ProtoClient:
    """Minimal threaded Protocol v1 client used for bridge and worker probes."""

    def __init__(self, cmd: list[str], env: dict[str, str], cwd: str | None = None):
        self.p = subprocess.Popen(
            cmd,
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            env=env,
            cwd=cwd,
            start_new_session=True,
        )
        self.lock = threading.Lock()
        self.write_lock = threading.Lock()
        self.cond = threading.Condition(self.lock)
        self.responses: dict[str, dict] = {}
        self.events: list[dict] = []
        self.closed = False
        self.seq = 0
        self.reader = threading.Thread(target=self._read_loop, daemon=True)
        self.reader.start()

    def _read_loop(self) -> None:
        stream = self.p.stdout
        assert stream is not None
        while True:
            hdr = stream.read(4)
            if len(hdr) < 4:
                with self.cond:
                    self.closed = True
                    self.cond.notify_all()
                return
            (size,) = struct.unpack(">I", hdr)
            payload = stream.read(size)
            try:
                fr = json.loads(payload)
            except Exception:
                fr = {"type": "bad", "raw": payload[:200].decode("utf-8", "replace")}
            with self.cond:
                if fr.get("type") == "event":
                    self.events.append(fr)
                else:
                    self.responses[str(fr.get("id", ""))] = fr
                self.cond.notify_all()

    def request(self, method: str, params: dict, timeout: float = TIMEOUT) -> dict:
        self.seq += 1
        rid = str(self.seq)
        with self.write_lock:
            self.p.stdin.write(frame(rid, method, params))
            self.p.stdin.flush()
        deadline = time.time() + timeout
        with self.cond:
            while rid not in self.responses:
                rem = deadline - time.time()
                if rem <= 0:
                    return {"error": {"code": "timeout"}}
                if self.closed:
                    return {"error": {"code": "closed"}}
                self.cond.wait(rem)
            return self.responses.pop(rid)

    def send_only(self, method: str, params: dict) -> str:
        self.seq += 1
        rid = str(self.seq)
        with self.write_lock:
            self.p.stdin.write(frame(rid, method, params))
            self.p.stdin.flush()
        return rid

    def mark(self) -> int:
        with self.cond:
            return len(self.events)

    def wait_event(self, name: str, pred=None, start: int = 0, timeout: float = TIMEOUT):
        deadline = time.time() + timeout
        with self.cond:
            while True:
                for ev in self.events[start:]:
                    if ev.get("event") == name and (pred is None or pred(ev.get("params", {}))):
                        return ev
                rem = deadline - time.time()
                if rem <= 0:
                    return None
                if self.closed:
                    return None
                self.cond.wait(rem)

    def stop(self) -> None:
        try:
            self.request("protocol.shutdown", {}, timeout=2)
        except Exception:
            pass
        try:
            self.p.kill()
        except Exception:
            pass
        try:
            self.p.wait(timeout=2)
        except Exception:
            pass


def pct(values: list[float], p: float) -> float:
    if not values:
        return 0.0
    vals = sorted(values)
    idx = min(len(vals) - 1, int(round((len(vals) - 1) * p)))
    return vals[idx]


def make_fixture(base: Path) -> dict[str, Path]:
    home = base / "home"
    a = home / "alpha"
    b = home / "beta"
    for d in (a, b):
        d.mkdir(parents=True, exist_ok=True)
    for i in range(40):
        (a / f"file-{i:02d}.txt").write_text(f"alpha {i}\n", encoding="utf-8")
    for i in range(40):
        (b / f"beta-{i:02d}.txt").write_text(f"beta {i}\n", encoding="utf-8")
    text = a / "preview.txt"
    text.write_text("line one\nneedle benchmark token\nline three\n", encoding="utf-8")
    return {"home": home, "a": a, "b": b, "text": text}


def base_env(base: Path, fixture: dict[str, Path]) -> dict[str, str]:
    env = os.environ.copy()
    env.update(
        {
            "HOME": str(fixture["home"]),
            "XDG_CONFIG_HOME": str(base / "config"),
            "XDG_DATA_HOME": str(base / "data"),
            "XDG_CACHE_HOME": str(base / "cache"),
            "SUCURI_ASSETS_DIR": str(ROOT / "assets"),
        }
    )
    return env


def bench_bridge(bridge: str, fixture: dict[str, Path]) -> dict:
    with tempfile.TemporaryDirectory(prefix="sucuri-bench-bridge-") as td:
        base = Path(td)
        env = base_env(base, fixture)
        t0 = time.perf_counter()
        c = ProtoClient([bridge], env, str(ROOT))
        hello = c.request("protocol.hello", {"protocol_version": 1})
        init = c.request("bridge.init", {"initial_path": str(fixture["a"])})
        ev = c.wait_event("bridge.entries", lambda p: p.get("path") == str(fixture["a"]))
        first_ms = (time.perf_counter() - t0) * 1000.0
        res = {
            "first_listing_ms": first_ms if ev else None,
            "hello_ok": hello.get("result", {}).get("bridge") == "sucuri-bridge",
            "init_ok": init.get("result", {}).get("accepted") is True,
        }
        # Navigation / listing throughput.
        nav = []
        for i in range(24):
            target = fixture["a"] if i % 2 == 0 else fixture["b"]
            start = c.mark()
            t = time.perf_counter()
            c.send_only(
                "ui.navigate",
                {"pane_id": "pane-1", "tab_id": "tab-1", "path": str(target), "opts": {}},
            )
            ev = c.wait_event("bridge.entries", lambda p, tgt=str(target): p.get("path") == tgt, start)
            if ev is not None:
                nav.append((time.perf_counter() - t) * 1000.0)
        res["navigate_ms_p50"] = statistics.median(nav) if nav else None
        res["navigate_ms_p95"] = pct(nav, 0.95) if nav else None
        # Text preview.
        prev = []
        for _ in range(8):
            start = c.mark()
            t = time.perf_counter()
            c.send_only("ui.request_preview", {"path": str(fixture["text"])})
            ev = c.wait_event("bridge.preview_text", lambda p: p.get("path") == str(fixture["text"]), start)
            if ev is not None:
                prev.append((time.perf_counter() - t) * 1000.0)
        res["preview_text_ms_p50"] = statistics.median(prev) if prev else None
        # Search.
        searches = []
        for i in range(3):
            jid = f"bench-search-{i}"
            start = c.mark()
            t = time.perf_counter()
            c.send_only(
                "ui.search_start",
                {"job_id": jid, "root": str(fixture["home"]), "query": "needle", "mode": "content", "recursive": True},
            )
            ev = c.wait_event("bridge.search_batch", lambda p, j=jid: p.get("job_id") == j and p.get("done"), start)
            if ev is not None:
                searches.append((time.perf_counter() - t) * 1000.0)
        res["search_ms_p50"] = statistics.median(searches) if searches else None
        # PTY round trip.
        marker = "sucuri_bench_marker_91"
        c.request("ui.pty_open", {"session_id": "bench", "cols": 80, "rows": 24, "cwd": str(fixture["a"])})
        start = c.mark()
        t = time.perf_counter()
        c.send_only("ui.pty_input", {"session_id": "bench", "data": f"echo {marker}\n"})
        ev = c.wait_event("bridge.pty_data", lambda p: marker in p.get("chunk", ""), start, timeout=8)
        res["pty_echo_ms"] = (time.perf_counter() - t) * 1000.0 if ev is not None else None
        c.stop()
        return res


def bench_worker(worker: str, fixture: dict[str, Path]) -> dict:
    with tempfile.TemporaryDirectory(prefix="sucuri-bench-worker-") as td:
        base = Path(td)
        env = base_env(base, fixture)
        res: dict = {}
        # Startup + first listing via fs worker.
        t0 = time.perf_counter()
        fs = ProtoClient([worker, "fs"], env, str(ROOT))
        hello = fs.request("protocol.hello", {"protocol_version": 1})
        first = fs.request("fs.list", {"path": str(fixture["a"]), "opts": {}})
        res["first_listing_ms"] = (time.perf_counter() - t0) * 1000.0 if "result" in first else None
        res["hello_ok"] = "result" in hello
        # Listing latency.
        nav = []
        for i in range(24):
            target = fixture["a"] if i % 2 == 0 else fixture["b"]
            t = time.perf_counter()
            r = fs.request("fs.list", {"path": str(target), "opts": {}})
            if "result" in r:
                nav.append((time.perf_counter() - t) * 1000.0)
        res["navigate_ms_p50"] = statistics.median(nav) if nav else None
        res["navigate_ms_p95"] = pct(nav, 0.95) if nav else None
        # Text read latency.
        prev = []
        for _ in range(12):
            t = time.perf_counter()
            r = fs.request("fs.read_text", {"path": str(fixture["text"]), "maxBytes": 65536})
            if "result" in r:
                prev.append((time.perf_counter() - t) * 1000.0)
        res["preview_text_ms_p50"] = statistics.median(prev) if prev else None
        fs.stop()
        # Search worker.
        searches = []
        try:
            sw = ProtoClient([worker, "search"], env, str(ROOT))
            sw.request("protocol.hello", {"protocol_version": 1})
            for i in range(3):
                jid = f"wsearch-{i}"
                start = sw.mark()
                t = time.perf_counter()
                sw.send_only(
                    "search.start",
                    {"job_id": jid, "root": str(fixture["home"]), "query": "needle", "mode": "content", "recursive": True},
                )
                ev = sw.wait_event(
                    "search.batch",
                    lambda p, j=jid: p.get("job_id", j) == j and (p.get("done") is True or p.get("state") == "done"),
                    start,
                )
                if ev is not None:
                    searches.append((time.perf_counter() - t) * 1000.0)
            sw.stop()
        except Exception:
            pass
        res["search_ms_p50"] = statistics.median(searches) if searches else None
        # PTY round trip (worker startup included, matching on-demand module spawn).
        pty_ms = None
        try:
            marker = "sucuri_bench_marker_91"
            t = time.perf_counter()
            pw = ProtoClient([worker, "pty"], env, str(ROOT))
            pw.request("protocol.hello", {"protocol_version": 1})
            pw.request("pty.open", {"id": "bench", "session_id": "bench", "cols": 80, "rows": 24, "cwd": str(fixture["a"])})
            start = pw.mark()
            pw.send_only("pty.write", {"id": "bench", "session_id": "bench", "data": f"echo {marker}\n"})
            ev = pw.wait_event("pty.data", lambda p: marker in p.get("chunk", ""), start, timeout=8)
            if ev is not None:
                pty_ms = (time.perf_counter() - t) * 1000.0
            pw.stop()
        except Exception:
            pass
        res["pty_echo_ms"] = pty_ms
        return res


def process_tree(root_pid: int) -> list[int]:
    children: dict[int, list[int]] = {}
    for entry in os.listdir("/proc"):
        if not entry.isdigit():
            continue
        pid = int(entry)
        try:
            stat = Path(f"/proc/{pid}/stat").read_text()
            # comm may contain spaces/parens; ppid follows the final ')'
            after = stat.rsplit(")", 1)[1].split()
            ppid = int(after[1])
        except Exception:
            continue
        children.setdefault(ppid, []).append(pid)
    out, stack = [], [root_pid]
    while stack:
        pid = stack.pop()
        if os.path.exists(f"/proc/{pid}"):
            out.append(pid)
            stack.extend(children.get(pid, []))
    return out


def rss_kb(pid: int) -> int:
    try:
        for line in Path(f"/proc/{pid}/status").read_text().splitlines():
            if line.startswith("VmRSS:"):
                return int(line.split()[1])
    except Exception:
        pass
    return 0


def pss_kb(pid: int) -> int:
    try:
        for line in Path(f"/proc/{pid}/smaps_rollup").read_text().splitlines():
            if line.startswith("Pss:"):
                return int(line.split()[1])
    except Exception:
        pass
    return 0


def measure_rss(cmd: list[str], env: dict[str, str], fixture: dict[str, Path], samples: int = 5) -> dict:
    with tempfile.TemporaryDirectory(prefix="sucuri-bench-rss-") as td:
        base = Path(td)
        e = base_env(base, fixture)
        e.update(env)
        proc = subprocess.Popen(
            cmd + [str(fixture["a"])],
            env=e,
            cwd=str(ROOT),
            stdout=subprocess.DEVNULL,
            stderr=subprocess.PIPE,
            start_new_session=True,
        )
        try:
            time.sleep(2.5)
            if proc.poll() is not None:
                err = proc.stderr.read().decode("utf-8", "replace") if proc.stderr else ""
                return {"error": f"exited rc={proc.returncode}: {err[:200]}"}
            vals, pss_vals, procs = [], [], 0
            for _ in range(samples):
                pids = process_tree(proc.pid)
                procs = max(procs, len(pids))
                vals.append(sum(rss_kb(p) for p in pids))
                pss_vals.append(sum(pss_kb(p) for p in pids))
                time.sleep(0.25)
            pids = process_tree(proc.pid)
            names = []
            for p in pids:
                try:
                    names.append(Path(f"/proc/{p}/comm").read_text().strip())
                except Exception:
                    pass
            return {
                "rss_mb_avg": round(statistics.mean(vals) / 1024.0, 2),
                "rss_mb_max": round(max(vals) / 1024.0, 2),
                "pss_mb_avg": round(statistics.mean(pss_vals) / 1024.0, 2),
                "processes": procs,
                "process_names": sorted(set(names)),
            }
        finally:
            try:
                os.killpg(proc.pid, signal.SIGTERM)
            except Exception:
                pass
            try:
                proc.wait(timeout=2)
            except Exception:
                try:
                    os.killpg(proc.pid, signal.SIGKILL)
                except Exception:
                    pass
                try:
                    proc.wait(timeout=2)
                except Exception:
                    pass


def build_sizes(args) -> dict:
    def fsize(p: str | Path) -> int:
        try:
            return Path(p).stat().st_size
        except OSError:
            return 0

    lvgl_files = {
        "sucuri-lvgl": fsize(Path(args.build) / "sucuri-lvgl"),
        "sucuri-bridge": fsize(args.bridge),
    }
    qt_front = {
        "sucuri": fsize(Path(args.qt_build) / "sucuri") if args.qt_build else 0,
        "libsucuri_ui.so": fsize(Path(args.qt_build) / "libsucuri_ui.so") if args.qt_build else 0,
        "libsucuri_core.so": fsize(Path(args.qt_build) / "libsucuri_core.so") if args.qt_build else 0,
    }
    go_worker = fsize(args.go_worker)
    goose_worker = fsize(args.goose_worker)
    qt_bundle = sum(qt_front.values())
    return {
        "lvgl": {
            "files": lvgl_files,
            "total_bytes": sum(lvgl_files.values()),
            "total_mb": round(sum(lvgl_files.values()) / (1024 * 1024), 2),
        },
        "qt_go": {
            "frontend": qt_front,
            "backend": {"sucuri-worker": go_worker},
            "total_bytes": qt_bundle + go_worker,
            "total_mb": round((qt_bundle + go_worker) / (1024 * 1024), 2),
        },
        "qt_goose": {
            "frontend": qt_front,
            "backend": {"sucuri-worker": goose_worker},
            "total_bytes": qt_bundle + goose_worker,
            "total_mb": round((qt_bundle + goose_worker) / (1024 * 1024), 2),
        },
    }


def timed(cmd: list[str], env: dict[str, str] | None = None, cwd: str | None = None) -> float:
    t0 = time.perf_counter()
    p = subprocess.run(cmd, env=env, cwd=cwd, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    elapsed = time.perf_counter() - t0
    if p.returncode != 0:
        raise RuntimeError(f"command failed ({p.returncode}): {' '.join(cmd)}\n{p.stderr.decode('utf-8','replace')[-1000:]}")
    return elapsed


def measure_builds(args) -> dict:
    result: dict = {}
    cmake = args.cmake
    jobs = str(args.jobs)
    tmp = Path(tempfile.mkdtemp(prefix="sucuri-bench-build-", dir="/tmp/opencode" if Path("/tmp/opencode").is_dir() else None))
    try:
        # LVGL sidecar clean configure/build.
        lvgl_build = tmp / "lvgl"
        cfg = [
            cmake, "-S", str(ROOT), "-B", str(lvgl_build),
            "-DCMAKE_BUILD_TYPE=Release", "-DSUCURI_BUILD_QT=OFF",
            f"-DSUCURI_LVGL_DIR={args.lvgl_dir}",
        ]
        cfg_s = timed(cfg)
        build_s = timed([cmake, "--build", str(lvgl_build), "--target", "sucuri_lvgl_sidecar", "-j", jobs])
        result["lvgl"] = {"configure_s": round(cfg_s, 2), "build_s": round(build_s, 2), "total_s": round(cfg_s + build_s, 2)}
        # Qt frontend clean configure/build (Go or Goose share the same UI).
        if args.qt_build_cmake:
            qt_build = tmp / "qt"
            cfg = [
                cmake, "-S", str(ROOT), "-B", str(qt_build),
                "-DCMAKE_BUILD_TYPE=Release", "-DSUCURI_BUILD_LVGL=OFF",
                "-DSUCURI_BUILD_QT=ON",
            ]
            if args.qt_prefix:
                cfg.append(f"-DCMAKE_PREFIX_PATH={args.qt_prefix}/usr/lib/x86_64-linux-gnu/cmake")
                cfg.append(f"-DQt6_DIR={args.qt_prefix}/usr/lib/x86_64-linux-gnu/cmake/Qt6")
            cfg_s = timed(cfg)
            build_s = timed([cmake, "--build", str(qt_build), "--target", "sucuri", "sucuri_ui", "sucuri_core", "-j", jobs])
            result["qt_frontend"] = {"configure_s": round(cfg_s, 2), "build_s": round(build_s, 2), "total_s": round(cfg_s + build_s, 2)}
    finally:
        shutil.rmtree(tmp, ignore_errors=True)
    return result


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--build", default=str(ROOT / "build"))
    ap.add_argument("--bridge", default=str(ROOT / "build/backend/go/sucuri-bridge"))
    ap.add_argument("--go-worker", default=str(ROOT / "build/backend/go/sucuri-worker"))
    ap.add_argument("--goose-worker", default=str(ROOT / "build/backend/goose/sucuri-worker"))
    ap.add_argument("--qt-build", default=str(ROOT / "build"))
    ap.add_argument("--qt-prefix", default="")
    ap.add_argument("--displays", default=os.environ.get("DISPLAY", ":0"))
    ap.add_argument("--json", default="")
    ap.add_argument("--clean-build", action="store_true", help="measure a clean CMake build in temporary directories")
    ap.add_argument("--qt-build-cmake", action="store_true", help="also configure/build Qt from clean tree (requires Qt SDK)")
    ap.add_argument("--cmake", default="cmake")
    ap.add_argument("--lvgl-dir", default="/home/emiliano/github/shapeshifter/vendor/lvgl")
    ap.add_argument("--jobs", type=int, default=os.cpu_count() or 4)
    ap.add_argument("--skip-rss", action="store_true")
    args = ap.parse_args()

    results: dict = {"sizes": build_sizes(args)}
    if args.clean_build:
        results["build"] = measure_builds(args)
    with tempfile.TemporaryDirectory(prefix="sucuri-bench-data-") as td:
        fixture = make_fixture(Path(td))
        if Path(args.bridge).exists():
            results["bridge"] = bench_bridge(args.bridge, fixture)
        if Path(args.go_worker).exists():
            results["go_worker"] = bench_worker(args.go_worker, fixture)
        if Path(args.goose_worker).exists():
            results["goose_worker"] = bench_worker(args.goose_worker, fixture)
        if not args.skip_rss:
            lvgl = Path(args.build) / "sucuri-lvgl"
            if lvgl.exists() and Path(args.bridge).exists():
                results["rss_lvgl"] = measure_rss(
                    [str(lvgl)],
                    {
                        "SUCURI_BRIDGE": args.bridge,
                        "DISPLAY": args.displays,
                    },
                    fixture,
                )
            qt_bin = Path(args.qt_build) / "sucuri"
            if qt_bin.exists():
                ld = str(Path(args.qt_build))
                if args.qt_prefix:
                    ld += ":" + str(Path(args.qt_prefix) / "usr/lib/x86_64-linux-gnu")
                if os.environ.get("LD_LIBRARY_PATH"):
                    ld += ":" + os.environ["LD_LIBRARY_PATH"]
                qt_common = {"LD_LIBRARY_PATH": ld, "DISPLAY": args.displays, "QT_QPA_PLATFORM": "offscreen"}
                if Path(args.go_worker).exists():
                    results["rss_qt_go"] = measure_rss(
                        [str(qt_bin)], {**qt_common, "SUCURI_WORKER": args.go_worker}, fixture
                    )
                if Path(args.goose_worker).exists():
                    results["rss_qt_goose"] = measure_rss(
                        [str(qt_bin)], {**qt_common, "SUCURI_WORKER": args.goose_worker}, fixture
                    )
    text = json.dumps(results, indent=2)
    print(text)
    if args.json:
        Path(args.json).write_text(text + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
