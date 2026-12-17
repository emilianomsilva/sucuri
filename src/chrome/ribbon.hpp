#pragma once

#include "core/i18n.hpp"

#include <QMap>
#include <QString>
#include <QStringList>
#include <QWidget>
#include <vector>

class QResizeEvent;
class QScrollArea;
class QTabWidget;

namespace sucuri {

class Ribbon : public QWidget {
    Q_OBJECT

public:
    explicit Ribbon(Translator* translator, QWidget* parent = nullptr);

    void set_density(const QString& density);
    QString density() const { return density_; }
    void set_shortcuts(const QMap<QString, QString>& shortcuts);
    void set_current_tab(int index);
    int current_tab() const;
    QStringList tab_labels() const;
    void rebuild();

signals:
    void command_clicked(const QString& command_id);
    void tabs_changed();

protected:
    void resizeEvent(QResizeEvent* event) override;

private:
    struct RibbonCmd {
        const char* id;
        const char* key;
        const char* fallback;
    };
    struct RibbonSubgroup {
        const char* key;
        const char* fallback;
        std::vector<RibbonCmd> cmds;
    };

    QScrollArea* build_tab_page(const std::vector<RibbonSubgroup>& subgroups);
    void update_metrics();

    Translator* tr_ = nullptr;
    QString density_ = QStringLiteral("simplified");
    QMap<QString, QString> shortcuts_;
    QTabWidget* tabs_ = nullptr;
    std::vector<QScrollArea*> scroll_areas_;
    std::vector<QWidget*> pages_;
    bool updating_metrics_ = false;
};

} // namespace sucuri
