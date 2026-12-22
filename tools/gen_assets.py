#!/usr/bin/env python3
"""Generate C++20 static data headers from the vendored tables in tools/data/.

Source-of-truth data lives in tools/data/*.json (icons, locales, emojis,
builtin themes) so generation has no dependency outside this project.
"""

from __future__ import annotations

import json
import pathlib
from types import SimpleNamespace

PROJECT = pathlib.Path(__file__).resolve().parents[1]
DATA = PROJECT / "tools" / "data"

OUT = PROJECT / "frontend" / "qt" / "src" / "generated"
OUT.mkdir(parents=True, exist_ok=True)


def _load(name: str):
    return json.loads((DATA / name).read_text(encoding="utf-8"))


_locales = _load("locales.json")
EN_US = _locales["en-US"]
PT_BR = _locales["pt-BR"]

_icons = _load("icons.json")
ICON_PATHS = _icons["icon_paths"]
_GLYPH_256_PATHS = _icons["glyph256_paths"]
_KIND_ICONS = _icons["kind_icons"]
_TW_HEX = _icons["tw_hex"]
_EXT_HUES = _icons["ext_hues"]
_PACK_KINDS = _icons["pack_kinds"]
_COMMAND_ICONS = _icons["command_icons"]
_COMMAND_FALLBACKS = _icons["command_fallbacks"]
_FILE_TYPE_ICONS = _icons["file_type_icons"]

_emojis = _load("emojis.json")
SUGGESTED_EMOJIS = _emojis["suggested_emojis"]
SUGGESTED_EMBLEMS = _emojis["suggested_emblems"]
EMOJI_CATEGORIES = [
    SimpleNamespace(
        id=c["id"], label=c["label"], icon=c["icon"],
        emojis=[SimpleNamespace(e=i["e"], n=i["n"], k=i["k"]) for i in c["emojis"]],
    )
    for c in _emojis["categories"]
]


def cstr(s: str) -> str:
    return json.dumps(s, ensure_ascii=False)


def gen_icons() -> None:
    lines = [
        "#pragma once",
        "#include <string_view>",
        "#include <array>",
        "",
        "namespace sucuri::gen {",
        "",
        "struct SvgEntry { std::string_view name; std::string_view body; };",
        "struct PairEntry { std::string_view key; std::string_view value; };",
        "struct KindDefault { std::string_view kind; std::string_view icon; std::string_view hex; };",
        "struct PackEntry { std::string_view pack; std::string_view kind; std::string_view token; };",
        "",
        f"inline constexpr std::array<SvgEntry, {len(ICON_PATHS)}> kIconPaths = {{{{",
    ]
    for k, v in sorted(ICON_PATHS.items()):
        lines.append(f"    {{{cstr(k)}, {cstr(v)}}},")
    lines += [
        "}};",
        "",
        f"inline constexpr std::array<SvgEntry, {len(_GLYPH_256_PATHS)}> kGlyph256Paths = {{{{",
    ]
    for k, v in sorted(_GLYPH_256_PATHS.items()):
        lines.append(f"    {{{cstr(k)}, {cstr(v)}}},")
    lines += [
        "}};",
        "",
        f"inline constexpr std::array<SvgEntry, {len(_FILE_TYPE_ICONS)}> kFileTypeIcons = {{{{",
    ]
    for k, v in sorted(_FILE_TYPE_ICONS.items()):
        lines.append(f"    {{{cstr(k)}, {cstr(v)}}},")
    lines += [
        "}};",
        "",
        f"inline constexpr std::array<KindDefault, {len(_KIND_ICONS)}> kKindDefaults = {{{{",
    ]
    for k, (icon, hx) in sorted(_KIND_ICONS.items()):
        lines.append(f"    {{{cstr(k)}, {cstr(icon)}, {cstr(hx)}}},")
    lines += [
        "}};",
        "",
        f"inline constexpr std::array<PairEntry, {len(_TW_HEX)}> kTwHex = {{{{",
    ]
    for k, v in sorted(_TW_HEX.items()):
        lines.append(f"    {{{cstr(k)}, {cstr(v)}}},")
    lines += [
        "}};",
        "",
        f"inline constexpr std::array<PairEntry, {len(_EXT_HUES)}> kExtHues = {{{{",
    ]
    for k, v in sorted(_EXT_HUES.items()):
        lines.append(f"    {{{cstr(k)}, {cstr(v)}}},")
    lines += [
        "}};",
        "",
    ]
    pack_flat = []
    for pack, mapping in sorted(_PACK_KINDS.items()):
        for kind, tok in sorted(mapping.items()):
            pack_flat.append((pack, kind, tok))
    lines.append(f"inline constexpr std::array<PackEntry, {len(pack_flat)}> kPackKinds = {{{{")
    for pack, kind, tok in pack_flat:
        lines.append(f"    {{{cstr(pack)}, {cstr(kind)}, {cstr(tok)}}},")
    lines += [
        "}};",
        "",
        f"inline constexpr std::array<PairEntry, {len(_COMMAND_ICONS)}> kCommandIcons = {{{{",
    ]
    for k, v in sorted(_COMMAND_ICONS.items()):
        lines.append(f"    {{{cstr(k)}, {cstr(v)}}},")
    lines += [
        "}};",
        "",
        f"inline constexpr std::array<PairEntry, {len(_COMMAND_FALLBACKS)}> kCommandFallbacks = {{{{",
    ]
    for k, v in _COMMAND_FALLBACKS:
        lines.append(f"    {{{cstr(k)}, {cstr(v)}}},")
    lines += [
        "}};",
        "",
        "} // namespace sucuri::gen",
        "",
    ]
    (OUT / "icons_data.hpp").write_text("\n".join(lines), encoding="utf-8")


def gen_i18n() -> None:
    lines = [
        "#pragma once",
        "#include <string_view>",
        "#include <array>",
        "",
        "namespace sucuri::gen {",
        "",
        "struct I18nEntry { std::string_view key; std::string_view value; };",
        "",
        f"inline constexpr std::array<I18nEntry, {len(EN_US)}> kEnUs = {{{{",
    ]
    for k, v in sorted(EN_US.items()):
        lines.append(f"    {{{cstr(k)}, {cstr(v)}}},")
    lines += [
        "}};",
        "",
        f"inline constexpr std::array<I18nEntry, {len(PT_BR)}> kPtBr = {{{{",
    ]
    for k, v in sorted(PT_BR.items()):
        lines.append(f"    {{{cstr(k)}, {cstr(v)}}},")
    lines += [
        "}};",
        "",
        "} // namespace sucuri::gen",
        "",
    ]
    (OUT / "i18n_data.hpp").write_text("\n".join(lines), encoding="utf-8")


def gen_emojis() -> None:
    cats = []
    for cat in EMOJI_CATEGORIES:
        cid = cat.id
        label = cat.label
        icon = cat.icon
        cats.append((cid, label, icon))

    lines = [
        "#pragma once",
        "#include <string_view>",
        "#include <array>",
        "",
        "namespace sucuri::gen {",
        "",
        "struct EmojiCategoryInfo { std::string_view id; std::string_view label; std::string_view icon; };",
        "",
        f"inline constexpr std::array<std::string_view, {len(SUGGESTED_EMOJIS)}> kSuggestedEmojis = {{{{",
    ]
    for e in SUGGESTED_EMOJIS:
        lines.append(f"    {cstr(e)},")
    lines += [
        "}};",
        "",
        f"inline constexpr std::array<std::string_view, {len(SUGGESTED_EMBLEMS)}> kSuggestedEmblems = {{{{",
    ]
    for emb in SUGGESTED_EMBLEMS:
        lines.append(f"    {cstr(emb)},")
    lines += [
        "}};",
        "",
        f"inline constexpr std::array<EmojiCategoryInfo, {len(cats)}> kEmojiCategories = {{{{",
    ]
    for cid, label, icon in cats:
        lines.append(f"    {{{cstr(cid)}, {cstr(label)}, {cstr(icon)}}},")
    lines += [
        "}};",
        "",
        "} // namespace sucuri::gen",
        "",
    ]
    (OUT / "emojis_data.hpp").write_text("\n".join(lines), encoding="utf-8")


THEMES_JSON = DATA / "builtin_themes.json"

_REQUIRED_TOKENS = [
    "bgBase", "bgSurface", "bgElevated", "bgHover", "bgSelected", "borderSubtle",
    "borderStrong", "textPrimary", "textSecondary", "textMuted", "accent", "accentFg",
    "success", "warning", "danger", "radiusSm", "radiusMd", "radiusLg",
]


def gen_themes() -> int:
    """Emit themes_data.hpp from tools/data/builtin_themes.json."""
    raw = THEMES_JSON.read_text(encoding="utf-8")
    themes = json.loads(raw)
    if not isinstance(themes, list) or not themes:
        raise SystemExit("builtin_themes.json must be a non-empty array")
    seen = set()
    for entry in themes:
        for field in ("id", "name", "scheme", "tokens"):
            if field not in entry:
                raise SystemExit(f"theme entry missing {field}: {entry!r}")
        if entry["id"] in seen:
            raise SystemExit(f"duplicate theme id: {entry['id']}")
        seen.add(entry["id"])
        missing = [k for k in _REQUIRED_TOKENS if k not in entry["tokens"]]
        if missing:
            raise SystemExit(f"theme {entry['id']}: missing tokens {missing}")

    if ')json"' in raw:
        raise SystemExit("builtin_themes.json contains the C++ raw-string delimiter")
    lines = [
        "#pragma once",
        "#include <cstddef>",
        "",
        "// Generated by tools/gen_assets.py from",
        "// tools/data/builtin_themes.json.",
        "// Do not edit by hand; edit the JSON and re-run the generator.",
        "",
        "namespace sucuri::gen {",
        "",
        'inline constexpr char kBuiltinThemesJson[] = R"json(' + raw.rstrip() + ')json";',
        "",
        f"inline constexpr size_t kBuiltinThemeCount = {len(themes)};",
        "",
        "} // namespace sucuri::gen",
        "",
    ]
    (OUT / "themes_data.hpp").write_text("\n".join(lines), encoding="utf-8")
    return len(themes)


if __name__ == "__main__":
    gen_icons()
    gen_i18n()
    gen_emojis()
    n_themes = gen_themes()
    print(f"Generated icons ({len(ICON_PATHS)}+2), i18n ({len(EN_US)}/{len(PT_BR)}), emojis ({sum(len(c.emojis) for c in EMOJI_CATEGORIES)}), themes ({n_themes})")
