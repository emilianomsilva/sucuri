#include "protocol_client.hpp"

#include <QDateTime>
#include <QJsonDocument>
#include <QTimer>
#include <QtEndian>
#include <cstring>

namespace sucuri {

ProtocolClient::ProtocolClient(QString binary_path, QString module, QObject* parent)
    : QObject(parent), binary_path_(std::move(binary_path)), module_(std::move(module)) {
    // Queue the handshake first so FIFO ordering guarantees it is the
    // first frame on the wire, even if enqueue() races start().
    QJsonObject hello;
    hello.insert(QStringLiteral("protocol_version"), 1);
    hello.insert(QStringLiteral("client"), QStringLiteral("sucuri-core"));
    hello.insert(QStringLiteral("client_version"), QStringLiteral("1.0.0"));
    out_queue_.enqueue(qMakePair(QStringLiteral("hello"), make_frame(QStringLiteral("hello"), QStringLiteral("protocol.hello"), hello)));
    hello_queued_ = true;
}

ProtocolClient::~ProtocolClient() {
    if (process_ && process_->state() != QProcess::NotRunning) {
        process_->terminate();
        process_->waitForFinished(300);
    }
}

QByteArray ProtocolClient::make_frame(const QString& id, const QString& method, const QJsonObject& params) {
    QJsonObject req;
    req.insert(QStringLiteral("type"), QStringLiteral("request"));
    req.insert(QStringLiteral("id"), id);
    req.insert(QStringLiteral("method"), method);
    req.insert(QStringLiteral("params"), params);
    const QByteArray json = QJsonDocument(req).toJson(QJsonDocument::Compact);
    const uint32_t len_be = qToBigEndian(static_cast<uint32_t>(json.size()));
    QByteArray frame(reinterpret_cast<const char*>(&len_be), 4);
    frame.append(json);
    return frame;
}

bool ProtocolClient::start() {
    if (process_ && process_->state() == QProcess::Running) {
        emit started(true);
        return true;
    }
    process_ = new QProcess(this);
    connect(process_, &QProcess::readyReadStandardOutput, this, &ProtocolClient::on_ready_read);
    connect(process_, &QProcess::readyReadStandardError, this, [this]() {
        if (process_) (void)process_->readAllStandardError();  // drain: never block the worker on a full pipe
    });
    connect(process_, &QProcess::finished, this, &ProtocolClient::on_finished);
    process_->start(binary_path_, {module_});
    if (!process_->waitForStarted(3000)) {
        emit started(false);
        return false;
    }
    running_.store(true);
    scan_timer_ = new QTimer(this);
    connect(scan_timer_, &QTimer::timeout, this, &ProtocolClient::on_timeout_scan);
    scan_timer_->start(250);
    pump();
    emit started(true);
    return true;
}

void ProtocolClient::enqueue(const QString& id, const QString& method, const QJsonObject& params) {
    QMetaObject::invokeMethod(this, [this, id, method, params]() {
        out_queue_.enqueue(qMakePair(id, make_frame(id, method, params)));
        pump();
    }, Qt::QueuedConnection);
}

void ProtocolClient::shutdown() {
    QMetaObject::invokeMethod(this, [this]() {
        // Tear down timers on the thread that owns them so destroying the
        // client after its QThread has stopped never touches another
        // thread's timer state.
        if (scan_timer_) {
            scan_timer_->stop();
            delete scan_timer_;
            scan_timer_ = nullptr;
        }
        if (!process_ || process_->state() != QProcess::Running) return;
        const QByteArray frame = make_frame(QStringLiteral("shutdown"), QStringLiteral("protocol.shutdown"), {});
        process_->write(frame);
        if (!process_->waitForFinished(300) && process_->state() != QProcess::NotRunning) {
            process_->terminate();
            process_->waitForFinished(300);
        }
    }, Qt::BlockingQueuedConnection);
}

void ProtocolClient::drop_queued() {
    QMetaObject::invokeMethod(this, [this]() { out_queue_.clear(); }, Qt::QueuedConnection);
}

void ProtocolClient::pump() {
    if (!process_ || process_->state() != QProcess::Running) return;
    while (inflight_.load() < kMaxInflight && !out_queue_.isEmpty()) {
        const auto head = out_queue_.dequeue();
        process_->write(head.second);
        inflight_ids_.insert(head.first);
        deadlines_.insert(head.first, QDateTime::currentMSecsSinceEpoch() + kRequestTimeoutMs);
        inflight_.fetch_add(1);
    }
}

void ProtocolClient::on_timeout_scan() {
    if (deadlines_.isEmpty()) return;
    const qint64 now = QDateTime::currentMSecsSinceEpoch();
    QStringList expired;
    for (auto it = deadlines_.begin(); it != deadlines_.end(); ++it) {
        if (it.value() <= now) expired.append(it.key());
    }
    for (const QString& id : expired) {
        deadlines_.remove(id);
        if (inflight_ids_.remove(id)) inflight_.fetch_sub(1);
        QJsonObject err;
        err.insert(QStringLiteral("code"), QStringLiteral("timeout"));
        err.insert(QStringLiteral("message"), QStringLiteral("request timed out"));
        err.insert(QStringLiteral("retryable"), true);
        emit responseReady(id, {}, err);
    }
    if (!expired.isEmpty()) pump();
}

void ProtocolClient::on_ready_read() {
    read_buf_.append(process_->readAllStandardOutput());
    while (read_buf_.size() - read_off_ >= 4) {
        uint32_t len_be = 0;
        std::memcpy(&len_be, read_buf_.constData() + read_off_, 4);
        const uint32_t len = qFromBigEndian(len_be);
        if (len == 0 || len > 16u * 1024u * 1024u) {
            read_buf_.clear();
            read_off_ = 0;
            fail_all(QStringLiteral("internal_error"), QStringLiteral("invalid frame length from worker"));
            return;
        }
        if (read_buf_.size() - read_off_ < static_cast<qsizetype>(4 + len)) break;
        const QByteArray payload = read_buf_.mid(read_off_ + 4, static_cast<qsizetype>(len));
        read_off_ += 4 + static_cast<qsizetype>(len);
        dispatch_frame(payload);
    }
    // Compact occasionally instead of memmove per frame.
    if (read_off_ == read_buf_.size()) {
        read_buf_.clear();
        read_off_ = 0;
    } else if (read_off_ > 65536) {
        read_buf_.remove(0, read_off_);
        read_off_ = 0;
    }
}

void ProtocolClient::dispatch_frame(const QByteArray& payload) {
    const QJsonDocument doc = QJsonDocument::fromJson(payload);
    if (!doc.isObject()) return;
    const QJsonObject obj = doc.object();
    const QString type = obj.value(QStringLiteral("type")).toString();

    if (type == QStringLiteral("event")) {
        const QString ev = obj.value(QStringLiteral("event")).toString();
        QString jid = obj.value(QStringLiteral("job_id")).toVariant().toString();
        if (jid.isEmpty()) jid = obj.value(QStringLiteral("stream_id")).toVariant().toString();
        emit eventReceived(module_, ev, jid, obj.value(QStringLiteral("params")).toObject());
        return;
    }

    const QString id = obj.value(QStringLiteral("id")).toVariant().toString();
    const bool was_inflight = inflight_ids_.remove(id) > 0;
    if (was_inflight) {
        deadlines_.remove(id);
        inflight_.fetch_sub(1);
    }
    if (type == QStringLiteral("error") || (obj.contains(QStringLiteral("error")) && obj.value(QStringLiteral("error")).isObject())) {
        emit responseReady(id, {}, obj.value(QStringLiteral("error")).toObject());
    } else {
        emit responseReady(id, obj.value(QStringLiteral("result")).toObject(), {});
    }
    if (was_inflight) pump();
}

void ProtocolClient::fail_all(const QString& code, const QString& message) {
    QJsonObject err;
    err.insert(QStringLiteral("code"), code);
    err.insert(QStringLiteral("message"), message);
    err.insert(QStringLiteral("retryable"), false);
    const QStringList ids = inflight_ids_.values();
    inflight_ids_.clear();
    deadlines_.clear();
    inflight_.store(0);
    QQueue<QPair<QString, QByteArray>> queued;
    out_queue_.swap(queued);
    for (const QString& id : ids) emit responseReady(id, {}, err);
    for (const auto& q : queued) emit responseReady(q.first, {}, err);
}

void ProtocolClient::on_finished(int, QProcess::ExitStatus) {
    const bool was_running = running_.exchange(false);
    fail_all(QStringLiteral("closed"), QStringLiteral("worker exited"));
    if (was_running) emit workerDied(module_);
}

} // namespace sucuri
