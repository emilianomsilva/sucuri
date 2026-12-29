#!/usr/bin/env python3
"""Regression probe: the Blood backend worker must speak canonical Protocol v1
shapes that libsucuri_ui + libsucuri_core consume (see contracts/).

Checks:
  * framing, handshake, pipelining, canonical wrap keys
  * fs.list/fs.stat timestamps are epoch *milliseconds*, mode is a string
  * hidden files honour showHidden; virtual starred/recent/bookmarks/trash roots
  * bookmarks round-trip and GTK interop preserve foreign lines and non-file URIs
  * sizer.batch items carry snake_case total_bytes/file_count/dir_count
  * pty.open accepts canonical "id" and echoes it in pty.data stream_id
  * archive.create/extract accept canonical params and return {"path": ...}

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
import time

BIN = sys.argv[1] if len(sys.argv) > 1 else "./build/backend/blood/sucuri-worker"
FAILURES = []


def check(cond, label):
    print(("PASS " if cond else "FAIL ") + label)
    if not cond:
        FAILURES.append(label)


class Worker:
    def __init__(self, mod, env=None):
        self.mod = mod
        run_env = os.environ.copy()
        if env:
            run_env.update(env)
        self.p = subprocess.Popen([BIN, mod], stdin=subprocess.PIPE,
                                  stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                                  env=run_env)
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
        Regression: the worker's buffered stdin once stranded frames
        after the first behind an fd poll; the Go worker reads frames
        from a buffered reader and tolerates pipelined writes."""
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
        # hidden files honour showHidden
        with open(os.path.join(td, ".hidden"), "w") as f:
            f.write("secret")
        res_vis, _ = w.call("fs.list", {"path": td, "opts": {"showHidden": False}})
        res_hidden, _ = w.call("fs.list", {"path": td, "opts": {"showHidden": True}})
        vis_names = {e.get("name") for e in res_vis.get("entries", [])}
        hidden_names = {e.get("name") for e in res_hidden.get("entries", [])}
        check(".hidden" not in vis_names, "fs.list hides dotfiles when showHidden=false")
        check(".hidden" in hidden_names, "fs.list shows dotfiles when showHidden=true")
        w.close()

        # isolated metadata/virtual roots/trash/bookmarks
        with tempfile.TemporaryDirectory() as iso:
            env = {
                "HOME": iso,
                "XDG_CONFIG_HOME": os.path.join(iso, "config"),
                "XDG_DATA_HOME": os.path.join(iso, "data"),
                "XDG_CACHE_HOME": os.path.join(iso, "cache"),
            }
            os.makedirs(os.path.join(iso, "docs"), exist_ok=True)
            tracked = os.path.join(iso, "docs", "tracked file.txt")
            with open(tracked, "w") as f:
                f.write("tracked")
            os.makedirs(os.path.join(iso, "config", "gtk-3.0"), exist_ok=True)
            gtk = os.path.join(iso, "config", "gtk-3.0", "bookmarks")
            with open(gtk, "w") as f:
                f.write("# keep me\nfile:///tmp/existing Existing\n")
            sw = Worker("system", env)
            sw.hello()
            sw.call("system.set_bookmarks", {"bookmarks": [
                {"path": tracked, "label": "Tracked Docs"},
                {"path": "smb://server/share", "label": "Share"},
            ]})
            bres, _ = sw.call("system.get_bookmarks", {})
            bms = bres.get("bookmarks", [])
            check(any(b.get("path") == tracked and b.get("label") == "Tracked Docs" for b in bms),
                  "bookmarks round-trip path and label")
            check(any(b.get("path") == "smb://server/share" for b in bms),
                  "non-file bookmark URI preserved")
            with open(gtk) as f:
                gtk_body = f.read()
            check("# keep me" in gtk_body, "foreign GTK bookmark comment preserved")
            check("file:///tmp/existing Existing" in gtk_body, "foreign GTK bookmark line preserved")
            check("smb://server/share Share" in gtk_body, "non-file GTK URI not prefixed with file://")
            places_res, _ = sw.call("system.places", {})
            place_keys = {p.get("key") for p in places_res.get("places", [])}
            check({"home", "desktop", "documents", "downloads", "starred", "recent", "bookmarks", "trash"} <= place_keys,
                  "system.places advertises all sidebar virtual roots")
            emo_res, _ = sw.call("system.search_emojis", {"query": "grinning", "limit": 5})
            check(len(emo_res.get("emojis", [])) > 0, "system.search_emojis returns matches")
            sw.close()

            fw = Worker("fs", env)
            fw.hello()
            fw.call("fs.set_starred", {"path": tracked, "starred": True})
            fw.call("fs.record_recent", {"path": tracked})
            for uri, name in [("starred://", "starred"), ("recent://", "recent"), ("bookmarks://", "bookmarks")]:
                vres, _ = fw.call("fs.list", {"path": uri})
                paths = [e.get("path") for e in vres.get("entries", [])]
                check(tracked in paths, f"{name}:// lists real underlying path")
            ls_res, _ = fw.call("fs.list", {"path": iso})
            # file directly in iso
            trash_src = os.path.join(iso, "to-trash.txt")
            with open(trash_src, "w") as f:
                f.write("trash me")
            fw.call("fs.mutate", {"kind": "trash", "path": trash_src})
            tres, _ = fw.call("fs.list", {"path": "trash://"})
            tentries = tres.get("entries", [])
            check(len(tentries) == 1 and tentries[0].get("originalPath") == trash_src,
                  "trash:// lists trashed item with original path")
            check(not os.path.exists(trash_src), "trash moves source out of place")
            fw.call("fs.mutate", {"kind": "restore", "path": tentries[0].get("path")})
            check(os.path.exists(trash_src), "trash restore returns item to original path")
            fw.call("fs.mutate", {"kind": "trash", "path": trash_src})
            fw.call("fs.mutate", {"kind": "empty_trash"})
            tres2, _ = fw.call("fs.list", {"path": "trash://"})
            check(len(tres2.get("entries", [])) == 0, "empty_trash clears trash")
            fw.close()

            # session worker
            ses = Worker("session", env)
            ses.hello()
            sdir = os.path.join(iso, "sess")
            ses.call("session.save", {"session_dir": sdir, "session": {"tabs": ["x"]}})
            sres, _ = ses.call("session.load", {"session_dir": sdir})
            check(sres.get("session", {}).get("tabs") == ["x"], "session save/load round-trip")
            ses.close()

            # hash worker
            hw = Worker("hash", env)
            hw.hello()
            hres, _ = hw.call("hash.file", {"path": os.path.join(td, "hello.txt")})
            import hashlib
            want = hashlib.sha256(b"hi\n").hexdigest()
            check(hres.get("digest") == want and hres.get("bytes_read") == 3, "hash.file sha256 digest")
            hw.close()

            # search worker
            srch = Worker("search", env)
            srch.hello()
            sres, sevents = srch.call("search.start", {
                "job_id": "probe-search", "root": td, "query": "hello", "recursive": True})
            check(sres.get("accepted") is True, "search.start accepted")
            hit_ok = False
            batch = None
            for ev in sevents:
                if ev.get("type") == "event" and ev.get("event") == "search.batch":
                    batch = ev
            if batch is None:
                deadline = time.time() + 5
                while time.time() < deadline:
                    try:
                        fr = srch.q.get(timeout=deadline - time.time())
                    except queue.Empty:
                        break
                    if fr and fr.get("type") == "event" and fr.get("event") == "search.batch":
                        batch = fr
                        break
            if batch is not None:
                hits = batch.get("params", {}).get("hits", [])
                hit_ok = any(h.get("name") == "hello.txt" for h in hits)
            check(hit_ok, "search emits matching hit")
            srch.call("search.cancel", {"job_id": "probe-search"})
            srch.close()

            # watch worker
            ww = Worker("watch", dict(env, SUCURI_WATCH_POLL_MS="20"))
            ww.hello()
            watched = os.path.join(iso, "watched")
            os.makedirs(watched, exist_ok=True)
            wres, _ = ww.call("watch.start", {"sub": "sub-probe", "path": watched})
            check(wres.get("accepted") is True, "watch.start accepted")
            time.sleep(0.08)
            with open(os.path.join(watched, "new.txt"), "w") as f:
                f.write("new")
            found = False
            deadline = time.time() + 5
            while time.time() < deadline and not found:
                try:
                    fr = ww.q.get(timeout=max(0.05, deadline - time.time()))
                except queue.Empty:
                    break
                if fr and fr.get("type") == "event" and fr.get("event") == "watch.event":
                    found = fr.get("job_id") == "sub-probe"
            check(found, "watch.event emitted for changed directory")
            ww.call("watch.stop", {"sub": "sub-probe"})
            ww.close()

            # transfer worker
            tw = Worker("transfer", env)
            tw.hello()
            tdest = os.path.join(iso, "transfer-dest")
            os.makedirs(tdest, exist_ok=True)
            srcf = os.path.join(iso, "transfer-src.txt")
            with open(srcf, "w") as f:
                f.write("payload")
            tres, tevents = tw.call("transfer.start", {
                "kind": "copy", "dest_dir": tdest,
                "items": [{"src": srcf}]})
            check(isinstance(tres.get("job_id"), int), "transfer.start returns job_id")
            done = None
            for ev in tevents:
                if ev.get("type") == "event" and ev.get("event") == "transfer.done":
                    done = ev
            if done is None:
                deadline = time.time() + 5
                while time.time() < deadline:
                    try:
                        fr = tw.q.get(timeout=deadline - time.time())
                    except queue.Empty:
                        break
                    if fr and fr.get("type") == "event" and fr.get("event") == "transfer.done":
                        done = fr
                        break
            check(done is not None, "transfer.done event emitted")
            check(os.path.exists(os.path.join(tdest, "transfer-src.txt")), "transfer copied file")
            tw.close()

            # thumb worker
            import base64
            png_path = os.path.join(iso, "one.png")
            tiny_png = base64.b64decode(
                "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/p9sAAAAASUVORK5CYII=")
            with open(png_path, "wb") as f:
                f.write(tiny_png)
            th = Worker("thumb", env)
            th.hello()
            kind, _ = th.call("thumb.kind", {"path": png_path})
            check(kind.get("kind") == "raster", "thumb.kind raster")
            kres, _ = th.call("thumb.freedesktop_name", {"path": png_path})
            key = kres.get("name", "")
            check(len(key) == 32, "thumb.freedesktop_name md5 length")
            put, _ = th.call("thumb.cache_put", {"key": key, "data": base64.b64encode(tiny_png).decode()})
            got, _ = th.call("thumb.cache_get", {"key": key})
            check(put.get("stored") is True and got.get("found") is True, "thumb cache put/get")
            th.close()

            # pdf worker (missing file maps to invalid_request)
            pdfw = Worker("pdf", env)
            pdfw.hello()
            perr, _ = pdfw.call("pdf.info", {"path": os.path.join(iso, "missing.pdf")})
            check(perr.get("code") == "invalid_request", "pdf.info reports invalid_request for missing PDF")
            pdfw.close()

        # system: canonical wrap keys
        w = Worker("system")
        w.hello()
        res, _ = w.call("system.list_actions", {})
        check("actions" in res, "system.list_actions wraps as actions")
        res, _ = w.call("system.mountable", {})
        check("devices" in res, "system.mountable wraps as devices")
        res, _ = w.call("system.drives", {})
        check("drives" in res and isinstance(res.get("drives"), list),
              "system.drives wraps as drives list")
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
