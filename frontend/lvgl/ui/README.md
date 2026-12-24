# Sucuri UI JSON

Canonical pure-JSON description of the Sucuri Go + C/LVGL UI. The repository
receives the LVGL C output under `frontend/lvgl/generated/` from an external
JSON→LVGL generator; Sucuri's build and runtime never invoke the generator.

## Structure

- `app.json` — entry document: imports, `event_dispatch`, fonts, packed image
  `assets`, reactive `state` subjects (including per-pane base/surface/border
  colors), active theme, icon set (`lucide`).
- `templates/dynamic.json` — runtime widget templates emitted as C
  `ui_template_<name>_{create,update,render,clear,lookup}` APIs:
  `pane_leaf` (complete pane: tabs, address bar/breadcrumbs/filter, details
  header, list/grid/columns containers and status bar), `split_row`/`split_col`
  split hosts, `file_row` (file-type image/thumb, icon, star, emblems, emoji),
  `tab_item`, `breadcrumb_seg` (with home/separator glyphs), `sidebar_item`,
  `sidebar_tree_item`, `action_row`, `emoji_cell`, `grid_item`, `tree_row`,
  `column_panel`, `column_entry`, and `menu_group`.
- `screens/explorer.json` — main shell: app bar, ribbon tabs/pages, minimal
  toolbar, sidebar (places, bookmarks, drives with resize handle), pane shell
  (tabs, address bar, breadcrumbs, filter, list header, list/grid/columns
  containers, status bar), preview panel (image, PDF text toggle, text,
  markdown, metadata with poster), search/finder/transfers/terminal panels,
  and a hidden asset bank referencing every packed image asset. Split panes
  are built by creating JSON split hosts/leaves recursively and restoring the
  serialized split tree from `bridge.layout`.
- `screens/settings.json` — 6-page settings screen with styled switches,
  dropdowns, sliders and detail pages.
- `overlays/dialogs.json`, `overlays/pane_appearance.json`,
  `overlays/context_menu.json` and `overlays/tooltip.json` — modal dialogs
  (including properties permission grid/emoji picker), target-aware pane/tab
  accent/tint/theme overlay (spaced swatch grid and Pane/Tab target buttons),
  runtime context menu panels, and the non-interactive hover tooltip overlay.
  `close_overlay` buttons dispatch `on_close_overlay` so Go keeps overlay
  state in sync.
- `styles/chrome.json` — Qt QSS-parity token-bound `style_classes`: borderless
  flat `icon_btn`/`app_bar_tab`/`ribbon_item`/sidebar/list/grid states, rounded
  `combo_box` (Lucide chevron indicator), themed slider/toggle/progress,
  emblem/emoji badges, settings shortcut cards, split hosts, and mono-font
  classes. Box radii use the reduced theme scale (`r_sm=3`, `r_md=6`,
  `r_lg=8`) and padding/margins use a standardized 2px scale
  (0/2/4/6/8/12/16/20).
- `components/chrome.json` — statically expanded reusable components.
- `themes/builtins.json` — 12 Sucuri palettes (8 refined originals plus One Dark, Kanagawa, GitHub Light and Gruvbox Light).
- `i18n/messages.json` — `en_US` / `pt_BR` translations.
- `fonts/DejaVuSans*.ttf` and `fonts/DejaVuSansMono.ttf` — embedded TTF sources
  (LICENSE-DejaVu.txt included) with glyph subsets covering all UI strings,
  including the menu checkmark; `fonts/Lucide.ttf` (ISC license in
  `Lucide.LICENSE`) is built from the exact Lucide SVG stroke geometry
  with smooth curve flattening for crisp icon fonts at every `icon_size`.
- `assets/` — app icon PNGs (including 64 px light/dark window-icon assets)
  and 18/20/40/64 px multicolor file-type icons rendered from the canonical Qt
  SVG data by `tools/render_lvgl_assets.py` / `tools/render_app_icons.py`;
  multi-size desktop theme PNGs live under `assets/icons/`.

## Dynamic behavior

Every `button` shows a short hover tooltip. Icon-only buttons (and controls
whose visible text is not descriptive) carry `input.accessible_label`; the
generator validator requires it for icon-only buttons. Go reads the generated
object name for that label and falls back to the translated visible label text
when no explicit label is present. `t:` tags are resolved through the active
LVGL translation at hover time. All shortcuts in the Go shortcut catalog are
listed in Settings → Shortcuts, recordable per action, clearable back to the
profile/default binding, and flagged when two actions share the same chord.

Reactive `state` subjects in `app.json` drive preview mode, PDF text toggle,
transfer conflict merge disable, folder-size placeholders, metadata poster
visibility, settings state and hidden/system signals; per-pane view-mode
containers are toggled through generated pane handles so split panes can show
independent views. Pane accent/theme/tint overrides are stored per split pane
and per tab (tab overrides inherit the pane/global default when unset) and
applied locally to the generated pane widgets; global theme/appearance
remains the inherited default. Right-click or long-press a tab for its theme
actions. Menu anchoring below the pressed button/row,
keyboard focus traversal, inline text editing, keyboard menu/file navigation,
terminal PTY input/focus/resize, window icon, and dialog submissions are
handled by Go calling generated handles/templates and the minimal generic C
runtime helpers (SDL text/key/mouse/touch/wheel forwarding, focus traversal,
textarea caret/selection, scroll/wheel, PNG/image assets, icon text/color
updates, subject colors, slider/spinbox/window state, object coords/resize/
border, child label text). No UI widgets are constructed in Go or C.

The session layout JSON (`ui.close` / `ui.layout_changed`) persists split
panes and ratios, per-pane appearance and tabs (path, view, sort, selection,
filter, history, active tab, per-tab appearance and per-tab `icon_scale` for
Ctrl+wheel icon zoom), active pane, toolbar/ribbon mode and tab, panel
visibility, sidebar/preview widths, preview zoom, sidebar sections and theme. Window geometry
is written to `window.json`; settings (theme, shortcuts, hidden files, etc.)
are saved to `settings.json` synchronously on close and on changes.

## Regenerate generated C

```sh
UI_CODEGEN=/path/to/json-to-lvgl-generator tools/regen_ui.sh
UI_CODEGEN=/path/to/json-to-lvgl-generator tools/regen_ui.sh --check
```

The script validates `frontend/lvgl/ui/app.json`, converts it to LVGL C, and
updates `frontend/lvgl/generated/` (including `ui_assets.{c,h}`; or only checks
drift with `--check`).
