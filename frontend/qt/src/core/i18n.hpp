#pragma once

#include <QMap>
#include <QString>
#include <string_view>

namespace sucuri {

class Translator {
public:
    explicit Translator(const QString& locale = QStringLiteral("en-US"));

    static QString normalize_locale(const QString& raw);
    void set_locale(const QString& locale);
    QString locale() const { return locale_; }

    QString t(std::string_view key, const QString& fallback = QString()) const;
    QString tf(std::string_view key, const QMap<QString, QString>& params, const QString& fallback = QString()) const;

private:
    QString locale_;
    bool is_pt_br_ = false;
};

} // namespace sucuri
