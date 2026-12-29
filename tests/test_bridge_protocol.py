#!/usr/bin/env python3
"""Agnostic UI protocol probe for sucuri-bridge.

Proves that the bridge is UI-framework-agnostic: this test drives it directly
over Sucuri UI Protocol v1 without LVGL or Qt.
"""
import base64
import json
import os
import queue
import shutil
import struct
import subprocess
import sys
import tempfile
import threading
import time

BIN = sys.argv[1] if len(sys.argv) > 1 else "./build/backend/blood/sucuri-bridge"
FAILURES = []


def check(cond, label):
    print(("PASS " if cond else "FAIL ") + label)
    if not cond:
        FAILURES.append(label)


class Client:
    def __init__(self, env):
        self.p = subprocess.Popen(
            [BIN], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
            stderr=subprocess.PIPE, env=env)
        self.q = queue.Queue()
        self.events = []
        self.n = 0
        self.lock = threading.Lock()
        self.reader = threading.Thread(target=self._read, daemon=True)
        self.reader.start()

    def _read(self):
        f = self.p.stdout
        while True:
            hdr = f.read(4)
            if len(hdr) < 4:
                self.q.put(None)
                return
            (n,) = struct.unpack(">I", hdr)
            payload = f.read(n)
            try:
                fr = json.loads(payload)
            except Exception:
                fr = {"_bad": payload[:100].decode("utf-8", "replace")}
            if fr.get("type") == "event":
                with self.lock:
                    self.events.append(fr)
            self.q.put(fr)

    def request(self, method, params, timeout=10):
        self.n += 1
        rid = str(self.n)
        body = json.dumps({"type": "request", "id": rid, "method": method,
                           "params": params}, separators=(",", ":")).encode()
        try:
            self.p.stdin.write(struct.pack(">I", len(body)) + body)
            self.p.stdin.flush()
        except (BrokenPipeError, OSError):
            return {"code": "closed", "message": "bridge exited"}
        deadline = time.time() + timeout
        while True:
            rem = deadline - time.time()
            if rem <= 0:
                return {"code": "timeout", "message": "timeout"}
            try:
                fr = self.q.get(timeout=rem)
            except queue.Empty:
                return {"code": "timeout", "message": "timeout"}
            if fr is None:
                return {"code": "closed", "message": "bridge exited"}
            if fr.get("type") == "response" and fr.get("id") == rid:
                return fr.get("result", {})
            if fr.get("type") == "error" and fr.get("id") == rid:
                return fr.get("error", {})

    def call(self, method, params, timeout=10):
        return self.request(method, params, timeout)

    def send(self, method, params):
        self.n += 1
        rid = str(self.n)
        body = json.dumps({"type": "request", "id": rid, "method": method,
                           "params": params}, separators=(",", ":")).encode()
        try:
            self.p.stdin.write(struct.pack(">I", len(body)) + body)
            self.p.stdin.flush()
        except (BrokenPipeError, OSError):
            pass
        return rid

    def wait_event(self, name, pred=None, timeout=10):
        deadline = time.time() + timeout
        with self.lock:
            for ev in self.events:
                if ev.get("event") == name and (pred is None or pred(ev.get("params", {}))):
                    return ev
        while time.time() < deadline:
            rem = deadline - time.time()
            try:
                fr = self.q.get(timeout=max(0.01, rem))
            except queue.Empty:
                break
            if fr is None:
                break
            if fr.get("type") == "event" and fr.get("event") == name:
                if pred is None or pred(fr.get("params", {})):
                    return fr
        return None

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
        home = os.path.join(td, "home")
        folder = os.path.join(home, "folder")
        os.makedirs(folder, exist_ok=True)
        tab_alpha = os.path.join(folder, "alpha")
        tab_beta = os.path.join(folder, "beta")
        os.makedirs(tab_alpha, exist_ok=True)
        os.makedirs(tab_beta, exist_ok=True)
        with open(os.path.join(tab_alpha, "alpha.txt"), "w") as f:
            f.write("alpha\n")
        with open(os.path.join(tab_beta, "beta.txt"), "w") as f:
            f.write("beta\n")
        templates_dir = os.path.join(home, "Templates")
        os.makedirs(templates_dir, exist_ok=True)
        with open(os.path.join(templates_dir, "letter.md"), "w") as f:
            f.write("# Letter template\n")
        config_root = os.path.join(td, "config")
        os.makedirs(os.path.join(config_root, "sucuri"), exist_ok=True)
        with open(os.path.join(config_root, "user-dirs.dirs"), "w") as f:
            f.write('XDG_TEMPLATES_DIR="$HOME/Templates"\n')
        action_marker = os.path.join(td, "action_ran.txt")
        with open(os.path.join(config_root, "sucuri", "actions.json"), "w") as f:
            json.dump({"actions": [{
                "id": "marker",
                "name": "Write marker",
                "command": "/bin/sh",
                "args": ["-c", "echo ran > '" + action_marker + "'", "sh", "{path}"],
                "scope": "file",
            }]}, f)
        with open(os.path.join(folder, "visible.txt"), "w") as f:
            f.write("visible\n")
        with open(os.path.join(folder, ".hidden.txt"), "w") as f:
            f.write("hidden\n")
        with open(os.path.join(folder, "note.md"), "w") as f:
            f.write("# Title\nBody text\n")
        env = os.environ.copy()
        env.update({
            "HOME": home,
            "XDG_CONFIG_HOME": os.path.join(td, "config"),
            "XDG_DATA_HOME": os.path.join(td, "data"),
            "XDG_CACHE_HOME": os.path.join(td, "cache"),
            "SUCURI_ASSETS_DIR": os.path.abspath(
                os.path.join(os.path.dirname(__file__), "..", "assets")),
        })

        c = Client(env)
        # before hello: a fresh connection rejects normal commands
        pre = Client(env)
        bad = pre.call("ui.navigate", {"path": folder})
        check("code" in bad, "commands before hello rejected")
        pre.close()

        c = Client(env)
        hello = c.call("protocol.hello", {"protocol_version": 1})
        check(hello.get("bridge") == "sucuri-bridge", "protocol.hello succeeds")
        check("bridge.entries" in hello.get("capabilities", {}).get("events", []),
              "hello advertises UI protocol events")
        check("ui.clipboard_read_files" in hello.get("capabilities", {}).get("methods", []),
              "hello advertises external file clipboard read")
        init = c.call("bridge.init", {"initial_path": folder})
        check(init.get("accepted") is True, "bridge.init accepted")
        ev = c.wait_event("bridge.entries", lambda p: p.get("path") == folder)
        check(ev is not None, "initial folder listing event emitted")
        names = {e.get("name") for e in ev["params"].get("entries", [])} if ev else set()
        check("visible.txt" in names and "note.md" in names, "visible files in listing")
        check(".hidden.txt" not in names, "hidden file omitted by default")
        c.call("ui.tree_list", {"path": folder})
        tev = c.wait_event("bridge.tree_entries", lambda p: p.get("path") == folder)
        check(tev is not None and any(e.get("name") == "visible.txt" for e in tev["params"].get("entries", [])),
              "tree_list emits directory entries for tree/columns views")
        ready = c.wait_event("bridge.ready")
        check(ready is not None, "bridge.ready emitted")
        clip = c.call("ui.clipboard_read_files", {})
        check(isinstance(clip.get("paths"), list) and "cut" in clip,
              "ui.clipboard_read_files returns paths and cut intent")

        # Per-tab state/watches: a pane can have several tabs at different paths.
        c.call("ui.navigate", {"pane_id": "pane-1", "tab_id": "tab-1", "path": tab_alpha})
        ev_tab1 = c.wait_event("bridge.entries", lambda p: p.get("tab_id") == "tab-1" and p.get("path") == tab_alpha)
        check(ev_tab1 is not None, "tab-1 receives its own listing")
        c.call("ui.navigate", {"pane_id": "pane-1", "tab_id": "tab-2", "path": tab_beta})
        ev_tab2 = c.wait_event("bridge.entries", lambda p: p.get("tab_id") == "tab-2" and p.get("path") == tab_beta)
        check(ev_tab2 is not None, "tab-2 receives its own listing")
        # Write into the inactive tab's directory: its per-tab watch must refresh it.
        inactive_probe = os.path.join(tab_alpha, "inactive-watch.txt")
        with open(inactive_probe, "w") as f:
            f.write("watch\n")
        ev_watch = c.wait_event("bridge.entries", lambda p: p.get("tab_id") == "tab-1" and
                                p.get("path") == tab_alpha and
                                any(e.get("name") == "inactive-watch.txt" for e in p.get("entries", [])),
                                timeout=5)
        check(ev_watch is not None, "inactive tab watcher refreshes its own path")
        # Paste into a folder that is not the last active path, then navigate there
        # immediately: listing cache must have been invalidated on transfer.done.
        src_probe = os.path.join(folder, "paste-source.txt")
        with open(src_probe, "w") as f:
            f.write("paste\n")
        # Prime the destination listing cache first, then navigate tab-2 away.
        c.call("ui.navigate", {"pane_id": "pane-1", "tab_id": "tab-2", "path": tab_beta})
        c.wait_event("bridge.entries", lambda p: p.get("tab_id") == "tab-2" and p.get("path") == tab_beta)
        c.call("ui.navigate", {"pane_id": "pane-1", "tab_id": "tab-2", "path": folder})
        c.wait_event("bridge.entries", lambda p: p.get("tab_id") == "tab-2" and p.get("path") == folder)
        c.call("ui.action", {
            "action_id": "transfer.start",
            "payload": {"srcs": [src_probe], "dest_dir": tab_beta, "kind": "copy"},
        })
        pasted = os.path.join(tab_beta, "paste-source.txt")
        deadline = time.time() + 5
        while time.time() < deadline and not os.path.exists(pasted):
            time.sleep(0.05)
        check(os.path.exists(pasted), "transfer.start copies into destination")
        # Give transfer.done handling time to invalidate the cache, then navigate.
        time.sleep(0.15)
        c.call("ui.navigate", {"pane_id": "pane-1", "tab_id": "tab-2", "path": tab_beta})
        ev_after_paste = c.wait_event("bridge.entries", lambda p: p.get("tab_id") == "tab-2" and
                                      p.get("path") == tab_beta and
                                      any(e.get("name") == "paste-source.txt" for e in p.get("entries", [])),
                                      timeout=5)
        check(ev_after_paste is not None, "paste into another folder visible without F5 refresh")
        places = c.wait_event("bridge.places")
        check(places is not None and len(places["params"].get("places", [])) >= 8,
              "places event emitted")
        drives = c.wait_event("bridge.drives")
        mountable = c.wait_event("bridge.mountable")
        check(drives is not None and mountable is not None, "drives/mountable events emitted")

        # user actions from <config>/sucuri/actions.json
        actions = c.wait_event("bridge.actions")
        check(actions is not None and any(a.get("id") == "marker" for a in actions["params"].get("actions", [])),
              "bridge lists configured user actions")

        # templates listing
        tres = c.call("ui.templates_list", {})
        check(any(t.endswith("letter.md") for t in tres.get("templates", [])),
              "templates_list returns files in the Templates folder")
        tev0 = c.wait_event("bridge.entries", lambda p: p.get("path") == folder)
        check(tev0 is not None, "listing still available")
        action_target = os.path.join(folder, "visible.txt")
        ares = c.call("ui.action", {"action_id": "system.run_action:marker",
                                    "payload": {"paths": [action_target], "path": action_target}})
        check(ares == {}, "run_action accepted")
        marker_ok = False
        deadline = time.time() + 5
        while time.time() < deadline:
            if os.path.exists(action_marker):
                with open(action_marker) as mf:
                    marker_ok = "ran" in mf.read()
                if marker_ok:
                    break
            time.sleep(0.05)
        check(marker_ok, "run_action executes the configured command")

        # hidden toggle via navigate opts (what an LVGL UI sends after changing settings)
        c.call("ui.navigate", {"pane_id": "pane-1", "tab_id": "tab-1", "path": folder,
                               "opts": {"showHidden": True}})
        ev2 = c.wait_event("bridge.entries", lambda p: ".hidden.txt" in {
            e.get("name") for e in p.get("entries", [])})
        check(ev2 is not None, "showHidden navigate returns dotfiles")

        # star toggle action
        target = os.path.join(folder, "visible.txt")
        c.call("ui.action", {"action_id": "file.toggleStar", "payload": {"path": target}})
        deadline = time.time() + 5
        starred = False
        while time.time() < deadline:
            path = os.path.join(env["XDG_CONFIG_HOME"], "sucuri", "starred.json")
            if os.path.exists(path):
                try:
                    if target in json.load(open(path)):
                        starred = True
                        break
                except Exception:
                    pass
            time.sleep(0.05)
        check(starred, "file.toggleStar persists starred path")
        c.call("ui.navigate", {"pane_id": "pane-1", "tab_id": "tab-1", "path": "starred://"})
        ev3 = c.wait_event("bridge.entries", lambda p: p.get("path") == "starred://" and
                           any(e.get("path") == target for e in p.get("entries", [])))
        check(ev3 is not None, "starred:// lists underlying real path")

        # trash / restore / empty actions
        c.call("ui.action", {"action_id": "fs.trash", "payload": {"paths": [target]}})
        trashed = None
        deadline = time.time() + 5
        trash_dir = os.path.join(env["XDG_DATA_HOME"], "Trash", "files")
        while time.time() < deadline:
            if not os.path.exists(target) and os.path.isdir(trash_dir) and os.listdir(trash_dir):
                trashed = os.path.join(trash_dir, os.listdir(trash_dir)[0])
                break
            time.sleep(0.05)
        check(trashed is not None, "fs.trash action moves file to Trash")
        c.call("ui.action", {"action_id": "fs.restore", "payload": {"paths": [trashed]}})
        deadline = time.time() + 5
        restored = False
        while time.time() < deadline:
            if os.path.exists(target):
                restored = True
                break
            time.sleep(0.05)
        check(restored, "fs.restore returns trashed item")

        # preview requests
        c.call("ui.request_preview", {"path": target})
        pev = c.wait_event("bridge.preview_text", lambda p: p.get("path") == target)
        check(pev is not None and "visible" in pev["params"].get("text", ""),
              "text preview event")
        c.call("ui.request_preview", {"path": os.path.join(folder, "note.md")})
        mev = c.wait_event("bridge.preview_markdown", lambda p: p.get("path", "").endswith("note.md"))
        check(mev is not None and "Title" in mev["params"].get("markdown", mev["params"].get("text", "")),
              "markdown preview event")

        # image preview: non-PNG raster is transcoded to PNG for the LVGL frontend
        gif_path = os.path.join(folder, "tiny.gif")
        with open(gif_path, "wb") as f:
            f.write(base64.b64decode("R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw=="))
        c.call("ui.request_preview", {"path": gif_path})
        iev = c.wait_event("bridge.preview_image", lambda p: p.get("path") == gif_path)
        check(iev is not None, "gif image preview event")
        if iev is not None:
            raw = base64.b64decode(iev["params"].get("data", ""))
            check(raw[:8] == b"\x89PNG\r\n\x1a\n", "gif preview is transcoded to PNG")

        # content search with snippet
        content_path = os.path.join(folder, "content.txt")
        with open(content_path, "w") as f:
            f.write("first line\nhello needle-token-42 world\n")
        c.call("ui.search_start", {
            "job_id": "search-content-1", "root": folder, "query": "needle-token-42",
            "mode": "content", "type_filter": "text", "recursive": True,
        })
        sev = c.wait_event("bridge.search_batch", lambda p: p.get("job_id") == "search-content-1" and p.get("done"))
        check(sev is not None, "content search completes")
        if sev is not None:
            hits = sev["params"].get("hits", [])
            hit = next((h for h in hits if h.get("path") == content_path), None)
            check(hit is not None, "content search finds file by contents")
            check(hit is not None and "needle-token-42" in hit.get("snippet", ""),
                  "content search returns matching snippet")

        # type filter
        c.call("ui.search_start", {
            "job_id": "search-type-1", "root": folder, "query": "tiny",
            "mode": "names", "type_filter": "images", "recursive": True,
        })
        tev = c.wait_event("bridge.search_batch", lambda p: p.get("job_id") == "search-type-1" and p.get("done"))
        check(tev is not None and any(h.get("name") == "tiny.gif" for h in tev["params"].get("hits", [])),
              "type filter images includes gif")

        # global finder + recursive search
        c.call("ui.global_find", {"query": "visible"})
        gev = c.wait_event("bridge.global_finder_results", lambda p: len(p.get("paths", [])) > 0)
        check(gev is not None and any(p.endswith("visible.txt") for p in gev["params"]["paths"]),
              "global finder returns matching path")

        # pty open/write/data
        c.call("ui.pty_open", {"session_id": "sess-1", "cols": 80, "rows": 24, "cwd": folder})
        c.call("ui.pty_input", {"session_id": "sess-1", "data": "echo bridge42\n"})
        pev = c.wait_event("bridge.pty_data", lambda p: "bridge42" in p.get("chunk", ""))
        check(pev is not None, "pty data event")
        rres = c.call("ui.pty_resize", {"session_id": "sess-1", "cols": 120, "rows": 40})
        check(rres == {}, "pty resize accepted")
        c.call("ui.pty_close", {"session_id": "sess-1"})

        # settings save + close
        settings = {"version": 1, "files": {"showHidden": True}}
        c.call("ui.settings_changed", {"settings": settings})
        deadline = time.time() + 5
        saved = False
        path = os.path.join(env["XDG_CONFIG_HOME"], "sucuri", "settings.json")
        while time.time() < deadline:
            if os.path.exists(path):
                try:
                    if json.load(open(path)).get("files", {}).get("showHidden") is True:
                        saved = True
                        break
                except Exception:
                    pass
            time.sleep(0.05)
        check(saved, "settings_changed persists settings.json")
        c.call("ui.close", {"window_state": {"x": 10, "y": 20, "width": 900, "height": 700},
                            "session_layout": {"version": 1}})
        check(os.path.exists(os.path.join(env["XDG_CONFIG_HOME"], "sucuri", "window.json")),
              "ui.close persists window state")
        unknown = c.call("ui.no_such_method", {})
        check(unknown.get("code") == "unsupported_method", "unknown ui method rejected")
        # Protocol/action errors and explicit frontend log actions go to
        # $XDG_DATA_HOME/sucuri/error.log (system.log_error).
        c.call("ui.action", {"action_id": "system.log_error",
                             "payload": {"category": "test.bridge", "message": "bridge diagnostic probe"}})
        c.call("ui.action", {"action_id": "fs.rename", "payload": {}})
        log_path = os.path.join(env["XDG_DATA_HOME"], "sucuri", "error.log")
        log_text = ""
        deadline = time.time() + 5
        while time.time() < deadline:
            if os.path.exists(log_path):
                try:
                    log_text = open(log_path, "r", errors="replace").read()
                    if all(m in log_text for m in ("bridge diagnostic probe", "unsupported_method",
                                                   "rename requires path and target")):
                        break
                except Exception:
                    pass
            time.sleep(0.05)
        check("bridge diagnostic probe" in log_text, "system.log_error action writes error.log")
        check("unsupported_method" in log_text, "protocol errors are logged to error.log")
        check("rename requires path and target" in log_text, "bridge operation errors are logged to error.log")
        c.call("protocol.shutdown", {})
        c.close()

        # Flush close persistence: ui.close and protocol.shutdown sent back to back
        # must still persist the session before the bridge exits.
        c2 = Client(env)
        c2.call("protocol.hello", {"protocol_version": 1})
        c2.call("bridge.init", {"initial_path": folder})
        c2.send("ui.close", {
            "window_state": {"x": 11, "y": 22, "width": 800, "height": 600},
            "session_layout": {"version": 1, "flush_race": True},
        })
        c2.send("protocol.shutdown", {})
        try:
            c2.p.wait(timeout=5)
        except Exception:
            c2.p.kill()
        session_path = os.path.join(env["XDG_CONFIG_HOME"], "sucuri", "session.json")
        flushed = False
        if os.path.exists(session_path):
            try:
                flushed = json.load(open(session_path)).get("flush_race") is True
            except Exception:
                pass
        check(flushed, "back-to-back ui.close + shutdown persists session")

    print(f"\n{len(FAILURES)} failure(s)")
    return 1 if FAILURES else 0


if __name__ == "__main__":
    sys.exit(main())
