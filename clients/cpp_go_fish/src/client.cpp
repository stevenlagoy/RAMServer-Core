#include "client.hpp"
#include <stdexcept>

namespace ram {
namespace {
using Message = pb::ServerMessage;
void expect(bool condition, const char* type) {
    if (!condition)
        throw std::runtime_error(std::string("Expected ") + type);
}
} // namespace
void Client::failed(std::string error) {
    {
        std::lock_guard lock(mutex_);
        connected_ = false;
        if (error_.empty())
            error_ = std::move(error);
    }
    changed_.notify_all();
}
void Client::receive(std::string payload) {
    Message message;
    if (!message.ParseFromString(payload) || message.payload_case() == Message::PAYLOAD_NOT_SET)
        throw std::runtime_error("Invalid server message");
    {
        std::lock_guard lock(mutex_);
        const bool direct = message.in_reply_to() != 0;
        if (direct && (message.in_reply_to() != pending_ || reply_))
            throw std::runtime_error("Unexpected reply sequence");
        if (message.has_auth_response() && direct)
            player_id_ = message.auth_response().player_id();
        if (message.has_state_update()) {
            const auto& state = message.state_update();
            if (direct && pending_kind_ == pb::ClientMessage::kJoinSessionRequest) {
                session_ = state;
                result_.reset();
                last_game_state_.reset();
            } else if (session_ && session_->session_id() == state.session_id() &&
                       state.state_version() >= session_->state_version()) {
                if (state.status() == pb::SESSION_STATUS_IN_PROGRESS &&
                    session_->status() != pb::SESSION_STATUS_IN_PROGRESS) {
                    result_.reset();
                    last_game_state_.reset();
                }
                session_ = state;
            }
            if (session_ && session_->session_id() == state.session_id() &&
                session_->status() == pb::SESSION_STATUS_IN_PROGRESS)
                last_game_state_ = *session_;
        }
        if (message.has_match_result() && session_ &&
            message.match_result().session_id() == session_->session_id())
            result_ = message.match_result();
        if (message.has_leave_session_response() && direct && session_ &&
            message.leave_session_response().session_id() == session_->session_id()) {
            session_.reset();
            result_.reset();
            last_game_state_.reset();
        }
        if (direct)
            reply_ = std::move(message);
        else if (message.has_error_response())
            throw std::runtime_error("Uncorrelated server error: " +
                                     message.error_response().message());
    }
    changed_.notify_all();
}
void Client::check_actions_locked(const LegalActions& actions) const {
    if (!session_ || session_->session_id() != actions.session_id ||
        session_->state_version() != actions.state_version ||
        session_->status() != pb::SESSION_STATUS_IN_PROGRESS ||
        session_->active_player_id() != player_id_ || result_)
        throw std::runtime_error("Game state changed; select an action from the latest menu");
}
Message Client::request(pb::ClientMessage message, const LegalActions* guard) {
    std::unique_lock lock(mutex_);
    if (!connected_)
        throw std::runtime_error(error_.empty() ? "Not connected" : error_);
    if (guard)
        check_actions_locked(*guard);
    if (pending_)
        throw std::logic_error("Only one outstanding request is supported");
    message.set_sequence(next_sequence_++);
    std::string payload;
    if (!message.SerializeToString(&payload) || payload.empty())
        throw std::runtime_error("Could not serialize request");
    pending_ = message.sequence();
    pending_kind_ = message.payload_case();
    reply_.reset();
    try {
        transport_.send(payload);
    } catch (...) {
        pending_ = 0;
        throw;
    }
    if (!changed_.wait_for(lock, timeout_, [this] { return reply_.has_value() || !connected_; })) {
        error_ = "Request timed out; connection closed because its outcome is unknown";
        connected_ = false;
        pending_ = 0;
        lock.unlock();
        transport_.close();
        throw std::runtime_error(
            "Request timed out; connection closed because its outcome is unknown");
    }
    pending_ = 0;
    if (!reply_)
        throw std::runtime_error(error_.empty() ? "Disconnected" : error_);
    auto response = std::move(*reply_);
    reply_.reset();
    if (response.has_error_response()) {
        const auto& e = response.error_response();
        throw std::runtime_error(pb::ErrorCode_Name(e.code()) + ": " + e.message());
    }
    return response;
}
pb::ConnectResponse Client::connect(const std::string& host, const std::string& port) {
    {
        std::lock_guard lock(mutex_);
        connected_ = true;
        error_.clear();
    }
    try {
        transport_.connect(
            host, port, [this](std::string p) { receive(std::move(p)); },
            [this](std::string e) { failed(std::move(e)); });
        pb::ClientMessage message;
        auto* c = message.mutable_connect_request();
        c->set_protocol_version("1.4");
        c->set_client_name("ramserver-cpp-go-fish");
        auto reply = request(std::move(message));
        expect(reply.has_connect_response(), "ConnectResponse");
        return reply.connect_response();
    } catch (...) {
        close();
        throw;
    }
}
pb::AuthResponse Client::authenticate(const std::string& name) {
    pb::ClientMessage m;
    m.mutable_auth_request()->set_display_name(name);
    auto r = request(std::move(m));
    expect(r.has_auth_response(), "AuthResponse");
    return r.auth_response();
}
pb::ListSessionsResponse Client::list_sessions() {
    pb::ClientMessage m;
    m.mutable_list_sessions_request()->set_game_id("gofish");
    auto r = request(std::move(m));
    expect(r.has_list_sessions_response(), "ListSessionsResponse");
    return r.list_sessions_response();
}
pb::StateUpdate Client::join(const std::string& id, bool create, bool private_session) {
    pb::ClientMessage m;
    auto* j = m.mutable_join_session_request();
    j->set_game_id("gofish");
    j->set_session_id(id);
    j->set_create_new(create);
    j->set_private_session(private_session);
    auto r = request(std::move(m));
    expect(r.has_state_update(), "StateUpdate");
    return r.state_update();
}
pb::StateUpdate Client::create_session(bool priv) {
    return join("", true, priv);
}
pb::StateUpdate Client::join_session(const std::string& id) {
    if (id.empty())
        throw std::invalid_argument("Session ID or token required");
    return join(id, false, false);
}
pb::StateUpdate Client::quick_match() {
    return join("", false, false);
}
std::string Client::require_session() const {
    std::lock_guard lock(mutex_);
    if (!session_)
        throw std::runtime_error("Not in a session");
    return session_->session_id();
}
void Client::leave_session() {
    pb::ClientMessage m;
    m.mutable_leave_session_request()->set_session_id(require_session());
    auto r = request(std::move(m));
    expect(r.has_leave_session_response(), "LeaveSessionResponse");
}
pb::StateUpdate Client::set_ready(bool ready) {
    pb::ClientMessage m;
    auto* q = m.mutable_set_ready_request();
    q->set_session_id(require_session());
    q->set_ready(ready);
    auto r = request(std::move(m));
    expect(r.has_state_update(), "StateUpdate");
    return r.state_update();
}
LegalActions Client::legal_actions(const pb::StateUpdate& displayed) {
    LegalActions actions{displayed.session_id(), displayed.state_version(), {}};
    pb::ClientMessage m;
    m.mutable_legal_actions_request()->set_session_id(actions.session_id);
    auto r = request(std::move(m), &actions);
    expect(r.has_legal_actions_response(), "LegalActionsResponse");
    actions.response = r.legal_actions_response();
    {
        std::lock_guard lock(mutex_);
        check_actions_locked(actions);
        expect(actions.response.player_id() == player_id_, "legal actions for current player");
    }
    return actions;
}
pb::StateUpdate Client::submit_action(const LegalActions& actions, std::size_t index) {
    if (index >= static_cast<std::size_t>(actions.response.legal_actions_size()))
        throw std::out_of_range("Select a valid action number");
    pb::ClientMessage m;
    auto* q = m.mutable_action_request();
    q->set_session_id(actions.session_id);
    q->set_expected_state_version(actions.state_version);
    q->set_encoded_action(actions.response.legal_actions(static_cast<int>(index)).payload());
    auto r = request(std::move(m), &actions);
    expect(r.has_state_update(), "StateUpdate");
    return r.state_update();
}
bool Client::wait_for_update(const pb::StateUpdate& displayed, bool had_result,
                             std::chrono::milliseconds timeout) {
    std::unique_lock lock(mutex_);
    return changed_.wait_for(lock, timeout, [&] {
        return !connected_ || !session_ || session_->session_id() != displayed.session_id() ||
               session_->state_version() != displayed.state_version() ||
               session_->status() != displayed.status() || result_.has_value() != had_result;
    });
}
std::optional<pb::StateUpdate> Client::last_game_state() const {
    std::lock_guard lock(mutex_);
    return last_game_state_;
}
std::optional<pb::StateUpdate> Client::session() const {
    std::lock_guard lock(mutex_);
    return session_;
}
std::optional<pb::MatchResult> Client::match_result() const {
    std::lock_guard lock(mutex_);
    return result_;
}
std::string Client::player_id() const {
    std::lock_guard lock(mutex_);
    return player_id_;
}
bool Client::connected() const {
    std::lock_guard lock(mutex_);
    return connected_;
}
std::string Client::connection_error() const {
    std::lock_guard lock(mutex_);
    return error_;
}
void Client::close() noexcept {
    transport_.close();
    {
        std::lock_guard lock(mutex_);
        connected_ = false;
        session_.reset();
        result_.reset();
        last_game_state_.reset();
    }
    changed_.notify_all();
}
} // namespace ram
