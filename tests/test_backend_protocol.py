#!/usr/bin/env python3
"""Regression probe: the Goose worker must speak canonical Protocol v1
shapes that libsucuri_ui + libsucuri_core consume (see contract/).

Checks the divergences fixed in the Goose backend:
  * fs.list/fs.stat timestamps are epoch *milliseconds*, mode is a string
  * system.list_actions wraps as {"actions": [...]}, mountable as {"devices": ...}
  * sizer.batch items carry snake_case total_bytes/file_count/dir_count
  * pty.open accepts canonical "id" and echoes it in pty.data stream_id
  * archive.create/extract accept canonical Rust params and return {"path": ...}

Usage: test_backend_protocol.py <path-to-sucuri-worker>
Exits 0 on pass, 1 on failure. Skips (exit 0) if the binary is missing.
"""
import json
import os
import queue
import struct
import subprocess
import sys
import tempfile
import threading

BIN = sys.argv[1] if len(sys.argv) > 1 else "./build/backend/goose/sucuri-worker"
FAILURES = []


def check(cond, label):
    print(("PASS " if cond else "FAIL ") + label)
    if not cond:
        FAILURES.append(label)


class Worker:
    def __init__(self, mod):
        self.mod = mod
        self.p = subprocess.Popen([BIN, mod], stdin=subprocess.PIPE,
                                  stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
        self.q = queue.Queue()
        self.n = 0
        threading.Thread(target=self._read, daemon=True).start()

    def _read(self):
        f = self.p.stdout
        while True:
            hdr = f.read(4)
            if len(hdr) < 4:
                self.q.put(None)
                return
            (ln,) = struct.unpack(">I", hdr)
            payload = f.read(ln)
            try:
                frame = json.loads(payload)
            except Exception:
                frame = {"_bad": payload[:80].decode("utf-8", "replace")}
            self.q.put(frame)

    def call(self, method, params, timeout=8):
        self.n += 1
        data = json.dumps({"type": "request", "id": str(self.n),
                           "method": method, "params": params},
                          separators=(",", ":")).encode()
        self.p.stdin.write(struct.pack(">I", len(data)) + data)
        self.p.stdin.flush()
        events = []
        while True:
            fr = self.q.get(timeout=timeout)
            if fr is None:
                return {"error": "eof"}, events
            if fr.get("type") == "event":
                events.append(fr)
                continue
            return fr.get("result", fr.get("error", {})), events

    def hello(self):
        res, _ = self.call("protocol.hello", {"protocol_version": 1})
        return res

    def call_pipelined(self, calls):
        """Send all frames in ONE write before reading any response.
        Regression: the Goose runtime's buffered stdin stranded every frame
        after the first behind an fd poll; frames are now read through a
        shim-owned raw buffer so pipelining works."""
        blob = b""
        for method, params in calls:
            self.n += 1
            data = json.dumps({"type": "request", "id": str(self.n),
                               "method": method, "params": params},
                              separators=(",", ":")).encode()
            blob += struct.pack(">I", len(data)) + data
        self.p.stdin.write(blob)
        self.p.stdin.flush()
        # Collect via the reader thread's queue (a second raw os.read consumer
        # on the same fd would race the thread's buffered reader).
        import time as _time
        results = {}
        deadline = _time.time() + 8
        while len(results) < len(calls):
            remaining = deadline - _time.time()
            if remaining <= 0:
                break
            try:
                frame = self.q.get(timeout=remaining)
            except queue.Empty:
                break
            if frame is None:
                break
            if frame.get("type") == "response":
                results[frame.get("id")] = frame.get("result", {})
        return results

    def close(self):
        try:
            self.call("protocol.shutdown", {}, timeout=2)
        except Exception:
            pass
        try:
            self.p.kill()
        except Exception:
            pass


def main():
    if not os.path.exists(BIN):
        print(f"SKIP {BIN} not found")
        return 0

    with tempfile.TemporaryDirectory() as td:
        with open(os.path.join(td, "hello.txt"), "w") as f:
            f.write("hi\n")

        # fs: timestamps in ms, mode string on stat
        w = Worker("fs")
        w.hello()
        res, _ = w.call("fs.list", {"path": td})
        entries = res.get("entries", [])
        check(len(entries) == 1, "fs.list returns the created file")
        if entries:
            check(entries[0].get("modified", 0) > 1_000_000_000_000,
                  "fs.list modified is epoch ms")
        res, _ = w.call("fs.stat", {"path": td})
        check(isinstance(res.get("mode"), str) and len(res.get("mode", "")) == 10,
              "fs.stat mode is a 10-char string")
        check(res.get("modified", 0) > 1_000_000_000_000, "fs.stat modified is epoch ms")
        w.close()

        # system: canonical wrap keys
        w = Worker("system")
        w.hello()
        res, _ = w.call("system.list_actions", {})
        check("actions" in res, "system.list_actions wraps as actions")
        res, _ = w.call("system.mountable", {})
        check("devices" in res, "system.mountable wraps as devices")
        w.close()

        # sizer: snake_case item keys; events are emitted asynchronously
        # after the accepted response (bounded background scan).
        w = Worker("sizer")
        w.hello()
        res, events = w.call("sizer.start", {"job_id": "t1", "paths": [td], "max_ms": 1500})
        check(res.get("accepted") is True, "sizer.start accepted")
        deadline = __import__("time").time() + 8
        batch = None
        while __import__("time").time() < deadline and batch is None:
            try:
                fr = w.q.get(timeout=0.5)
            except queue.Empty:
                continue
            if fr is None:
                break
            if fr.get("type") == "event" and fr.get("event") == "sizer.batch":
                batch = fr
        items = batch["params"]["items"] if batch else []
        check(bool(items) and "total_bytes" in items[0], "sizer.batch has total_bytes")
        # metadata complete from fs.list (no GUI-side stat fallback needed)
        w.close()

        w = Worker("fs")
        w.hello()
        res, _ = w.call("fs.list", {"path": td})
        e0 = (res.get("entries") or [{}])[0]
        check(bool(e0.get("mode")) and "owner" in e0 and "group" in e0 and e0.get("accessed", 0) > 0,
              "fs.list carries mode/owner/group/timestamps")
        w.close()

        # pty: canonical "id" echoed back
        w = Worker("pty")
        w.hello()
        w.call("pty.open", {"id": "sess-test", "cols": 80, "rows": 24, "cwd": td})
        w.call("pty.write", {"id": "sess-test", "data": "echo marker42\n"})
        ev = w.q.get(timeout=5)
        check(ev.get("stream_id") == "sess-test", "pty.data echoes canonical session id")
        w.close()

        # pipelined frames in a single write must all be answered
        w = Worker("config")
        results = w.call_pipelined([
            ("protocol.hello", {"protocol_version": 1}),
            ("config.get_settings", {"config_dir": td}),
            ("config.list_themes", {"config_dir": td}),
        ])
        check(len(results) == 3, "pipelined frames: all 3 answered")
        w.close()

        # archive: canonical create/extract params
        w = Worker("archive")
        w.hello()
        res, _ = w.call("archive.create", {
            "dest_dir": td, "name": "probe", "format": "zip",
            "srcs": [os.path.join(td, "hello.txt")]})
        check(res.get("path", "").endswith("probe.zip") and os.path.exists(res.get("path", "")),
              "archive.create canonical params -> path exists")
        res, _ = w.call("archive.extract", {
            "archive": os.path.join(td, "probe.zip"),
            "dest_dir": os.path.join(td, "out")})
        check(res.get("ok") is True, "archive.extract canonical params -> ok")
        w.close()

    print(f"\n{len(FAILURES)} failure(s)")
    return 1 if FAILURES else 0


if __name__ == "__main__":
    sys.exit(main())
