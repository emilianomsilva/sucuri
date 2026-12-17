#pragma once

#include "core/i18n.hpp"

#include <QIcon>
#include <QString>
#include <QStringList>
#include <QWidget>
#include <vector>

class QHBoxLayout;
class QLabel;
class QPushButton;

namespace sucuri {

class AppBar : public QWidget {
    Q_OBJECT

public:
    explicit AppBar(Translator* translator, QWidget* parent = nullptr);

    void set_inline_toolbar(QWidget* toolbar);
    void set_toolbar_mode(const QString& mode);
    QString toolbar_mode() const { return toolbar_mode_; }
    void set_ribbon_tabs(const QStringList& labels, int active_index, bool expanded);
    void set_app_icon(const QIcon& icon);
    void refresh_icons();
    void retranslate();

signals:
    void ribbon_tab_clicked(int index);
    void toolbar_mode_changed(const QString& mode);
    void palette_requested();
    void settings_requested();

private:
    Translator* tr_ = nullptr;
    QString toolbar_mode_ = QStringLiteral("ribbon");
    QLabel* icon_label_ = nullptr;
    QLabel* title_label_ = nullptr;
    QWidget* ribbon_tabs_widget_ = nullptr;
    QHBoxLayout* ribbon_tabs_layout_ = nullptr;
    std::vector<QPushButton*> tab_buttons_;
    QWidget* inline_toolbar_ = nullptr;
    QHBoxLayout* inline_slot_ = nullptr;
    QPushButton* palette_btn_ = nullptr;
    QPushButton* settings_btn_ = nullptr;
    QPushButton* mode_btn_ = nullptr;
};

} // namespace sucuri
