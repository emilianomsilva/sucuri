#!/usr/bin/env python3
"""Benchmark the Sucuri Protocol v1 worker (coordination-free timing).

Usage: bench_protocol.py [path-to-sucuri-worker] [dir-to-list]

Reports spawn+hello latency, per-call p50/p95 for fs.list on the given
directory, and a pipelined burst of N requests sent in a single write.
"""
import json
import os
import statistics
import struct
import subprocess
import sys
import time

BIN = sys.argv[1] if len(sys.argv) > 1 else "build/backend/goose/sucuri-worker"
LIST_DIR = sys.argv[2] if len(sys.argv) > 2 else "/usr/share/applications"
HOME = os.path.expanduser("~")


def frame(rid, method, params):
    d = json.dumps({"type": "request", "id": str(rid), "method": method, "params": params},
                   separators=(",", ":")).encode()
    return struct.pack(">I", len(d)) + d


def read_frame(p):
    h = p.stdout.read(4)
    if len(h) < 4:
        return None
    (ln,) = struct.unpack(">I", h)
    return p.stdout.read(ln)


def main():
    if not os.path.exists(BIN):
        print(f"worker not found: {BIN} (run scripts/build_backend.sh)")
        return 1
    t0 = time.perf_counter()
    p = subprocess.Popen([BIN, "fs"], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                         stderr=subprocess.DEVNULL)
    p.stdin.write(frame(1, "protocol.hello", {"protocol_version": 1}))
    p.stdin.flush()
    read_frame(p)
    spawn_ms = (time.perf_counter() - t0) * 1000

    meta = HOME + "/.local/share/sucuri/metadata.db"
    lat, size = [], 0
    for i in range(30):
        t = time.perf_counter()
        p.stdin.write(frame(i + 2, "fs.list", {"path": LIST_DIR, "metadata_path": meta}))
        p.stdin.flush()
        payload = read_frame(p)
        lat.append((time.perf_counter() - t) * 1000)
        size = len(payload or b"")
    lat.sort()
    p50 = lat[len(lat) // 2]
    p95 = lat[min(len(lat) - 1, int(len(lat) * 0.95))]

    burst = 50
    blob = b"".join(frame(1000 + i, "fs.list", {"path": LIST_DIR, "metadata_path": meta})
                    for i in range(burst))
    t = time.perf_counter()
    p.stdin.write(blob)
    p.stdin.flush()
    got = 0
    while got < burst:
        if read_frame(p) is None:
            break
        got += 1
    burst_ms = (time.perf_counter() - t) * 1000
    p.kill()

    print(f"worker: {BIN}")
    print(f"spawn+hello: {spawn_ms:.2f} ms")
    print(f"fs.list {LIST_DIR}: p50={p50:.2f} ms p95={p95:.2f} ms payload={size/1024:.1f} KiB")
    print(f"pipelined burst x{burst}: {burst_ms:.2f} ms ({burst_ms/max(got,1):.3f} ms/req)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
