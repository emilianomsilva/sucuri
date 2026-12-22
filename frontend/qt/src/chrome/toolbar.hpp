#pragma once

#include "core/i18n.hpp"
#include "core/types.hpp"

#include <QMap>
#include <QWidget>
#include <vector>

class QPushButton;

namespace sucuri {

class MinimalToolbar : public QWidget {
    Q_OBJECT

public:
    explicit MinimalToolbar(Translator* translator, QWidget* parent = nullptr);

    void rebuild(const QMap<QString, QString>& shortcuts);
    void refresh_icons();

signals:
    void command_clicked(const QString& command_id);

private:
    Translator* tr_ = nullptr;
    std::vector<std::pair<QString, QPushButton*>> buttons_;
};

} // namespace sucuri
