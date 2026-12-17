#include "backend_gateway.hpp"

#include "protocol_client.hpp"

#include <QThread>

namespace sucuri {

BackendGateway::BackendGateway(QString worker_binary, QObject* parent)
    : QObject(parent), worker_binary_(std::move(worker_binary)) {}

BackendGateway::~BackendGateway() {
    for (auto& entry : slots_) {
        for (auto& slot : entry) {
            if (slot.client) slot.client->shutdown();
            if (slot.thread) {
                slot.thread->quit();
                slot.thread->wait(2000);
                delete slot.thread;
            }
            delete slot.client;
        }
    }
}

int BackendGateway::pool_size_for(const QString& module) {
    if (module == QStringLiteral("thumb")) return 4;
    if (module == QStringLiteral("hash")) return 2;
    if (module == QStringLiteral("archive")) return 2;
    return 1;
}

BackendGateway::Slot* BackendGateway::pick_slot(const QString& module) {
    auto& vec = slots_[module];
    // Prefer a ready slot with the least work in flight.
    Slot* best = nullptr;
    for (auto& slot : vec) {
        if (!slot.client || !slot.ready) continue;
        if (slot.client->is_running() && (!best || slot.client->inflight_count() < best->client->inflight_count()))
            best = &slot;
    }
    if (best) return best;
    // Grow the pool (bounded) or respawn a dead slot.
    if (static_cast<int>(vec.size()) < pool_size_for(module)) {
        vec.push_back(Slot{});
        Slot& slot = vec.back();
        slot.thread = new QThread(this);
        slot.client = new ProtocolClient(worker_binary_, module);
        slot.client->moveToThread(slot.thread);
        connect(slot.client, &ProtocolClient::responseReady, this, &BackendGateway::on_response);
        connect(slot.client, &ProtocolClient::eventReceived, this, &BackendGateway::on_event);
        connect(slot.client, &ProtocolClient::workerDied, this, &BackendGateway::on_worker_died);
        connect(slot.client, &ProtocolClient::started, this, [this, c = slot.client](bool ok) { on_started(c, ok); });
        slot.thread->start();
        QMetaObject::invokeMethod(slot.client, &ProtocolClient::start, Qt::QueuedConnection);
        return &slot;
    }
    for (auto& slot : vec) {
        if (slot.client && !slot.client->is_running()) {
            QMetaObject::invokeMethod(slot.client, &ProtocolClient::start, Qt::QueuedConnection);
            return &slot;
        }
    }
    return vec.empty() ? nullptr : &vec.front();
}

bool BackendGateway::call(const QString& module, const QString& method, const QJsonObject& params, ResponseCb cb) {
    Slot* slot = pick_slot(module);
    if (!slot || !slot->client) return false;
    const QString id = QStringLiteral("r%1").arg(next_seq_++);
    if (cb) pending_.insert(id, std::move(cb));
    slot->client->enqueue(id, method, params);
    return true;
}

void BackendGateway::cancel_module(const QString& module) {
    auto it = slots_.find(module);
    if (it == slots_.end()) return;
    for (auto& slot : it.value()) {
        if (slot.client) slot.client->drop_queued();
    }
}

void BackendGateway::on_response(const QString& id, const QJsonObject& result, const QJsonObject& error) {
    auto it = pending_.find(id);
    if (it == pending_.end()) return;
    ResponseCb cb = std::move(it.value());
    pending_.erase(it);
    cb(result, error);
}

void BackendGateway::on_event(const QString& module, const QString& event, const QString& job_id, const QJsonObject& params) {
    if (event_handler_) event_handler_(module, event, job_id, params);
}

void BackendGateway::on_worker_died(const QString& module) {
    auto it = slots_.find(module);
    if (it == slots_.end()) return;
    for (auto& slot : it.value()) {
        if (slot.client && !slot.client->is_running()) slot.ready = false;
    }
}

void BackendGateway::on_started(ProtocolClient* who, bool ok) {
    for (auto& entry : slots_) {
        for (auto& slot : entry) {
            if (slot.client == who) slot.ready = ok;
        }
    }
}

} // namespace sucuri
