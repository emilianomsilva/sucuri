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

    # Obsidian 3D pack: sculpted glossy 3D volcanic-obsidian folders paired with vivid 3D extension icons.
    obsidian_folder_svg = """<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">
  <defs>
    <linearGradient id="obBack" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%" stop-color="#4c5568"/>
      <stop offset="32%" stop-color="#252a36"/>
      <stop offset="100%" stop-color="#0f1218"/>
    </linearGradient>
    <linearGradient id="obFront" x1="0.15" y1="0" x2="0.85" y2="1">
      <stop offset="0%" stop-color="#434b5e"/>
      <stop offset="28%" stop-color="#262b37"/>
      <stop offset="72%" stop-color="#151821"/>
      <stop offset="100%" stop-color="#0b0d13"/>
    </linearGradient>
    <linearGradient id="obSheen" x1="0" y1="0" x2="1" y2="0.8">
      <stop offset="0%" stop-color="#ffffff" stop-opacity="0.22"/>
      <stop offset="45%" stop-color="#cbd5e1" stop-opacity="0.06"/>
      <stop offset="100%" stop-color="#ffffff" stop-opacity="0"/>
    </linearGradient>
    <linearGradient id="obPaper" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%" stop-color="#e2e8f0"/>
      <stop offset="100%" stop-color="#94a3b8"/>
    </linearGradient>
    <linearGradient id="obRim" x1="0" y1="0" x2="1" y2="0">
      <stop offset="0%" stop-color="#94a3b8" stop-opacity="0.65"/>
      <stop offset="50%" stop-color="#e2e8f0" stop-opacity="0.40"/>
      <stop offset="100%" stop-color="#64748b" stop-opacity="0.55"/>
    </linearGradient>
  </defs>
  <!-- Soft 3D ground shadow -->
  <ellipse cx="32" cy="56.5" rx="25" ry="3.2" fill="#000000" fill-opacity="0.34"/>
  <!-- 3D Back shell + tab -->
  <path d="M9 12.5 C9 9.5 11.4 7.5 14.5 7.5 L24.2 7.5 C26.4 7.5 28.0 8.5 29.4 10.4 L32.2 14.0 L51.5 14.0 C54.8 14.0 57.0 16.2 57.0 19.5 L57.0 49.0 C57.0 52.3 54.6 54.8 51.2 54.8 L14.0 54.8 C10.8 54.8 9.0 52.3 9.0 49.0 Z" fill="#07080c"/>
  <path d="M8 11.8 C8 8.8 10.4 6.8 13.5 6.8 L23.4 6.8 C25.6 6.8 27.2 7.8 28.6 9.7 L31.4 13.3 L50.6 13.3 C53.9 13.3 56.0 15.5 56.0 18.8 L56.0 47.5 C56.0 50.8 53.6 53.3 50.2 53.3 L13.2 53.3 C10.0 53.3 8.0 50.8 8.0 47.5 Z" fill="url(#obBack)"/>
  <!-- Crisp top tab specular rim -->
  <path d="M13.5 8.1 L23.2 8.1 C24.9 8.1 26.2 8.8 27.3 10.3 L30.3 14.2 L50.4 14.2" fill="none" stroke="url(#obRim)" stroke-width="1.3" stroke-linecap="round"/>
  <!-- Tucked inner silver document edge for 3D depth -->
  <rect x="12.5" y="16.2" width="39.0" height="7.5" rx="2.2" fill="url(#obPaper)" fill-opacity="0.90"/>
  <rect x="12.5" y="19.6" width="39.0" height="4.2" fill="#0b0d13" fill-opacity="0.45"/>
  <!-- 3D extruded front bottom/right bevel -->
  <path d="M7.8 24.5 C7.8 21.5 10.2 19.4 13.2 19.4 L52.0 19.4 C55.0 19.4 57.3 21.6 57.0 24.6 L55.4 50.6 C55.2 53.3 52.9 55.2 50.0 55.2 L14.4 55.2 C11.5 55.2 9.2 53.3 9.0 50.6 Z" fill="#06070b"/>
  <!-- Sculpted glossy obsidian front cover -->
  <path d="M7.0 23.6 C7.0 20.6 9.4 18.6 12.4 18.6 L51.4 18.6 C54.4 18.6 56.6 20.8 56.3 23.8 L54.6 49.4 C54.4 52.0 52.2 53.8 49.4 53.8 L13.8 53.8 C11.0 53.8 8.8 52.0 8.6 49.4 Z" fill="url(#obFront)"/>
  <!-- Diagonal glass-obsidian sheen -->
  <path d="M12.4 18.6 L46.0 18.6 L25.0 53.8 L13.8 53.8 C11.0 53.8 8.8 52.0 8.6 49.4 L7.0 23.6 C7.0 20.6 9.4 18.6 12.4 18.6 Z" fill="url(#obSheen)"/>
  <!-- Glossy top bevel highlight pill (matching 3D filetype icons) -->
  <rect x="11.5" y="20.4" width="40.6" height="2.6" rx="1.3" fill="#cbd5e1" fill-opacity="0.34"/>
  <!-- Subtle sculpted lower obsidian crease & bounce rim -->
  <line x1="13.5" y1="49.2" x2="49.8" y2="49.2" stroke="#64748b" stroke-opacity="0.28" stroke-width="1.2" stroke-linecap="round"/>
  <path d="M12.4 19.2 L51.4 19.2 C53.8 19.2 55.6 21.0 55.4 23.4 L53.8 49.0 C53.6 51.3 51.7 53.0 49.2 53.0 L14.0 53.0 C11.5 53.0 9.6 51.3 9.4 49.0 L7.9 23.4 C7.7 21.0 9.8 19.2 12.4 19.2 Z" fill="none" stroke="#94a3b8" stroke-opacity="0.24" stroke-width="1.0"/>
</svg>"""

    obsidian_folder_open_svg = """<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">
  <defs>
    <linearGradient id="obBackO" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%" stop-color="#4e586d"/>
      <stop offset="35%" stop-color="#252b37"/>
      <stop offset="100%" stop-color="#0d1016"/>
    </linearGradient>
    <linearGradient id="obFrontO" x1="0.1" y1="0" x2="0.9" y2="1">
      <stop offset="0%" stop-color="#4a5368"/>
      <stop offset="28%" stop-color="#292f3d"/>
      <stop offset="72%" stop-color="#151922"/>
      <stop offset="100%" stop-color="#0a0c12"/>
    </linearGradient>
    <linearGradient id="obSheenO" x1="0" y1="0" x2="1" y2="0.9">
      <stop offset="0%" stop-color="#ffffff" stop-opacity="0.25"/>
      <stop offset="48%" stop-color="#cbd5e1" stop-opacity="0.06"/>
      <stop offset="100%" stop-color="#ffffff" stop-opacity="0"/>
    </linearGradient>
    <linearGradient id="obSheet" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%" stop-color="#f1f5f9"/>
      <stop offset="100%" stop-color="#94a3b8"/>
    </linearGradient>
  </defs>
  <ellipse cx="32" cy="56.5" rx="26" ry="3.2" fill="#000000" fill-opacity="0.36"/>
  <!-- Back obsidian plate -->
  <path d="M8.5 11.5 C8.5 8.5 10.9 6.6 13.8 6.6 L23.5 6.6 C25.7 6.6 27.3 7.6 28.7 9.5 L31.5 13.0 L50.5 13.0 C53.7 13.0 55.8 15.1 55.8 18.3 L55.8 49.0 C55.8 52.0 53.4 54.4 50.2 54.4 L13.8 54.4 C10.6 54.4 8.5 52.0 8.5 49.0 Z" fill="url(#obBackO)"/>
  <path d="M13.8 7.9 L23.2 7.9 C24.9 7.9 26.2 8.7 27.3 10.1 L30.3 13.9 L50.2 13.9" fill="none" stroke="#94a3b8" stroke-opacity="0.58" stroke-width="1.3" stroke-linecap="round"/>
  <!-- Open inner paper sheet -->
  <rect x="13.5" y="16.2" width="37.0" height="14.0" rx="2.4" fill="url(#obSheet)"/>
  <line x1="18.0" y1="20.2" x2="38.0" y2="20.2" stroke="#64748b" stroke-opacity="0.55" stroke-width="1.5" stroke-linecap="round"/>
  <line x1="18.0" y1="23.8" x2="45.0" y2="23.8" stroke="#94a3b8" stroke-opacity="0.6" stroke-width="1.5" stroke-linecap="round"/>
  <!-- Tilted 3D front obsidian flap bevel -->
  <path d="M4.8 31.2 C4.3 28.2 6.5 25.8 9.6 25.8 L56.0 25.8 C59.0 25.8 61.1 28.2 60.4 31.1 L55.4 51.2 C54.8 53.6 52.6 55.2 49.9 55.2 L13.9 55.2 C11.2 55.2 9.0 53.6 8.4 51.2 Z" fill="#06070b"/>
  <!-- Tilted 3D glossy obsidian front flap -->
  <path d="M4.2 30.2 C3.7 27.3 5.9 25.0 9.0 25.0 L55.2 25.0 C58.2 25.0 60.3 27.3 59.6 30.2 L54.6 49.8 C54.0 52.2 51.8 53.8 49.1 53.8 L13.4 53.8 C10.7 53.8 8.5 52.2 7.9 49.8 Z" fill="url(#obFrontO)"/>
  <path d="M9.0 25.0 L47.0 25.0 L27.5 53.8 L13.4 53.8 C10.7 53.8 8.5 52.2 7.9 49.8 L4.2 30.2 C3.7 27.3 5.9 25.0 9.0 25.0 Z" fill="url(#obSheenO)"/>
  <rect x="9.5" y="26.8" width="45.0" height="2.6" rx="1.3" fill="#e2e8f0" fill-opacity="0.38"/>
  <path d="M9.2 25.6 L55.0 25.6 C57.5 25.6 59.3 27.5 58.7 30.0 L53.9 49.4 C53.4 51.5 51.4 53.0 49.0 53.0 L13.6 53.0 C11.2 53.0 9.2 51.5 8.7 49.4 L5.1 30.0 C4.6 27.5 6.7 25.6 9.2 25.6 Z" fill="none" stroke="#94a3b8" stroke-opacity="0.26" stroke-width="1.0"/>
</svg>"""

    for name, body in icons["file_type_icons"].items():
        svg = f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">{body}</svg>'
        for px in (18, 20, 40, 64):
            write_png(render_svg(svg, px), filetypes / "packs" / "obsidian" / f"{name}_{px}.png")
    for px in (18, 20, 40, 64):
        write_png(render_svg(obsidian_folder_svg, px), filetypes / "packs" / "obsidian" / f"folder_{px}.png")
        write_png(render_svg(obsidian_folder_open_svg, px), filetypes / "packs" / "obsidian" / f"folder_open_{px}.png")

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
