#pragma once

#include <QKeySequence>
#include <QMap>
#include <QSet>
#include <QString>
#include <QStringList>
#include <vector>

namespace sucuri {

struct ShortcutEntry {
    QString id;
    QString label_key;
    QString fallback_label;
    QString default_binding;
    bool nautilus_common = true;
};

struct ResolvedKeymap {
    QMap<QString, QString> bindings;              // id -> canonical sequence ("" if unbound)
    QMap<QString, QStringList> conflicts;         // lower(seq) -> colliding action ids (>1)
};

class Keymap {
public:
    static const std::vector<ShortcutEntry>& catalog();
    static QMap<QString, QString> default_bindings();
    static QMap<QString, QString> profile_overrides(const QString& profile);
    static ResolvedKeymap resolve(const QString& profile, const QMap<QString, QString>& custom);
    static QString normalize_binding(const QString& raw);
    static QKeySequence to_qkeysequence(const QString& canonical);
    static bool allowed_in_text_input(const QString& action_id);
};

} // namespace sucuri
