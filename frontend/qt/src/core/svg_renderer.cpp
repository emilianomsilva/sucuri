#include "core/svg_renderer.hpp"

#include <QGuiApplication>
#include <QPainter>
#include <QPainterPath>
#include <QPen>
#include <QRegularExpression>
#include <QScreen>
#include <cmath>
#include <cstdlib>

#ifdef SUCURI_HAS_QT_SVG
#include <QSvgRenderer>
#endif

namespace sucuri {

namespace {

constexpr double kPi = 3.14159265358979323846;

// W3C SVG 1.1 F.6.5/F.6.6 elliptical arc to cubic Bezier conversion
void svg_arc_to(
    QPainterPath& path,
    double x1, double y1,
    double rx, double ry,
    double phi_deg,
    bool large_arc,
    bool sweep,
    double x2, double y2
) {
    if (std::abs(x1 - x2) < 1e-9 && std::abs(y1 - y2) < 1e-9) return;
    rx = std::abs(rx);
    ry = std::abs(ry);
    if (rx < 1e-9 || ry < 1e-9) {
        path.lineTo(x2, y2);
        return;
    }

    const double phi = phi_deg * kPi / 180.0;
    const double cos_p = std::cos(phi);
    const double sin_p = std::sin(phi);

    const double dx2 = (x1 - x2) * 0.5;
    const double dy2 = (y1 - y2) * 0.5;
    const double x1p = cos_p * dx2 + sin_p * dy2;
    const double y1p = -sin_p * dx2 + cos_p * dy2;

    double rx2 = rx * rx;
    double ry2 = ry * ry;
    const double x1p2 = x1p * x1p;
    const double y1p2 = y1p * y1p;

    const double lambda = x1p2 / rx2 + y1p2 / ry2;
    if (lambda > 1.0) {
        const double s = std::sqrt(lambda);
        rx *= s;
        ry *= s;
        rx2 = rx * rx;
        ry2 = ry * ry;
    }

    double num = std::max(0.0, rx2 * ry2 - rx2 * y1p2 - ry2 * x1p2);
    double den = rx2 * y1p2 + ry2 * x1p2;
    double coef = (den > 1e-12) ? std::sqrt(num / den) : 0.0;
    if (large_arc == sweep) coef = -coef;

    const double cxp = coef * (rx * y1p / ry);
    const double cyp = coef * (-ry * x1p / rx);
    const double cx = cos_p * cxp - sin_p * cyp + (x1 + x2) * 0.5;
    const double cy = sin_p * cxp + cos_p * cyp + (y1 + y2) * 0.5;

    auto angle_between = [](double ux, double uy, double vx, double vy) {
        const double dot = ux * vx + uy * vy;
        const double len = std::sqrt((ux * ux + uy * uy) * (vx * vx + vy * vy));
        double c = (len > 1e-12) ? std::clamp(dot / len, -1.0, 1.0) : 1.0;
        double a = std::acos(c);
        return (ux * vy - uy * vx < 0.0) ? -a : a;
    };

    const double ux = (x1p - cxp) / rx;
    const double uy = (y1p - cyp) / ry;
    const double vx = (-x1p - cxp) / rx;
    const double vy = (-y1p - cyp) / ry;

    double theta1 = angle_between(1.0, 0.0, ux, uy);
    double dtheta = angle_between(ux, uy, vx, vy);
    if (!sweep && dtheta > 0.0) dtheta -= 2.0 * kPi;
    else if (sweep && dtheta < 0.0) dtheta += 2.0 * kPi;

    const int segs = std::max(1, static_cast<int>(std::ceil(std::abs(dtheta) / (kPi * 0.5))));
    const double delta = dtheta / segs;
    const double alpha = (4.0 / 3.0) * std::tan(delta * 0.25);

    for (int i = 0; i < segs; ++i) {
        const double t1 = theta1 + i * delta;
        const double t2 = t1 + delta;
        const double ct1 = std::cos(t1), st1 = std::sin(t1);
        const double ct2 = std::cos(t2), st2 = std::sin(t2);

        auto map_pt = [&](double ex, double ey) -> QPointF {
            const double px = ex * rx;
            const double py = ey * ry;
            return QPointF(cos_p * px - sin_p * py + cx, sin_p * px + cos_p * py + cy);
        };

        const QPointF cp1 = map_pt(ct1 - alpha * st1, st1 + alpha * ct1);
        const QPointF cp2 = map_pt(ct2 + alpha * st2, st2 - alpha * ct2);
        const QPointF ep  = map_pt(ct2, st2);
        path.cubicTo(cp1, cp2, ep);
    }
}

QPainterPath parse_svg_path_d(const QString& d_str) {
    QPainterPath path;
    const QByteArray utf8 = d_str.toUtf8();
    const char* p = utf8.constData();
    const char* end = p + utf8.size();

    auto skip_ws = [&]() {
        while (p < end && (*p == ' ' || *p == '\t' || *p == '\n' || *p == '\r' || *p == ',')) ++p;
    };
    auto has_num = [&]() -> bool {
        skip_ws();
        if (p >= end) return false;
        return (*p >= '0' && *p <= '9') || *p == '+' || *p == '-' || *p == '.';
    };
    auto read_num = [&]() -> double {
        skip_ws();
        char* next = nullptr;
        double v = std::strtod(p, &next);
        if (next == p && p < end) ++p;
        else p = next;
        return v;
    };
    auto read_flag = [&]() -> bool {
        skip_ws();
        if (p >= end) return false;
        bool f = (*p == '1');
        ++p;
        return f;
    };

    char cmd = 0;
    double cx = 0.0, cy = 0.0;
    double sx = 0.0, sy = 0.0;
    double last_cpx = 0.0, last_cpy = 0.0;
    char prev_cmd = 0;

    while (p < end) {
        skip_ws();
        if (p >= end) break;
        if ((*p >= 'A' && *p <= 'Z') || (*p >= 'a' && *p <= 'z')) {
            cmd = *p++;
        } else if (cmd == 0) {
            break;
        }

        const bool rel = (cmd >= 'a' && cmd <= 'z');
        switch (cmd) {
            case 'M': case 'm': {
                double x = read_num(), y = read_num();
                if (rel) { x += cx; y += cy; }
                path.moveTo(x, y);
                cx = sx = x; cy = sy = y;
                cmd = rel ? 'l' : 'L';
                prev_cmd = 'M';
                break;
            }
            case 'L': case 'l': {
                double x = read_num(), y = read_num();
                if (rel) { x += cx; y += cy; }
                path.lineTo(x, y);
                cx = x; cy = y;
                prev_cmd = 'L';
                break;
            }
            case 'H': case 'h': {
                double x = read_num();
                if (rel) x += cx;
                path.lineTo(x, cy);
                cx = x;
                prev_cmd = 'H';
                break;
            }
            case 'V': case 'v': {
                double y = read_num();
                if (rel) y += cy;
                path.lineTo(cx, y);
                cy = y;
                prev_cmd = 'V';
                break;
            }
            case 'C': case 'c': {
                double x1 = read_num(), y1 = read_num();
                double x2 = read_num(), y2 = read_num();
                double x = read_num(), y = read_num();
                if (rel) { x1 += cx; y1 += cy; x2 += cx; y2 += cy; x += cx; y += cy; }
                path.cubicTo(x1, y1, x2, y2, x, y);
                last_cpx = x2; last_cpy = y2;
                cx = x; cy = y;
                prev_cmd = 'C';
                break;
            }
            case 'S': case 's': {
                double x1 = cx, y1 = cy;
                if (prev_cmd == 'C' || prev_cmd == 'S') {
                    x1 = 2.0 * cx - last_cpx;
                    y1 = 2.0 * cy - last_cpy;
                }
                double x2 = read_num(), y2 = read_num();
                double x = read_num(), y = read_num();
                if (rel) { x2 += cx; y2 += cy; x += cx; y += cy; }
                path.cubicTo(x1, y1, x2, y2, x, y);
                last_cpx = x2; last_cpy = y2;
                cx = x; cy = y;
                prev_cmd = 'S';
                break;
            }
            case 'Q': case 'q': {
                double x1 = read_num(), y1 = read_num();
                double x = read_num(), y = read_num();
                if (rel) { x1 += cx; y1 += cy; x += cx; y += cy; }
                path.quadTo(x1, y1, x, y);
                last_cpx = x1; last_cpy = y1;
                cx = x; cy = y;
                prev_cmd = 'Q';
                break;
            }
            case 'A': case 'a': {
                double rx = read_num(), ry = read_num(), rot = read_num();
                bool la = read_flag(), sw = read_flag();
                double x = read_num(), y = read_num();
                if (rel) { x += cx; y += cy; }
                svg_arc_to(path, cx, cy, rx, ry, rot, la, sw, x, y);
                cx = x; cy = y;
                prev_cmd = 'A';
                break;
            }
            case 'Z': case 'z': {
                path.closeSubpath();
                cx = sx; cy = sy;
                prev_cmd = 'Z';
                cmd = 0;
                break;
            }
            default:
                if (!has_num()) cmd = 0;
                else (void)read_num();
                break;
        }
    }
    return path;
}

QString attr_val(const QString& tag, const QString& name) {
    const QRegularExpression re(QStringLiteral("\\b%1\\s*=\\s*\"([^\"]*)\"").arg(name));
    const auto m = re.match(tag);
    return m.hasMatch() ? m.captured(1) : QString();
}

QColor resolve_paint_color(const QString& raw, const QColor& current_color, double opacity) {
    if (raw.isEmpty() || raw == QStringLiteral("none")) return QColor();
    QColor c = (raw == QStringLiteral("currentColor")) ? current_color : QColor(raw);
    if (!c.isValid()) return QColor();
    c.setAlphaF(std::clamp(c.alphaF() * opacity, 0.0, 1.0));
    return c;
}

} // namespace

QPixmap render_svg_fragment(
    std::string_view svg_body,
    double viewbox_size,
    const QColor& color,
    int px_size,
    double stroke_width,
    bool fill_only
) {
    const int safe_px = std::max(8, px_size);
    double dpr = 1.0;
    if (auto* screen = QGuiApplication::primaryScreen()) {
        dpr = std::max(1.0, std::round(screen->devicePixelRatio()));
    }
    const int dev_px = static_cast<int>(std::round(safe_px * dpr));

    QPixmap pix(dev_px, dev_px);
    pix.fill(Qt::transparent);

#ifdef SUCURI_HAS_QT_SVG
    {
        const QString hex = color.name(QColor::HexRgb);
        const QString body = QString::fromUtf8(svg_body.data(), static_cast<int>(svg_body.size()));
        const QString svg = fill_only
            ? QStringLiteral("<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 %1 %1\" fill=\"%2\" color=\"%2\" stroke=\"none\">%3</svg>")
                  .arg(viewbox_size).arg(hex, body)
            : QStringLiteral("<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 %1 %1\" fill=\"none\" stroke=\"%2\" color=\"%2\" stroke-width=\"%3\" stroke-linecap=\"round\" stroke-linejoin=\"round\">%4</svg>")
                  .arg(viewbox_size).arg(hex).arg(stroke_width).arg(body);
        QSvgRenderer renderer(svg.toUtf8());
        QPainter p(&pix);
        p.setRenderHint(QPainter::Antialiasing, true);
        renderer.render(&p);
        pix.setDevicePixelRatio(dpr);
        return pix;
    }
#else
    QPainter p(&pix);
    p.setRenderHint(QPainter::Antialiasing, true);
    const double scale = static_cast<double>(dev_px) / viewbox_size;
    p.scale(scale, scale);

    const QString body = QString::fromUtf8(svg_body.data(), static_cast<int>(svg_body.size()));
    static const QRegularExpression kElemRe(QStringLiteral("<(path|circle|rect|polygon)\\b([^>]*)/>"));
    auto it = kElemRe.globalMatch(body);
    while (it.hasNext()) {
        const auto m = it.next();
        const QString tag = m.captured(1);
        const QString attrs = m.captured(2);

        const QString fill_attr = attr_val(attrs, QStringLiteral("fill"));
        const QString stroke_attr = attr_val(attrs, QStringLiteral("stroke"));
        const QString fo_str = attr_val(attrs, QStringLiteral("fill-opacity"));
        const QString so_str = attr_val(attrs, QStringLiteral("stroke-opacity"));
        const QString op_str = attr_val(attrs, QStringLiteral("opacity"));
        const double base_op = op_str.isEmpty() ? 1.0 : op_str.toDouble();
        const double fo = (fo_str.isEmpty() ? 1.0 : fo_str.toDouble()) * base_op;
        const double so = (so_str.isEmpty() ? 1.0 : so_str.toDouble()) * base_op;

        const QString eff_fill = fill_attr.isEmpty()
            ? (fill_only ? QStringLiteral("currentColor") : QStringLiteral("none"))
            : fill_attr;
        const QString eff_stroke = stroke_attr.isEmpty()
            ? (fill_only ? QStringLiteral("none") : QStringLiteral("currentColor"))
            : stroke_attr;

        const QColor fc = resolve_paint_color(eff_fill, color, fo);
        const QColor sc = resolve_paint_color(eff_stroke, color, so);

        QPainterPath shape;
        if (tag == QStringLiteral("path")) {
            shape = parse_svg_path_d(attr_val(attrs, QStringLiteral("d")));
        } else if (tag == QStringLiteral("circle")) {
            const double cx = attr_val(attrs, QStringLiteral("cx")).toDouble();
            const double cy = attr_val(attrs, QStringLiteral("cy")).toDouble();
            const double r = attr_val(attrs, QStringLiteral("r")).toDouble();
            shape.addEllipse(QPointF(cx, cy), r, r);
        } else if (tag == QStringLiteral("rect")) {
            const double x = attr_val(attrs, QStringLiteral("x")).toDouble();
            const double y = attr_val(attrs, QStringLiteral("y")).toDouble();
            const double w = attr_val(attrs, QStringLiteral("width")).toDouble();
            const double h = attr_val(attrs, QStringLiteral("height")).toDouble();
            const double rx = attr_val(attrs, QStringLiteral("rx")).toDouble();
            const double ry = attr_val(attrs, QStringLiteral("ry")).isEmpty() ? rx : attr_val(attrs, QStringLiteral("ry")).toDouble();
            if (rx > 0.0 || ry > 0.0) shape.addRoundedRect(QRectF(x, y, w, h), rx, ry);
            else shape.addRect(QRectF(x, y, w, h));
        } else if (tag == QStringLiteral("polygon")) {
            const QString pts = attr_val(attrs, QStringLiteral("points"));
            static const QRegularExpression kNumRe(QStringLiteral("-?[0-9]+(?:\\.[0-9]+)?"));
            auto pit = kNumRe.globalMatch(pts);
            QPolygonF poly;
            while (pit.hasNext()) {
                double x = pit.next().captured(0).toDouble();
                if (!pit.hasNext()) break;
                double y = pit.next().captured(0).toDouble();
                poly.append(QPointF(x, y));
            }
            if (!poly.isEmpty()) shape.addPolygon(poly);
            shape.closeSubpath();
        }

        if (fc.isValid()) p.fillPath(shape, fc);
        if (sc.isValid()) {
            QPen pen(sc, stroke_width, Qt::SolidLine, Qt::RoundCap, Qt::RoundJoin);
            p.strokePath(shape, pen);
        }
    }

    pix.setDevicePixelRatio(dpr);
    return pix;
#endif
}

QPixmap render_multicolor_svg_fragment(
    std::string_view svg_body,
    double viewbox_size,
    int px_size
) {
    const int safe_px = std::max(8, px_size);
    double dpr = 1.0;
    if (auto* screen = QGuiApplication::primaryScreen()) {
        dpr = std::max(1.0, std::round(screen->devicePixelRatio()));
    }
    const int dev_px = static_cast<int>(std::round(safe_px * dpr));

    QPixmap pix(dev_px, dev_px);
    pix.fill(Qt::transparent);

#ifdef SUCURI_HAS_QT_SVG
    {
        const QString body = QString::fromUtf8(svg_body.data(), static_cast<int>(svg_body.size()));
        const QString svg = QStringLiteral("<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 %1 %1\">%2</svg>")
                                .arg(viewbox_size).arg(body);
        QSvgRenderer renderer(svg.toUtf8());
        QPainter p(&pix);
        p.setRenderHint(QPainter::Antialiasing, true);
        renderer.render(&p);
        pix.setDevicePixelRatio(dpr);
        return pix;
    }
#else
    QPainter p(&pix);
    p.setRenderHint(QPainter::Antialiasing, true);
    const double scale = static_cast<double>(dev_px) / viewbox_size;
    p.scale(scale, scale);

    const QString body = QString::fromUtf8(svg_body.data(), static_cast<int>(svg_body.size()));
    static const QRegularExpression kElemRe(QStringLiteral("<(path|circle|rect|polygon)\\b([^>]*)/>"));
    auto it = kElemRe.globalMatch(body);
    while (it.hasNext()) {
        const auto m = it.next();
        const QString tag = m.captured(1);
        const QString attrs = m.captured(2);

        const QString fill_attr = attr_val(attrs, QStringLiteral("fill"));
        const QString stroke_attr = attr_val(attrs, QStringLiteral("stroke"));
        const QString sw_str = attr_val(attrs, QStringLiteral("stroke-width"));
        const QString fo_str = attr_val(attrs, QStringLiteral("fill-opacity"));
        const QString so_str = attr_val(attrs, QStringLiteral("stroke-opacity"));
        const QString op_str = attr_val(attrs, QStringLiteral("opacity"));
        const double base_op = op_str.isEmpty() ? 1.0 : op_str.toDouble();
        const double fo = (fo_str.isEmpty() ? 1.0 : fo_str.toDouble()) * base_op;
        const double so = (so_str.isEmpty() ? 1.0 : so_str.toDouble()) * base_op;

        const QColor fc = resolve_paint_color(
            fill_attr.isEmpty() ? QStringLiteral("none") : fill_attr, QColor(), fo);
        const QColor sc = resolve_paint_color(
            stroke_attr.isEmpty() ? QStringLiteral("none") : stroke_attr, QColor(), so);

        QPainterPath shape;
        if (tag == QStringLiteral("path")) {
            shape = parse_svg_path_d(attr_val(attrs, QStringLiteral("d")));
        } else if (tag == QStringLiteral("circle")) {
            const double cx = attr_val(attrs, QStringLiteral("cx")).toDouble();
            const double cy = attr_val(attrs, QStringLiteral("cy")).toDouble();
            const double r = attr_val(attrs, QStringLiteral("r")).toDouble();
            shape.addEllipse(QPointF(cx, cy), r, r);
        } else if (tag == QStringLiteral("rect")) {
            const double x = attr_val(attrs, QStringLiteral("x")).toDouble();
            const double y = attr_val(attrs, QStringLiteral("y")).toDouble();
            const double w = attr_val(attrs, QStringLiteral("width")).toDouble();
            const double h = attr_val(attrs, QStringLiteral("height")).toDouble();
            const double rx = attr_val(attrs, QStringLiteral("rx")).toDouble();
            const QString ry_s = attr_val(attrs, QStringLiteral("ry"));
            const double ry = ry_s.isEmpty() ? rx : ry_s.toDouble();
            if (rx > 0.0 || ry > 0.0) shape.addRoundedRect(QRectF(x, y, w, h), rx, ry);
            else shape.addRect(QRectF(x, y, w, h));
        } else if (tag == QStringLiteral("polygon")) {
            const QString pts = attr_val(attrs, QStringLiteral("points"));
            static const QRegularExpression kNumRe(QStringLiteral("-?[0-9]+(?:\\.[0-9]+)?"));
            auto pit = kNumRe.globalMatch(pts);
            QPolygonF poly;
            while (pit.hasNext()) {
                double x = pit.next().captured(0).toDouble();
                if (!pit.hasNext()) break;
                double y = pit.next().captured(0).toDouble();
                poly.append(QPointF(x, y));
            }
            if (!poly.isEmpty()) shape.addPolygon(poly);
            shape.closeSubpath();
        }

        if (fc.isValid()) p.fillPath(shape, fc);
        if (sc.isValid()) {
            const double sw = sw_str.isEmpty() ? 1.5 : sw_str.toDouble();
            QPen pen(sc, sw, Qt::SolidLine, Qt::RoundCap, Qt::RoundJoin);
            p.strokePath(shape, pen);
        }
    }

    pix.setDevicePixelRatio(dpr);
    return pix;
#endif
}

} // namespace sucuri
