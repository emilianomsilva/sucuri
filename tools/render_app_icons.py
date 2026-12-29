#!/usr/bin/env python3
"""Render Sucuri app icon PNGs from the canonical SVG sources.

Generates:
  assets/icons/sucuri-{light,dark}-<size>.png  (desktop/theme icon sizes)
  frontend/lvgl/ui/assets/app_icon_{light,dark}_64.png  (window icon asset)

Uses the system GdkPixbuf librsvg loader, matching tools/render_lvgl_assets.py.
Run from the repository root after editing assets/sucuri_{light,dark}.svg.
"""
from __future__ import annotations

from pathlib import Path

import gi

gi.require_version("GdkPixbuf", "2.0")
from gi.repository import GdkPixbuf

ROOT = Path(__file__).resolve().parents[1]
SIZES = (16, 24, 32, 48, 64, 128, 256, 512, 1024)
OUT_ICONS = ROOT / "assets" / "icons"
OUT_LVGL = ROOT / "frontend" / "lvgl" / "ui" / "assets"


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
    OUT_ICONS.mkdir(parents=True, exist_ok=True)
    for variant in ("light", "dark"):
        svg = (ROOT / "assets" / f"sucuri_{variant}.svg").read_text(encoding="utf-8")
        for size in SIZES:
            write_png(render_svg(svg, size), OUT_ICONS / f"sucuri-{variant}-{size}.png")
        write_png(render_svg(svg, 64), OUT_LVGL / f"app_icon_{variant}_64.png")
    print(f"rendered app icons ({len(SIZES)} sizes x 2 variants + 64px window icons)")


if __name__ == "__main__":
    main()
