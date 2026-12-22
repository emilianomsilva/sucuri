#include "sucuri_core.h"
#include "sucuri_ui.h"

#include "app/main_window.hpp"
#include "explorer/explorer_pane.hpp"
#include "widgets/sidebar_widget.hpp"

#include <QAbstractItemView>
#include <QApplication>
#include <QDir>
#include <QElapsedTimer>
#include <QFile>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QListWidget>
#include <QStandardItemModel>
#include <QTemporaryDir>
#include <QThread>
#include <QTreeView>
#include <cstdlib>
#include <functional>
#include <iostream>

namespace {

SucuriCoreHandle g_core = nullptr;

SucuriCoreHandle core_of(void*) { return g_core; }

void putScript(const QString& dir, const QString& name, const QString& body) {
    const QString path = dir + QLatin1Char('/') + name;
    QFile f(path);
    if (!f.open(QIODevice::WriteOnly | QIODevice::Truncate)) {
        std::cerr << "cannot write script " << path.toStdString() << "\n";
        std::exit(2);
    }
    f.write(body.toUtf8());
    f.close();
    QFile::setPermissions(path, QFileDevice::ReadOwner | QFileDevice::WriteOwner | QFileDevice::ExeOwner |
                                    QFileDevice::ReadGroup | QFileDevice::ExeGroup |
                                    QFileDevice::ReadOther | QFileDevice::ExeOther);
}

bool waitUntil(const std::function<bool()>& pred, int timeout_ms = 8000) {
    QElapsedTimer timer;
    timer.start();
    while (timer.elapsed() < timeout_ms) {
        if (pred()) return true;
        QCoreApplication::processEvents(QEventLoop::AllEvents, 20);
        QThread::msleep(10);
    }
    return pred();
}

QListWidgetItem* findItem(QListWidget* list, const QString& text) {
    if (!list) return nullptr;
    for (int i = 0; i < list->count(); ++i) {
        auto* item = list->item(i);
        if (item && item->text() == text) return item;
    }
    return nullptr;
}

QListWidget* findSidebarListWithItem(sucuri::SidebarWidget* sidebar, const QString& text) {
    if (!sidebar) return nullptr;
    for (auto* list : sidebar->findChildren<QListWidget*>()) {
        if (findItem(list, text)) return list;
    }
    return nullptr;
}

QListWidgetItem* findAnySidebarItem(sucuri::SidebarWidget* sidebar, const QString& text, QListWidget** outList = nullptr) {
    QListWidget* list = findSidebarListWithItem(sidebar, text);
    if (list && outList) *outList = list;
    return list ? findItem(list, text) : nullptr;
}

bool modelHasEntry(sucuri::ExplorerPane* ep, const QString& name) {
    if (!ep) return false;
    for (auto* view : ep->findChildren<QAbstractItemView*>()) {
        auto* model = view->model();
        if (!model) continue;
        for (int r = 0; r < model->rowCount(); ++r) {
            if (model->index(r, 0).data(Qt::DisplayRole).toString() == name) return true;
        }
    }
    return false;
}

QString readText(const QString& path) {
    QFile f(path);
    if (!f.open(QIODevice::ReadOnly)) return {};
    return QString::fromUtf8(f.readAll());
}

} // namespace

int main(int argc, char** argv) {
    if (argc < 2) {
        std::cerr << "usage: test_ui_wiring <sucuri-worker>\n";
        return 2;
    }
    const QString worker = QString::fromLocal8Bit(argv[1]);

    QTemporaryDir tmp;
    if (!tmp.isValid()) {
        std::cerr << "cannot create temp dir\n";
        return 2;
    }
    const QString root = tmp.path();
    const QString home = root + "/home";
    const QString folder = home + "/requested-folder";
    const QString other = home + "/other-folder";
    const QString mountDir = root + "/mnt-backup";
    const QString fakeBin = root + "/bin";
    const QString fakeState = root + "/fake-mounted";
    const QString fakeCalls = root + "/fake-calls.log";
    const QString configDir = root + "/config";
    const QString dataDir = root + "/data";
    const QString cacheDir = root + "/cache";
    const QString runtimeDir = root + "/runtime";
    for (const QString& d : {home, folder, other, mountDir, fakeBin, configDir, dataDir, cacheDir, runtimeDir}) {
        if (!QDir().mkpath(d)) {
            std::cerr << "cannot mkdir " << d.toStdString() << "\n";
            return 2;
        }
    }
    QFile::setPermissions(runtimeDir, QFileDevice::ReadOwner | QFileDevice::WriteOwner | QFileDevice::ExeOwner);

    // Visible + hidden files for the hidden-toggle end-to-end test.
    {
        QFile f(folder + "/visible.txt");
        f.open(QIODevice::WriteOnly);
        f.write("visible\n");
    }
    {
        QFile f(folder + "/.hidden.txt");
        f.open(QIODevice::WriteOnly);
        f.write("hidden\n");
    }

    // Fake disk tooling so mount/unmount actions exercise the full
    // UI -> callback -> core -> Go system worker -> event -> UI path.
    putScript(fakeBin, "lsblk",
        "#!/bin/sh\n"
        "if [ -f \"$FAKE_STATE\" ]; then\n"
        "cat <<EOF\n"
        "{\"blockdevices\":[{\"name\":\"sdc1\",\"path\":\"/dev/sdc1\",\"type\":\"part\",\"fstype\":\"vfat\",\"label\":\"Backup\",\"size\":1000000,\"rm\":true,\"mountpoint\":\"$FAKE_MOUNT_DIR\"}]}\n"
        "EOF\n"
        "else\n"
        "cat <<EOF\n"
        "{\"blockdevices\":[{\"name\":\"sdc1\",\"path\":\"/dev/sdc1\",\"type\":\"part\",\"fstype\":\"vfat\",\"label\":\"Backup\",\"size\":1000000,\"rm\":true,\"mountpoint\":null}]}\n"
        "EOF\n"
        "fi\n");
    putScript(fakeBin, "udisksctl",
        "#!/bin/sh\n"
        "printf '%s\\n' \"$*\" >> \"$FAKE_CALLS\"\n"
        "case \"$1\" in\n"
        "  mount) : > \"$FAKE_STATE\" ;;\n"
        "  unmount) rm -f \"$FAKE_STATE\" ;;\n"
        "  power-off) rm -f \"$FAKE_STATE\" ;;\n"
        "esac\n"
        "exit 0\n");
    putScript(fakeBin, "findmnt",
        "#!/bin/sh\n"
        "case \"$*\" in\n"
        "  *--source*) printf '%s\\n' \"$FAKE_MOUNT_DIR\" ;;\n"
        "  *) printf '%s\\n' \"/dev/sdc1\" ;;\n"
        "esac\n"
        "exit 0\n");
    putScript(fakeBin, "gio", "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$FAKE_CALLS\"\nexit 0\n");

    qputenv("HOME", home.toUtf8());
    qputenv("XDG_CONFIG_HOME", configDir.toUtf8());
    qputenv("XDG_DATA_HOME", dataDir.toUtf8());
    qputenv("XDG_CACHE_HOME", cacheDir.toUtf8());
    qputenv("XDG_RUNTIME_DIR", runtimeDir.toUtf8());
    qputenv("QT_QPA_PLATFORM", "offscreen");
    qputenv("FAKE_STATE", fakeState.toUtf8());
    qputenv("FAKE_CALLS", fakeCalls.toUtf8());
    qputenv("FAKE_MOUNT_DIR", mountDir.toUtf8());
    qputenv("PATH", (fakeBin + ":" + qEnvironmentVariable("PATH")).toUtf8());

    // Callbacks forward into the core exactly like app/main.cpp does.
    SucuriCallbacks cb{};
    cb.abi_version = SUCURI_UI_ABI_VERSION;
    cb.struct_size = sizeof(SucuriCallbacks);
    cb.user_data = nullptr;
    cb.on_navigate = [](void* ud, const char* pid, const char* tid, const char* path, const char* opts) {
        sucuri_core_navigate(core_of(ud), pid, tid, path, opts);
    };
    cb.on_open_paths = [](void* ud, const char* json) { sucuri_core_open_paths(core_of(ud), json); };
    cb.on_request_thumbnail = [](void* ud, const char* path, int32_t sz) { sucuri_core_request_thumbnail(core_of(ud), path, sz); };
    cb.on_request_preview = [](void* ud, const char* path) { sucuri_core_request_preview(core_of(ud), path); };
    cb.on_request_pdf_page = [](void* ud, const char* path, int32_t page, double zoom) {
        sucuri_core_request_pdf_page(core_of(ud), path, page, zoom);
    };
    cb.on_sizer_request = [](void* ud, const char* pid, const char* paths) { sucuri_core_sizer_request(core_of(ud), pid, paths); };
    cb.on_search_start = [](void* ud, const char* jid, const char* opts) { sucuri_core_search_start(core_of(ud), jid, opts); };
    cb.on_search_stop = [](void* ud, const char* jid) { sucuri_core_search_stop(core_of(ud), jid); };
    cb.on_global_find = [](void* ud, const char* q) { sucuri_core_global_find(core_of(ud), q); };
    cb.on_transfer_control = [](void* ud, const char* jid, const char* op) { sucuri_core_transfer_control(core_of(ud), jid, op); };
    cb.on_transfer_resolve = [](void* ud, const char* jid, const char* cid, const char* ch, int32_t all) {
        sucuri_core_transfer_resolve(core_of(ud), jid, cid, ch, all);
    };
    cb.on_pty_open = [](void* ud, const char* sid, int32_t c, int32_t r, const char* cwd) {
        sucuri_core_pty_open(core_of(ud), sid, c, r, cwd);
    };
    cb.on_pty_input = [](void* ud, const char* sid, const char* data, size_t len) {
        sucuri_core_pty_input(core_of(ud), sid, data, len);
    };
    cb.on_pty_resize = [](void* ud, const char* sid, int32_t c, int32_t r) { sucuri_core_pty_resize(core_of(ud), sid, c, r); };
    cb.on_pty_close = [](void* ud, const char* sid) { sucuri_core_pty_close(core_of(ud), sid); };
    cb.on_settings_changed = [](void* ud, const char* json) { sucuri_core_settings_changed(core_of(ud), json); };
    cb.on_layout_changed = [](void* ud, const char* json) { sucuri_core_layout_changed(core_of(ud), json); };
    cb.on_bookmarks_changed = [](void* ud, const char* json) { sucuri_core_bookmarks_changed(core_of(ud), json); };
    cb.on_action = [](void* ud, const char* id, const char* payload) { sucuri_core_action(core_of(ud), id, payload); };
    cb.on_close = [](void* ud, const char* ws, const char* sl) { sucuri_core_close(core_of(ud), ws, sl); };

    char arg0[] = "test_ui_wiring";
    char* argv_ui[] = {arg0, nullptr};
    SucuriAppHandle app = sucuri_ui_create(1, argv_ui, &cb);
    if (!app) {
        std::cerr << "FAIL: sucuri_ui_create\n";
        return 1;
    }
    g_core = sucuri_core_create(worker.toUtf8().constData());
    if (!g_core) {
        std::cerr << "FAIL: sucuri_core_create\n";
        sucuri_ui_destroy(app);
        return 1;
    }
    sucuri_core_set_ui_app(g_core, app);
    sucuri_core_bootstrap(g_core, folder.toUtf8().constData());

    bool ok = true;
    auto check = [&](bool cond, const char* what) {
        if (!cond) {
            std::cerr << "FAIL: " << what << "\n";
            ok = false;
        } else {
            std::cout << "PASS: " << what << "\n";
        }
    };

    sucuri::MainWindow* window = nullptr;
    if (!waitUntil([&]() {
            for (QWidget* w : QApplication::topLevelWidgets()) {
                if ((window = qobject_cast<sucuri::MainWindow*>(w))) return true;
            }
            return false;
        })) {
        check(false, "MainWindow created");
    }
    if (!window) return 1;

    auto* sidebar = window->findChild<sucuri::SidebarWidget*>();
    auto* explorer = window->findChild<sucuri::ExplorerPane*>();
    check(sidebar != nullptr, "SidebarWidget present");
    check(explorer != nullptr, "ExplorerPane present");
    if (!sidebar || !explorer) return 1;

    // 1. Explicit folder wins over restored session; listing arrives.
    check(waitUntil([&]() { return explorer->current_path() == folder; }), "explicit folder opened");
    check(waitUntil([&]() { return modelHasEntry(explorer, QStringLiteral("visible.txt")); }),
          "folder listing delivered to UI");
    check(!modelHasEntry(explorer, QStringLiteral(".hidden.txt")), "hidden file absent initially");

    // 2. Hidden toggle end-to-end: UI dispatch -> core -> Go fs.list -> UI model.
    window->dispatch_command(QStringLiteral("view.hidden"));
    check(waitUntil([&]() { return modelHasEntry(explorer, QStringLiteral(".hidden.txt")); }),
          "hidden toggle on refreshes UI listing showing dotfile");
    window->dispatch_command(QStringLiteral("view.hidden"));
    check(waitUntil([&]() { return !modelHasEntry(explorer, QStringLiteral(".hidden.txt")); }),
          "hidden toggle off refreshes UI listing hiding dotfile");

    // 3. Sidebar virtual roots point to the expected paths.
    const struct { const char* label; const char* uri; } virtuals[] = {
        {"Trash", "trash://"},
        {"Starred", "starred://"},
        {"Recent", "recent://"},
        {"Bookmarks", "bookmarks://"},
    };
    check(waitUntil([&]() { return findAnySidebarItem(sidebar, QStringLiteral("Trash")) != nullptr; }),
          "sidebar places loaded from Go backend");
    for (const auto& v : virtuals) {
        QListWidget* list = nullptr;
        QListWidgetItem* item = findAnySidebarItem(sidebar, QString::fromUtf8(v.label), &list);
        check(item != nullptr, "sidebar virtual item present");
        if (item && list) {
            list->itemClicked(item);
            check(waitUntil([&]() { return explorer->current_path() == QString::fromUtf8(v.uri); }),
                  "clicking sidebar virtual root navigates to expected path");
        }
    }

    // Return to the folder for drive tests.
    explorer->navigate_to(folder, true);
    check(waitUntil([&]() { return explorer->current_path() == folder; }), "navigate back to folder");

    // 4. Mountable drive appears automatically, click mounts, event refreshes UI,
    // clicking mounted drive navigates, unmount/eject actions route to backend.
    QListWidget* drivesList = nullptr;
    check(waitUntil([&]() {
              drivesList = findSidebarListWithItem(sidebar, QStringLiteral("Backup"));
              return drivesList != nullptr;
          }),
          "unmounted device appears in sidebar drives list");
    QListWidgetItem* driveItem = drivesList ? findItem(drivesList, QStringLiteral("Backup")) : nullptr;
    check(driveItem && driveItem->toolTip().contains(QStringLiteral("Click to mount")),
          "unmounted drive has mount tooltip");
    if (driveItem && drivesList) {
        drivesList->itemClicked(driveItem);
        check(waitUntil([&]() { return readText(fakeCalls).contains(QStringLiteral("mount -b /dev/sdc1")); }),
              "clicking mountable drive invokes system.mount through core and Go worker");
        check(waitUntil([&]() {
                  QListWidget* dl = findSidebarListWithItem(sidebar, QStringLiteral("Backup"));
                  auto* it = dl ? findItem(dl, QStringLiteral("Backup")) : nullptr;
                  return it && it->toolTip().contains(mountDir) && !it->toolTip().contains(QStringLiteral("Click to mount"));
              }),
              "system.drives_changed event refreshes sidebar to mounted drive");
        // Click the now-mounted drive and verify navigation to its mount point.
        QListWidget* dl = findSidebarListWithItem(sidebar, QStringLiteral("Backup"));
        QListWidgetItem* mountedItem = dl ? findItem(dl, QStringLiteral("Backup")) : nullptr;
        if (mountedItem && dl) {
            dl->itemClicked(mountedItem);
            check(waitUntil([&]() { return explorer->current_path() == mountDir; }),
                  "clicking mounted drive navigates to mount point");
        }
        // Unmount signal wired to core -> Go worker -> fake udisksctl -> UI refresh.
        sidebar->unmount_requested(mountDir);
        check(waitUntil([&]() { return readText(fakeCalls).contains(QStringLiteral("unmount -b /dev/sdc1")); }),
              "sidebar unmount action invokes backend");
        check(waitUntil([&]() {
                  QListWidget* dl2 = findSidebarListWithItem(sidebar, QStringLiteral("Backup"));
                  auto* it = dl2 ? findItem(dl2, QStringLiteral("Backup")) : nullptr;
                  return it && it->toolTip().contains(QStringLiteral("Click to mount"));
              }),
              "sidebar returns to mountable state after unmount event");
        sidebar->eject_requested(mountDir);
        check(waitUntil([&]() { return readText(fakeCalls).contains(QStringLiteral("power-off -b /dev/sdc1")); }),
              "sidebar eject action invokes backend");
    }

    // 5. Core action wiring: restore/empty trash, star toggle, recent removal,
    // and remote mount action all reach the Go backend.
    auto coreAction = [&](const QString& id, const QJsonObject& payload) {
        const QByteArray p = QJsonDocument(payload).toJson(QJsonDocument::Compact);
        sucuri_core_action(g_core, id.toUtf8().constData(), p.constData());
    };
    const QString actionFile = folder + "/action.txt";
    {
        QFile f(actionFile);
        f.open(QIODevice::WriteOnly);
        f.write("action payload\n");
    }
    const QString trashFiles = dataDir + "/Trash/files";
    coreAction(QStringLiteral("fs.trash"), QJsonObject{{QStringLiteral("paths"), QJsonArray{actionFile}}});
    check(waitUntil([&]() { return !QFile::exists(actionFile) && QDir(trashFiles).entryList(QDir::AllEntries | QDir::NoDotAndDotDot).size() == 1; }),
          "fs.trash action moves file into Trash");
    QString trashedFile;
    for (const QString& name : QDir(trashFiles).entryList(QDir::AllEntries | QDir::NoDotAndDotDot)) {
        trashedFile = trashFiles + "/" + name;
    }
    coreAction(QStringLiteral("fs.restore"), QJsonObject{{QStringLiteral("paths"), QJsonArray{trashedFile}}});
    check(waitUntil([&]() { return QFile::exists(actionFile) && QDir(trashFiles).entryList(QDir::AllEntries | QDir::NoDotAndDotDot).isEmpty(); }),
          "fs.restore action returns trashed file");
    coreAction(QStringLiteral("fs.trash"), QJsonObject{{QStringLiteral("paths"), QJsonArray{actionFile}}});
    check(waitUntil([&]() { return !QFile::exists(actionFile); }), "second trash action");
    coreAction(QStringLiteral("fs.empty_trash"), QJsonObject{{QStringLiteral("paths"), QJsonArray{}}});
    check(waitUntil([&]() { return QDir(trashFiles).entryList(QDir::AllEntries | QDir::NoDotAndDotDot).isEmpty() && !QFile::exists(actionFile); }),
          "fs.empty_trash action clears Trash");

    const QString starredJson = configDir + "/sucuri/starred.json";
    const QString starPrefix = configDir + "/sucuri/";
    coreAction(QStringLiteral("file.toggleStar"), QJsonObject{{QStringLiteral("path"), actionFile}});
    check(waitUntil([&]() { return readText(starPrefix + "starred.json").contains(actionFile); }),
          "file.toggleStar adds starred path");
    coreAction(QStringLiteral("file.toggleStar"), QJsonObject{{QStringLiteral("path"), actionFile}});
    check(waitUntil([&]() { return !readText(starPrefix + "starred.json").contains(actionFile); }),
          "file.toggleStar toggles starred path off");

    const QString recentJson = starPrefix + "recent.json";
    check(waitUntil([&]() { return readText(recentJson).contains(folder); }),
          "navigated folder recorded in recent state");
    coreAction(QStringLiteral("fs.remove_recent"), QJsonObject{{QStringLiteral("paths"), QJsonArray{folder}}});
    check(waitUntil([&]() { return !readText(recentJson).contains(folder); }),
          "fs.remove_recent removes recent path");

    coreAction(QStringLiteral("gvfs.mount_remote"), QJsonObject{{QStringLiteral("uri"), QStringLiteral("sftp://demo@example.com/")}});
    check(waitUntil([&]() { return readText(fakeCalls).contains(QStringLiteral("mount sftp://demo@example.com/")); }),
          "gvfs.mount_remote action invokes gio mount through core and Go worker");
    Q_UNUSED(starredJson);

    SucuriCoreHandle core = g_core;
    g_core = nullptr;
    sucuri_core_destroy(core);
    sucuri_ui_destroy(app);
    return ok ? 0 : 1;
}
