# Sucuri frontend benchmarks

Measured with [`tools/benchmark_frontends.py`](tools/benchmark_frontends.py) on
Debian trixie x86_64 (kernel 6.12, 4 logical CPUs, gcc 14.2, Go 1.27.5, Qt
6.8.2, Goose 2026.6, Shapeshifter 0.1.1), Release builds. Both frontends used
the same temporary home containing 80 files in two folders plus a text file.
Qt RSS was sampled with `QT_QPA_PLATFORM=offscreen`; the LVGL sidecar ran on
the local X11 display. Feature probes run in isolated temporary config/data
directories.

## Compile time (clean CMake configure + build, `-j4`)

| Stack | Frontend configure | Frontend build | Backend cold build | Total |
|---|---:|---:|---:|---:|
| LVGL sidecar (`sucuri-lvgl` + Go bridge) | 1.08 s | 131.34 s | 16.58 s (Go bridge+worker cold cache) | **149.00 s** |
| Qt + Go (`sucuri` + `libsucuri_ui`/`core` + Go worker) | 1.78 s | 134.44 s | 16.58 s | **152.79 s** |
| Qt + Goose (same Qt frontend + Goose worker) | 1.78 s | 134.44 s | 17.44 s (Goose offline build) | **153.65 s** |

The LVGL build compiles the vendored LVGL 9.6.1 C library, generated UI C and
the Go sidecar; the Qt build compiles the C++20 Qt Widgets frontend and core.

## Built artifact size

| Stack | Components | Total |
|---|---|---:|
| LVGL sidecar | `sucuri-lvgl` 9.06 MB + `sucuri-bridge` 4.63 MB | **13.06 MB** |
| Qt + Go | `sucuri` 29 KB + `libsucuri_ui.so` 2.24 MB + `libsucuri_core.so` 0.50 MB + `sucuri-worker` 4.34 MB | **6.79 MB** |
| Qt + Goose | Qt frontend 2.65 MB + Goose `sucuri-worker` 0.48 MB | **3.11 MB** |

Qt links system Qt 6 libraries at runtime; LVGL is embedded statically in
`sucuri-lvgl` while SDL2 is linked dynamically.

## Idle RSS / PSS (process tree, ~3 s after startup)

| Stack | Processes | RSS avg | PSS avg |
|---|---:|---:|---:|
| LVGL sidecar + bridge | 2 | 117.57 MB | 76.45 MB |
| Qt + Go | 6 | 103.11 MB | 61.83 MB |
| Qt + Goose | 6 | 70.40 MB | 34.09 MB |

RSS sums duplicate shared-library pages per process and includes Mesa/LLVM
pages loaded by SDL2's X11 path in the LVGL process; PSS apportions shared
pages and is the better private-memory comparison.

## Feature latency

| Probe | LVGL + bridge | Qt + Go worker | Qt + Goose worker |
|---|---:|---:|---:|
| Spawn/handshake + first listing | 7.92 ms | 5.26 ms | 4.27 ms |
| Navigate/list p50 / p95 | 1.21 / 2.61 ms | 1.34 / 2.13 ms | 1.92 / 2.19 ms |
| Text preview p50 | 0.25 ms | 0.17 ms | 0.15 ms |
| Content search p50 | 2.15 ms | 1.89 ms | 0.41 ms |
| PTY echo round-trip | 0.36 ms | 4.58 ms | 32.91 ms |

The worker PTY figures include spawning the on-demand `pty` worker; the bridge
keeps all backend modules in one process.

## Reproduce

```sh
python3 tools/benchmark_frontends.py --clean-build --qt-build-cmake \
  --qt-build /path/to/qt-build --qt-prefix /path/to/qt-sdk \
  --cmake cmake --lvgl-dir /path/to/lvgl --json bench.json
```

Omit `--clean-build`/`--qt-build-cmake` to reuse existing builds and only
measure sizes, RSS and feature latency. Results are printed as JSON.
