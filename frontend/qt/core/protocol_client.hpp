#pragma once

#include <QByteArray>
#include <QHash>
#include <QJsonObject>
#include <QObject>
#include <QProcess>
#include <QQueue>
#include <QSet>
#include <QString>
#include <atomic>

class QTimer;

namespace sucuri {

// One Protocol v1 worker connection (framing, handshake, pipelining).
// Lives entirely on its own QThread: call start() there, enqueue()
// from any thread (queued internally), and receive results via the
// responseReady/eventReceived signals (queued to the receiver).
class ProtocolClient : public QObject {
    Q_OBJECT

public:
    static constexpr int kMaxInflight = 16;
    static constexpr int kRequestTimeoutMs = 10000;

    ProtocolClient(QString binary_path, QString module, QObject* parent = nullptr);
    ~ProtocolClient() override;

    const QString& module() const { return module_; }
    bool is_running() const { return running_.load(); }
    int inflight_count() const { return inflight_.load(); }

    // Must be called on this object's thread (after moveToThread).
    bool start();
    // Thread-safe: queues the request on the client thread.
    void enqueue(const QString& id, const QString& method, const QJsonObject& params);
    // Thread-safe: graceful protocol.shutdown on the client thread.
    void shutdown();
    // Thread-safe: drop frames still waiting to be written (they never reach
    // the worker). Used to discard superseded sizer jobs.
    void drop_queued();

signals:
    void started(bool ok);
    void responseReady(QString id, QJsonObject result, QJsonObject error);
    void eventReceived(QString module, QString event, QString job_id, QJsonObject params);
    void workerDied(QString module);

private slots:
    void on_ready_read();
    void on_finished(int exit_code, QProcess::ExitStatus status);
    void on_timeout_scan();

private:
    void pump();
    void dispatch_frame(const QByteArray& payload);
    void fail_all(const QString& code, const QString& message);
    QByteArray make_frame(const QString& id, const QString& method, const QJsonObject& params);

    QString binary_path_;
    QString module_;
    QProcess* process_ = nullptr;
    QByteArray read_buf_;
    qsizetype read_off_ = 0;
    QQueue<QPair<QString, QByteArray>> out_queue_;
    QSet<QString> inflight_ids_;
    QHash<QString, qint64> deadlines_;
    QTimer* scan_timer_ = nullptr;
    bool hello_queued_ = false;
    std::atomic<int> inflight_{0};
    std::atomic<bool> running_{false};
};

} // namespace sucuri
