#pragma once

#include "core/i18n.hpp"

#include <QStringList>
#include <QTimer>
#include <QWidget>

class QLineEdit;
class QListWidget;

namespace sucuri {

class GlobalFinder : public QWidget {
    Q_OBJECT

public:
    explicit GlobalFinder(Translator* translator, QWidget* parent = nullptr);

    void set_results(const QStringList& paths);
    void focus_input();

signals:
    void query_changed(const QString& query);
    void activated(const QString& path);
    void closed();

protected:
    bool eventFilter(QObject* obj, QEvent* event) override;
    void keyPressEvent(QKeyEvent* event) override;

private:
    Translator* tr_ = nullptr;
    QLineEdit* input_ = nullptr;
    QListWidget* list_ = nullptr;
    QTimer debounce_;
};

} // namespace sucuri
