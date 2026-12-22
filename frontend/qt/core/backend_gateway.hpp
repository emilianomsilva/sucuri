#pragma once

#include <QHash>
#include <QJsonObject>
#include <QObject>
#include <QString>
#include <functional>
#include <vector>

class QThread;

namespace sucuri {

class ProtocolClient;

// Owns one ProtocolClient (on its own thread) per worker slot and
// routes requests/responses/events between the AppHost (GUI thread)
// and the backends. Slow modules (thumb/hash/archive) get a small
// pool; everything else gets a single persistent worker, spawned
// lazily on first use and respawned after exit.
class BackendGateway : public QObject {
    Q_OBJECT

public:
    using ResponseCb = std::function<void(const QJsonObject& result, const QJsonObject& error)>;
    using EventHandler = std::function<void(const QString& module, const QString& event,
                                            const QString& job_id, const QJsonObject& params)>;

    explicit BackendGateway(QString worker_binary, QObject* parent = nullptr);
    ~BackendGateway() override;

    void setEventHandler(EventHandler handler) { event_handler_ = std::move(handler); }

    // Returns false when no worker could be started for the module.
    bool call(const QString& module, const QString& method, const QJsonObject& params,
              ResponseCb cb = nullptr);
    // Drop queued-but-unsent frames for a module (superseded jobs).
    void cancel_module(const QString& module);

private:
    struct Slot {
        ProtocolClient* client = nullptr;
        QThread* thread = nullptr;
        bool ready = false;
    };

    Slot* pick_slot(const QString& module);
    static int pool_size_for(const QString& module);

    QString worker_binary_;
    QHash<QString, std::vector<Slot>> slots_;
    QHash<QString, ResponseCb> pending_;
    uint64_t next_seq_ = 1;
    EventHandler event_handler_;

private slots:
    void on_response(const QString& id, const QJsonObject& result, const QJsonObject& error);
    void on_event(const QString& module, const QString& event, const QString& job_id, const QJsonObject& params);
    void on_worker_died(const QString& module);
    void on_started(ProtocolClient* who, bool ok);
};

} // namespace sucuri
