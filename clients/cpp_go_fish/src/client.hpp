#pragma once
#include "async_transport.hpp"
#include "ramserver/v1/ramserver.pb.h"
#include <chrono>
#include <condition_variable>
#include <mutex>
#include <optional>

namespace ram {
namespace pb = ramserver::v1;
// A numbered menu is valid only for the snapshot that produced it.
struct LegalActions {
    std::string session_id;
    std::uint64_t state_version = 0;
    pb::LegalActionsResponse response;
};
// Public requests are foreground operations. The reader updates snapshots independently.
class Client {
  public:
    explicit Client(std::uint32_t max_frame = TcpTransport::default_max_frame,
                    std::chrono::milliseconds timeout = std::chrono::seconds(10))
        : transport_(max_frame), timeout_(timeout) {
    }
    ~Client() {
        close();
    }
    pb::ConnectResponse connect(const std::string& host, const std::string& port);
    pb::AuthResponse authenticate(const std::string& display_name);
    pb::ListSessionsResponse list_sessions();
    pb::StateUpdate create_session(bool private_session = false);
    pb::StateUpdate join_session(const std::string& id_or_token);
    pb::StateUpdate quick_match();
    void leave_session();
    pb::StateUpdate set_ready(bool ready);
    LegalActions legal_actions(const pb::StateUpdate& displayed);
    pb::StateUpdate submit_action(const LegalActions& actions, std::size_t index);
    // Wait for a meaningful session/result change, not a heartbeat or unrelated reply.
    bool wait_for_update(const pb::StateUpdate& displayed, bool had_result,
                         std::chrono::milliseconds timeout);
    std::optional<pb::StateUpdate> session() const;
    std::optional<pb::StateUpdate> last_game_state() const;
    std::optional<pb::MatchResult> match_result() const;
    std::string player_id() const;
    bool connected() const;
    std::string connection_error() const;
    void close() noexcept;

  private:
    pb::ServerMessage request(pb::ClientMessage message, const LegalActions* guard = nullptr);
    void check_actions_locked(const LegalActions& actions) const;
    pb::StateUpdate join(const std::string& id, bool create, bool private_session);
    std::string require_session() const;
    void receive(std::string payload);
    void failed(std::string error);
    AsyncTransport transport_;
    std::chrono::milliseconds timeout_;
    mutable std::mutex mutex_;
    std::condition_variable changed_;
    bool connected_ = false;
    std::string error_, player_id_;
    std::optional<pb::StateUpdate> session_;
    std::optional<pb::MatchResult> result_;
    std::optional<pb::StateUpdate> last_game_state_;
    std::uint64_t next_sequence_ = 1, pending_ = 0;
    pb::ClientMessage::PayloadCase pending_kind_ = pb::ClientMessage::PAYLOAD_NOT_SET;
    std::optional<pb::ServerMessage> reply_;
};
} // namespace ram
