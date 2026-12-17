#include "core/i18n.hpp"
#include "generated/i18n_data.hpp"

#include <algorithm>

namespace sucuri {

namespace {

template <size_t N>
std::string_view lookup_sorted(const std::array<gen::I18nEntry, N>& table, std::string_view key) {
    auto it = std::lower_bound(table.begin(), table.end(), key,
        [](const gen::I18nEntry& e, std::string_view k) { return e.key < k; });
    if (it != table.end() && it->key == key) {
        return it->value;
    }
    return {};
}

} // namespace

Translator::Translator(const QString& locale) {
    set_locale(locale);
}

QString Translator::normalize_locale(const QString& raw) {
    QString s = raw.trimmed();
    if (s.isEmpty()) return QStringLiteral("en-US");
    const int dot = s.indexOf(QLatin1Char('.'));
    if (dot >= 0) s = s.left(dot);
    s.replace(QLatin1Char('_'), QLatin1Char('-'));
    const QString lower = s.toLower();
    if (lower == QStringLiteral("pt") || lower.startsWith(QStringLiteral("pt-"))) {
        return QStringLiteral("pt-BR");
    }
    if (lower == QStringLiteral("en") || lower.startsWith(QStringLiteral("en-"))) {
        return QStringLiteral("en-US");
    }
    return QStringLiteral("en-US");
}

void Translator::set_locale(const QString& locale) {
    locale_ = normalize_locale(locale);
    is_pt_br_ = (locale_ == QStringLiteral("pt-BR"));
}

QString Translator::t(std::string_view key, const QString& fallback) const {
    if (is_pt_br_) {
        std::string_view v = lookup_sorted(gen::kPtBr, key);
        if (!v.empty()) return QString::fromUtf8(v.data(), static_cast<int>(v.size()));
    }
    std::string_view v = lookup_sorted(gen::kEnUs, key);
    if (!v.empty()) return QString::fromUtf8(v.data(), static_cast<int>(v.size()));
    return fallback.isEmpty() ? QString::fromUtf8(key.data(), static_cast<int>(key.size())) : fallback;
}

QString Translator::tf(std::string_view key, const QMap<QString, QString>& params, const QString& fallback) const {
    QString out = t(key, fallback);
    for (auto it = params.begin(); it != params.end(); ++it) {
        out.replace(QStringLiteral("{%1}").arg(it.key()), it.value());
    }
    return out;
}

} // namespace sucuri
