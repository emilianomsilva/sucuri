#pragma once

#include <QString>
#include <QWidget>
#include <vector>

class QHBoxLayout;
class QLabel;
class QMouseEvent;
class QPushButton;
class QResizeEvent;

namespace sucuri {

class BreadcrumbsBar : public QWidget {
    Q_OBJECT

public:
    explicit BreadcrumbsBar(QWidget* parent = nullptr);
    void set_path(const QString& path);
    void refresh_icons();

signals:
    void path_selected(const QString& path);
    void edit_requested();

protected:
    void mousePressEvent(QMouseEvent* event) override;
    void mouseDoubleClickEvent(QMouseEvent* event) override;
    void resizeEvent(QResizeEvent* event) override;

private:
    void rebuild();
    void apply_elision();

    QString current_path_;
    QHBoxLayout* layout_ = nullptr;
    std::vector<QPushButton*> seg_buttons_;
    std::vector<QLabel*> separators_;
    QLabel* ellipsis_label_ = nullptr;
    QStringList seg_labels_;
};

} // namespace sucuri
