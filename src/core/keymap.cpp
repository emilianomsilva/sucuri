#include "core/keymap.hpp"

#include <QStringList>

namespace sucuri {

const std::vector<ShortcutEntry>& Keymap::catalog() {
    static const std::vector<ShortcutEntry> kCatalog = {
        // Navigation (6)
        {QStringLiteral("nav.up"), QStringLiteral("commands.goUp"), QStringLiteral("Go Up"), QStringLiteral("Alt+ArrowUp"), true},
        {QStringLiteral("nav.back"), QStringLiteral("commands.back"), QStringLiteral("Back"), QStringLiteral("Alt+ArrowLeft"), true},
        {QStringLiteral("nav.forward"), QStringLiteral("commands.forward"), QStringLiteral("Forward"), QStringLiteral("Alt+ArrowRight"), true},
        {QStringLiteral("nav.home"), QStringLiteral("commands.goHome"), QStringLiteral("Go Home"), QStringLiteral("Alt+Home"), true},
        {QStringLiteral("nav.address"), QStringLiteral("commands.focusAddress"), QStringLiteral("Focus Address Bar"), QStringLiteral("Ctrl+L"), true},
        {QStringLiteral("nav.bookmarkCurrent"), QStringLiteral("commands.bookmarkCurrent"), QStringLiteral("Bookmark Current Folder"), QStringLiteral("Ctrl+D"), true},

        // Tabs (5)
        {QStringLiteral("tab.new"), QStringLiteral("commands.newTab"), QStringLiteral("New Tab"), QStringLiteral("Ctrl+T"), true},
        {QStringLiteral("tab.close"), QStringLiteral("commands.closeTab"), QStringLiteral("Close Tab"), QStringLiteral("Ctrl+W"), true},
        {QStringLiteral("tab.restoreClosed"), QStringLiteral("commands.restoreClosedTab"), QStringLiteral("Restore Closed Tab"), QStringLiteral("Ctrl+Shift+T"), true},
        {QStringLiteral("tab.next"), QStringLiteral("commands.nextTab"), QStringLiteral("Next Tab"), QStringLiteral("Ctrl+PageDown"), true},
        {QStringLiteral("tab.prev"), QStringLiteral("commands.prevTab"), QStringLiteral("Previous Tab"), QStringLiteral("Ctrl+PageUp"), true},

        // Views (6)
        {QStringLiteral("view.hidden"), QStringLiteral("commands.toggleHidden"), QStringLiteral("Toggle Hidden Files"), QStringLiteral("Ctrl+H"), true},
        {QStringLiteral("view.list"), QStringLiteral("commands.viewList"), QStringLiteral("List View"), QStringLiteral("Alt+1"), true},
        {QStringLiteral("view.grid"), QStringLiteral("commands.viewGrid"), QStringLiteral("Grid View"), QStringLiteral("Alt+2"), true},
        {QStringLiteral("view.columns"), QStringLiteral("commands.viewColumns"), QStringLiteral("Columns View"), QStringLiteral("Alt+3"), false},
        {QStringLiteral("view.details"), QStringLiteral("commands.viewDetails"), QStringLiteral("Details View"), QStringLiteral("Alt+4"), true},
        {QStringLiteral("view.tree"), QStringLiteral("commands.viewTree"), QStringLiteral("Tree View"), QStringLiteral("Alt+5"), false},

        // File ops (16)
        {QStringLiteral("file.newFolder"), QStringLiteral("commands.newFolder"), QStringLiteral("New Folder"), QStringLiteral("Ctrl+Shift+N"), true},
        {QStringLiteral("file.newFile"), QStringLiteral("commands.newFile"), QStringLiteral("New File"), QStringLiteral("Ctrl+Shift+F"), true},
        {QStringLiteral("file.newWindow"), QStringLiteral("commands.newWindow"), QStringLiteral("New Window"), QStringLiteral("Ctrl+N"), true},
        {QStringLiteral("file.selectAll"), QStringLiteral("commands.selectAll"), QStringLiteral("Select All"), QStringLiteral("Ctrl+A"), true},
        {QStringLiteral("file.invertSelection"), QStringLiteral("commands.invertSelection"), QStringLiteral("Invert Selection"), QStringLiteral("Ctrl+Shift+I"), true},
        {QStringLiteral("file.rename"), QStringLiteral("commands.rename"), QStringLiteral("Rename"), QStringLiteral("F2"), true},
        {QStringLiteral("file.batchRename"), QStringLiteral("commands.batchRename"), QStringLiteral("Batch Rename"), QStringLiteral("Alt+R"), false},
        {QStringLiteral("file.trash"), QStringLiteral("commands.trash"), QStringLiteral("Move to Trash"), QStringLiteral("Delete"), true},
        {QStringLiteral("file.delete"), QStringLiteral("commands.deletePermanent"), QStringLiteral("Delete Permanently"), QStringLiteral("Shift+Delete"), true},
        {QStringLiteral("file.copy"), QStringLiteral("commands.copy"), QStringLiteral("Copy"), QStringLiteral("Ctrl+C"), true},
        {QStringLiteral("file.cut"), QStringLiteral("commands.cut"), QStringLiteral("Cut"), QStringLiteral("Ctrl+X"), true},
        {QStringLiteral("file.paste"), QStringLiteral("commands.paste"), QStringLiteral("Paste"), QStringLiteral("Ctrl+V"), true},
        {QStringLiteral("file.copyPath"), QStringLiteral("commands.copyPath"), QStringLiteral("Copy Path"), QStringLiteral("Ctrl+Shift+C"), true},
        {QStringLiteral("file.undo"), QStringLiteral("commands.undo"), QStringLiteral("Undo"), QStringLiteral("Ctrl+Z"), true},
        {QStringLiteral("file.redo"), QStringLiteral("commands.redo"), QStringLiteral("Redo"), QStringLiteral("Ctrl+Shift+Z"), true},
        {QStringLiteral("file.properties"), QStringLiteral("commands.properties"), QStringLiteral("Properties"), QStringLiteral("Alt+Enter"), true},

        // Splits & Panes (10)
        {QStringLiteral("split.vertical"), QStringLiteral("commands.splitRight"), QStringLiteral("Split Right"), QStringLiteral("Ctrl+\\"), false},
        {QStringLiteral("split.horizontal"), QStringLiteral("commands.splitDown"), QStringLiteral("Split Down"), QStringLiteral("Ctrl+Shift+\\"), false},
        {QStringLiteral("pane.close"), QStringLiteral("commands.closePane"), QStringLiteral("Close Pane"), QStringLiteral("Ctrl+Shift+W"), false},
        {QStringLiteral("pane.next"), QStringLiteral("commands.nextPane"), QStringLiteral("Next Pane"), QStringLiteral("F6"), true},
        {QStringLiteral("pane.prev"), QStringLiteral("commands.prevPane"), QStringLiteral("Previous Pane"), QStringLiteral("Shift+F6"), true},
        {QStringLiteral("pane.focusLeft"), QStringLiteral("commands.focusLeft"), QStringLiteral("Focus Left Pane"), QStringLiteral("Ctrl+Alt+ArrowLeft"), false},
        {QStringLiteral("pane.focusRight"), QStringLiteral("commands.focusRight"), QStringLiteral("Focus Right Pane"), QStringLiteral("Ctrl+Alt+ArrowRight"), false},
        {QStringLiteral("pane.focusUp"), QStringLiteral("commands.focusUp"), QStringLiteral("Focus Upper Pane"), QStringLiteral("Ctrl+Alt+ArrowUp"), false},
        {QStringLiteral("pane.focusDown"), QStringLiteral("commands.focusDown"), QStringLiteral("Focus Lower Pane"), QStringLiteral("Ctrl+Alt+ArrowDown"), false},
        {QStringLiteral("pane.swap"), QStringLiteral("commands.swapPanes"), QStringLiteral("Swap Panes"), QStringLiteral("Ctrl+Shift+S"), false},

        // Tools & App (12)
        {QStringLiteral("tools.search"), QStringLiteral("commands.search"), QStringLiteral("Search"), QStringLiteral("Ctrl+F"), true},
        {QStringLiteral("tools.palette"), QStringLiteral("commands.commandPalette"), QStringLiteral("Command Palette"), QStringLiteral("Ctrl+K"), false},
        {QStringLiteral("tools.globalFinder"), QStringLiteral("commands.globalFinder"), QStringLiteral("Global Finder"), QStringLiteral("Ctrl+P"), false},
        {QStringLiteral("tools.ribbon"), QStringLiteral("commands.toggleRibbon"), QStringLiteral("Toggle Toolbar Mode"), QStringLiteral("Ctrl+F1"), false},
        {QStringLiteral("tools.sidebar"), QStringLiteral("commands.toggleSidebar"), QStringLiteral("Toggle Sidebar"), QStringLiteral("Ctrl+B"), true},
        {QStringLiteral("tools.settings"), QStringLiteral("commands.settings"), QStringLiteral("Settings"), QStringLiteral("Ctrl+,"), true},
        {QStringLiteral("tools.theme"), QStringLiteral("commands.cycleTheme"), QStringLiteral("Cycle Theme"), QStringLiteral("Alt+T"), false},
        {QStringLiteral("tools.quicklook"), QStringLiteral("commands.quicklook"), QStringLiteral("Quick Look / Preview"), QStringLiteral("Space"), true},
        {QStringLiteral("tools.terminal"), QStringLiteral("commands.toggleTerminal"), QStringLiteral("Toggle Terminal"), QStringLiteral("Ctrl+`"), false},
        {QStringLiteral("app.fullscreen"), QStringLiteral("commands.fullscreen"), QStringLiteral("Fullscreen"), QStringLiteral("F11"), true},
        {QStringLiteral("refresh"), QStringLiteral("commands.refresh"), QStringLiteral("Refresh"), QStringLiteral("F5"), true},
        {QStringLiteral("toggle_transfers"), QStringLiteral("commands.transfers"), QStringLiteral("Transfers"), QStringLiteral("Ctrl+J"), true},
    };
    return kCatalog;
}

QMap<QString, QString> Keymap::default_bindings() {
    QMap<QString, QString> out;
    for (const auto& e : catalog()) {
        out.insert(e.id, e.default_binding);
    }
    return out;
}

QMap<QString, QString> Keymap::profile_overrides(const QString& profile) {
    QMap<QString, QString> out;
    if (profile == QStringLiteral("finder")) {
        out.insert(QStringLiteral("file.trash"), QStringLiteral("Ctrl+Backspace"));
        out.insert(QStringLiteral("file.properties"), QStringLiteral("Ctrl+I"));
        out.insert(QStringLiteral("nav.up"), QStringLiteral("Ctrl+ArrowUp"));
    } else if (profile == QStringLiteral("vim")) {
        out.insert(QStringLiteral("pane.focusLeft"), QStringLiteral("Ctrl+Alt+H"));
        out.insert(QStringLiteral("pane.focusDown"), QStringLiteral("Ctrl+Alt+J"));
        out.insert(QStringLiteral("pane.focusUp"), QStringLiteral("Ctrl+Alt+K"));
        out.insert(QStringLiteral("pane.focusRight"), QStringLiteral("Ctrl+Alt+L"));
    }
    return out;
}

QString Keymap::normalize_binding(const QString& raw) {
    QString s = raw.trimmed();
    if (s.isEmpty()) return {};
    s.replace(QStringLiteral("++"), QStringLiteral("+Plus"));
    const QStringList parts = s.split(QLatin1Char('+'), Qt::SkipEmptyParts);
    bool ctrl = false, meta = false, alt = false, shift = false;
    QString key;
    for (const QString& raw_p : parts) {
        const QString low = raw_p.trimmed().toLower();
        if (low == QStringLiteral("ctrl") || low == QStringLiteral("control") || low == QStringLiteral("mod")) ctrl = true;
        else if (low == QStringLiteral("meta") || low == QStringLiteral("cmd") || low == QStringLiteral("super")) meta = true;
        else if (low == QStringLiteral("alt") || low == QStringLiteral("option")) alt = true;
        else if (low == QStringLiteral("shift")) shift = true;
        else {
            if (low == QStringLiteral("esc") || low == QStringLiteral("escape")) key = QStringLiteral("Escape");
            else if (low == QStringLiteral("space") || low == QStringLiteral("spacebar")) key = QStringLiteral("Space");
            else if (low == QStringLiteral("del") || low == QStringLiteral("delete")) key = QStringLiteral("Delete");
            else if (low == QStringLiteral("ins") || low == QStringLiteral("insert")) key = QStringLiteral("Insert");
            else if (low == QStringLiteral("up") || low == QStringLiteral("arrowup")) key = QStringLiteral("ArrowUp");
            else if (low == QStringLiteral("down") || low == QStringLiteral("arrowdown")) key = QStringLiteral("ArrowDown");
            else if (low == QStringLiteral("left") || low == QStringLiteral("arrowleft")) key = QStringLiteral("ArrowLeft");
            else if (low == QStringLiteral("right") || low == QStringLiteral("arrowright")) key = QStringLiteral("ArrowRight");
            else if (low == QStringLiteral("pgup") || low == QStringLiteral("pageup")) key = QStringLiteral("PageUp");
            else if (low == QStringLiteral("pgdn") || low == QStringLiteral("pagedown")) key = QStringLiteral("PageDown");
            else if (low == QStringLiteral("return") || low == QStringLiteral("enter")) key = QStringLiteral("Enter");
            else if (low == QStringLiteral("backspace")) key = QStringLiteral("Backspace");
            else if (low == QStringLiteral("home")) key = QStringLiteral("Home");
            else if (low == QStringLiteral("end")) key = QStringLiteral("End");
            else if (low == QStringLiteral("tab")) key = QStringLiteral("Tab");
            else if (low == QStringLiteral("plus")) key = QStringLiteral("Plus");
            else if (raw_p.size() == 1) key = raw_p.toUpper();
            else key = raw_p.trimmed();
        }
    }
    if (key.isEmpty()) return {};
    QStringList out;
    if (ctrl) out.append(QStringLiteral("Ctrl"));
    if (meta) out.append(QStringLiteral("Meta"));
    if (alt) out.append(QStringLiteral("Alt"));
    if (shift) out.append(QStringLiteral("Shift"));
    out.append(key);
    return out.join(QLatin1Char('+'));
}

QKeySequence Keymap::to_qkeysequence(const QString& canonical) {
    if (canonical.trimmed().isEmpty()) return {};
    QString qt = canonical;
    qt.replace(QStringLiteral("ArrowUp"), QStringLiteral("Up"));
    qt.replace(QStringLiteral("ArrowDown"), QStringLiteral("Down"));
    qt.replace(QStringLiteral("ArrowLeft"), QStringLiteral("Left"));
    qt.replace(QStringLiteral("ArrowRight"), QStringLiteral("Right"));
    qt.replace(QStringLiteral("Escape"), QStringLiteral("Esc"));
    qt.replace(QStringLiteral("Delete"), QStringLiteral("Del"));
    qt.replace(QStringLiteral("Insert"), QStringLiteral("Ins"));
    qt.replace(QStringLiteral("PageUp"), QStringLiteral("PgUp"));
    qt.replace(QStringLiteral("PageDown"), QStringLiteral("PgDown"));
    qt.replace(QStringLiteral("Enter"), QStringLiteral("Return"));
    qt.replace(QStringLiteral("Plus"), QStringLiteral("+"));
    const QKeySequence seq(qt, QKeySequence::PortableText);
    return (seq.count() == 1) ? seq : QKeySequence();
}

ResolvedKeymap Keymap::resolve(const QString& profile, const QMap<QString, QString>& custom) {
    ResolvedKeymap res;
    res.bindings = default_bindings();

    const auto prof = profile_overrides(profile);
    for (auto it = prof.begin(); it != prof.end(); ++it) {
        res.bindings.insert(it.key(), it.value());
    }
    for (auto it = custom.begin(); it != custom.end(); ++it) {
        if (it.value().trimmed().isEmpty()) {
            res.bindings.insert(it.key(), QString());
        } else {
            const QString norm = normalize_binding(it.value());
            if (!norm.isEmpty()) res.bindings.insert(it.key(), norm);
        }
    }

    QMap<QString, QStringList> by_seq;
    for (auto it = res.bindings.begin(); it != res.bindings.end(); ++it) {
        if (it.value().isEmpty()) continue;
        by_seq[it.value().toLower()].append(it.key());
    }
    for (auto it = by_seq.begin(); it != by_seq.end(); ++it) {
        if (it.value().size() > 1) {
            res.conflicts.insert(it.key(), it.value());
        }
    }
    return res;
}

bool Keymap::allowed_in_text_input(const QString& action_id) {
    static const QSet<QString> kAllowed = {
        QStringLiteral("app.fullscreen"),
        QStringLiteral("split.horizontal"),
        QStringLiteral("split.vertical"),
        QStringLiteral("tab.close"),
        QStringLiteral("tab.new"),
        QStringLiteral("tools.globalFinder"),
        QStringLiteral("tools.palette"),
        QStringLiteral("tools.search"),
        QStringLiteral("tools.settings"),
        QStringLiteral("tools.sidebar"),
        QStringLiteral("tools.terminal"),
    };
    return kAllowed.contains(action_id);
}

} // namespace sucuri
