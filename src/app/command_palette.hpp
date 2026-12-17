#pragma once

#include "core/i18n.hpp"
#include "core/types.hpp"

#include <QDialog>
#include <QString>
#include <vector>

class QLineEdit;
class QListWidget;

namespace sucuri {

class CommandPalette : public QDialog {
    Q_OBJECT

public:
    explicit CommandPalette(Translator* translator, QWidget* parent = nullptr);

    void set_commands(const std::vector<CommandInfo>& commands);
    void open_palette();

signals:
    void command_triggered(const QString& command_id);

protected:
    bool eventFilter(QObject* obj, QEvent* event) override;

private:
    void filter_commands(const QString& query);
    void activate_current();
    void move_selection(int delta);

    Translator* tr_ = nullptr;
    QLineEdit* input_ = nullptr;
    QListWidget* list_ = nullptr;
    std::vector<CommandInfo> commands_;
};

} // namespace sucuri
