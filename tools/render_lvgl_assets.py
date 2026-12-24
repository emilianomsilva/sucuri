#!/usr/bin/env python3
"""Render LVGL PNG image assets from the canonical SVG sources.

Uses the system GdkPixbuf SVG loader (librsvg) so the generated PNGs match the
SVG bodies in ``tools/data/icons.json`` and
``assets/sucuri_{dark,light}.svg``. Also renders 3D icon-pack variants for the
named icon packs plus the monochrome pack using the pack color table and role
mapping in ``tools/data/icons.json``. Run from the repository root after
updating those sources:

    python3 tools/render_lvgl_assets.py
"""

from __future__ import annotations

import json
import re
from pathlib import Path

import gi

gi.require_version("GdkPixbuf", "2.0")
from gi.repository import GdkPixbuf

ROOT = Path(__file__).resolve().parents[1]
OUTDIR = ROOT / "frontend" / "lvgl" / "ui" / "assets"
HEX_RE = re.compile(r"#[0-9a-fA-F]{6}")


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


def mix_hex(a: str, b: str, t: float) -> str:
    ar = [int(a[i : i + 2], 16) for i in (1, 3, 5)]
    br = [int(b[i : i + 2], 16) for i in (1, 3, 5)]
    out = [max(0, min(255, round(ar[i] * (1.0 - t) + br[i] * t))) for i in range(3)]
    return "#%02x%02x%02x" % tuple(out)


def lighten(hex_color: str, amount: float) -> str:
    return mix_hex(hex_color, "#ffffff", amount)


def darken(hex_color: str, amount: float) -> str:
    return mix_hex(hex_color, "#000000", amount)


def recolor_body(body: str, old_roles: dict[str, str], new_roles: dict[str, str]) -> str:
    mapping = {
        old_roles[k].lower(): new_roles[k].lower()
        for k in ("base", "base_dark", "base_light", "fold", "fold_dark")
    }
    return HEX_RE.sub(lambda m: mapping.get(m.group(0).lower(), m.group(0)), body)


def pack_color(icons: dict, pack: str, kind: str, fallback: str) -> str:
    token = icons.get("pack_kinds", {}).get(pack, {}).get(kind, "")
    if not token:
        return fallback
    if token == "fg-muted":
        return "#94a3b8"
    if token == "fg-secondary":
        return "#cbd5e1"
    return icons.get("tw_hex", {}).get(token, fallback)


def role_colors(base: str, fold: str | None = None) -> dict[str, str]:
    if fold is None:
        fold = lighten(base, 0.62)
    return {
        "base": base,
        "base_dark": darken(base, 0.40),
        "base_light": lighten(base, 0.24),
        "fold": fold,
        "fold_dark": darken(fold, 0.18),
    }


def main() -> None:
    icons = json.loads((ROOT / "tools" / "data" / "icons.json").read_text(encoding="utf-8"))
    filetypes = OUTDIR / "filetypes"
    filetypes.mkdir(parents=True, exist_ok=True)

    for name, body in icons["file_type_icons"].items():
        svg = f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">{body}</svg>'
        for px in (18, 20, 40, 64):
            write_png(render_svg(svg, px), filetypes / f"{name}_{px}.png")

    # Qt/LVGL renders the 256x256 folder glyphs as fill-only colored paths.
    def render_folder(prefix: str, color: str) -> None:
        for name, key in (("folder", "folder"), ("folder_open", "folderOpen")):
            if prefix and name == "folder_open":
                continue
            body = icons["glyph256_paths"][key]
            svg = (
                '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" '
                f'fill="{color}" color="{color}" stroke="none">{body}</svg>'
            )
            for px in (18, 20, 40, 64):
                target = (
                    filetypes / "packs" / prefix / f"{name}_{px}.png"
                    if prefix
                    else filetypes / f"{name}_{px}.png"
                )
                write_png(render_svg(svg, px), target)

    render_folder("", "#38bdf8")

    roles = icons.get("file_type_icon_roles", {})
    pack_kinds_for_type = icons.get("file_type_pack_kinds", {})
    pack_names = sorted(icons.get("pack_kinds", {}).keys())
    for pack in pack_names:
        for name, body in icons["file_type_icons"].items():
            kind = pack_kinds_for_type.get(name, "file")
            base = pack_color(icons, pack, kind, "#94a3b8")
            new_roles = role_colors(base)
            recolored = recolor_body(body, roles[name], new_roles)
            svg = f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">{recolored}</svg>'
            for px in (18, 20, 40, 64):
                target = filetypes / "packs" / pack / f"{name}_{px}.png"
                write_png(render_svg(svg, px), target)
        folder_color = pack_color(icons, pack, "folder", "#38bdf8")
        render_folder(pack, folder_color)

    # Monochrome 3D set (used by the Mono pack and tinted for Custom pack colors).
    mono_base = "#94a3b8"
    mono_roles = {
        "base": mono_base,
        "base_dark": "#5f6f85",
        "base_light": "#cbd5e1",
        "fold": "#e2e8f0",
        "fold_dark": "#cbd5e1",
    }
    for name, body in icons["file_type_icons"].items():
        recolored = recolor_body(body, roles[name], mono_roles)
        svg = f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">{recolored}</svg>'
        for px in (18, 20, 40, 64):
            target = filetypes / "packs" / "mono" / f"{name}_{px}.png"
            write_png(render_svg(svg, px), target)
    render_folder("mono", mono_base)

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
