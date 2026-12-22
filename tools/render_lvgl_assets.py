#!/usr/bin/env python3
"""Render LVGL PNG image assets from the canonical Qt SVG sources.

Uses the system GdkPixbuf SVG loader (librsvg) so the generated PNGs match the
SVG bodies used by the Qt frontend in ``tools/data/icons.json`` and
``assets/sucuri_{dark,light}.svg``. Run from the repository root after updating
those sources:

    python3 tools/render_lvgl_assets.py
"""

from __future__ import annotations

import json
from pathlib import Path

import gi

gi.require_version("GdkPixbuf", "2.0")
from gi.repository import GdkPixbuf

ROOT = Path(__file__).resolve().parents[1]
OUTDIR = ROOT / "frontend" / "lvgl" / "ui" / "assets"


def render_svg(svg_str: str, px: int) -> GdkPixbuf.Pixbuf:
    loader = GdkPixbuf.PixbufLoader.new_with_type("svg")
    loader.set_size(px, px)
    loader.write(svg_str.encode("utf-8"))
    loader.close()
    pixbuf = loader.get_pixbuf()
    if pixbuf is None or pixbuf.get_width() != px or pixbuf.get_height() != px:
        raise RuntimeError(f"failed to render SVG at {px}px")
    return pixbuf


def write_png(pixbuf: GdkPixbuf.Pixbuf, path: Path) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    pixbuf.savev(str(path), "png", [], [])


def main() -> None:
    icons = json.loads((ROOT / "tools" / "data" / "icons.json").read_text(encoding="utf-8"))
    filetypes = OUTDIR / "filetypes"
    filetypes.mkdir(parents=True, exist_ok=True)

    for name, body in icons["file_type_icons"].items():
        svg = f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">{body}</svg>'
        for px in (18, 20, 40):
            write_png(render_svg(svg, px), filetypes / f"{name}_{px}.png")

    # Qt renders the 256x256 folder glyphs as fill-only colored paths.
    for name, key in (("folder", "folder"), ("folder_open", "folderOpen")):
        body = icons["glyph256_paths"][key]
        svg = (
            '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" '
            f'fill="#38bdf8" color="#38bdf8" stroke="none">{body}</svg>'
        )
        for px in (18, 20, 40):
            write_png(render_svg(svg, px), filetypes / f"{name}_{px}.png")

    # App bar shows a 14x14 pixmap centered in a 16x16 label.
    for variant in ("dark", "light"):
        svg = (ROOT / "assets" / f"sucuri_{variant}.svg").read_text(encoding="utf-8")
        canvas = GdkPixbuf.Pixbuf.new(GdkPixbuf.Colorspace.RGB, True, 8, 16, 16)
        canvas.fill(0x00000000)
        src = render_svg(svg, 14)
        src.copy_area(0, 0, 14, 14, canvas, 1, 1)
        write_png(canvas, OUTDIR / f"app_icon_{variant}.png")


if __name__ == "__main__":
    main()
