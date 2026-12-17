#pragma once

#include <QColor>
#include <QPixmap>
#include <QString>
#include <string_view>

namespace sucuri {

// Renders inline SVG icon fragments (<path>, <circle>, <rect>, <polygon>) with full
// W3C path command support (M/L/H/V/C/S/Q/A/Z) and HiDPI DPR scaling.
// Uses QSvgRenderer automatically when built with Qt6::Svg, otherwise pure QPainterPath!
QPixmap render_svg_fragment(
    std::string_view svg_body,
    double viewbox_size,
    const QColor& color,
    int px_size,
    double stroke_width = 2.0,
    bool fill_only = false
);

// Renders a self-contained multicolor SVG fragment: elements keep their own
// explicit fill/stroke colors and stroke widths (no inherited paint).
QPixmap render_multicolor_svg_fragment(
    std::string_view svg_body,
    double viewbox_size,
    int px_size
);

} // namespace sucuri
