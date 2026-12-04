#include "client.hpp"
#include <future>
#include <iostream>
#include <stdexcept>

namespace asio = boost::asio;
using asio::ip::tcp;
namespace proto = ram::pb;
using namespace std::chrono_literals;
void check(bool ok, const char* msg) {
    if (!ok)
        throw std::runtime_error(msg);
}
void send_frame(tcp::socket& peer, std::string_view bytes) {
    const auto n = static_cast<std::uint32_t>(bytes.size());
    const std::array<unsigned char, 4> header{
        static_cast<unsigned char>(n >> 24), static_cast<unsigned char>(n >> 16),
        static_cast<unsigned char>(n >> 8), static_cast<unsigned char>(n)};
    asio::write(peer, asio::buffer(header));
    if (!bytes.empty())
        asio::write(peer, asio::buffer(bytes.data(), bytes.size()));
}
std::string read_frame(tcp::socket& peer) {
    std::array<unsigned char, 4> h{};
    asio::read(peer, asio::buffer(h));
    const auto n = (std::uint32_t(h[0]) << 24) | (std::uint32_t(h[1]) << 16) |
                   (std::uint32_t(h[2]) << 8) | h[3];
    check(n <= 65536, "Bad frame size");
    std::string s(n, '\0');
    if (n)
        asio::read(peer, asio::buffer(s));
    return s;
}
proto::ClientMessage request(tcp::socket& peer, std::uint64_t seq) {
    proto::ClientMessage m;
    check(m.ParseFromString(read_frame(peer)) && m.sequence() == seq, "Wrong client request");
    return m;
}
void send(tcp::socket& peer, const proto::ServerMessage& m) {
    send_frame(peer, m.SerializeAsString());
}
proto::ServerMessage state(std::uint64_t seq, std::uint64_t version,
                           const std::string& id = "session-1") {
    proto::ServerMessage m;
    m.set_in_reply_to(seq);
    auto* s = m.mutable_state_update();
    s->set_session_id(id);
    s->set_game_id("gofish");
    s->set_state_version(version);
    s->set_status(proto::SESSION_STATUS_WAITING);
    auto* p = s->add_players();
    p->set_player_id("player-1");
    p->set_display_name("Alice");
    p->set_connected(true);
    return m;
}
void handshake(tcp::socket& peer) {
    check(request(peer, 1).has_connect_request(), "Expected handshake");
    proto::ServerMessage m;
    m.set_in_reply_to(1);
    m.mutable_connect_response()->set_server_protocol_version("1.4");
    send(peer, m);
    check(request(peer, 2).auth_request().display_name() == "Alice", "Expected auth");
    m.Clear();
    m.set_in_reply_to(2);
    m.mutable_auth_response()->set_player_id("player-1");
    send(peer, m);
}
proto::ServerMessage playing(std::uint64_t seq, std::uint64_t version,
                             const std::string& active = "player-1") {
    auto m = state(seq, version);
    auto* s = m.mutable_state_update();
    s->set_status(proto::SESSION_STATUS_IN_PROGRESS);
    s->set_active_player_id(active);
    (*s->mutable_annotations())["hand"] = "A,2";
    return m;
}
void gameplay_test() {
    asio::io_context io;
    tcp::acceptor listener(io, {asio::ip::address_v4::loopback(), 0});
    const std::string binary("\x08\x00\x01", 3);
    auto server = std::async(std::launch::async, [&] {
        tcp::socket peer(io);
        listener.accept(peer);
        handshake(peer);
        check(request(peer, 3).has_join_session_request(), "Expected join");
        send(peer, state(3, 1));
        check(request(peer, 4).has_set_ready_request(), "Expected ready");
        send(peer, playing(4, 2));
        auto send_legal = [&](std::uint64_t seq) {
            check(request(peer, seq).legal_actions_request().session_id() == "session-1",
                  "Wrong legal actions request");
            proto::ServerMessage m;
            m.set_in_reply_to(seq);
            auto* legal = m.mutable_legal_actions_response();
            legal->set_player_id("player-1");
            auto* spec = legal->add_legal_actions();
            spec->set_description("Deal cards");
            spec->set_payload(binary);
            send(peer, m);
        };
        send_legal(5);
        // Verify stale action rejection before send: list forces processing of a newer snapshot.
        check(request(peer, 6).has_list_sessions_request(), "Expected list");
        send(peer, playing(0, 3));
        proto::ServerMessage m;
        m.set_in_reply_to(6);
        m.mutable_list_sessions_response();
        send(peer, m);
        send_legal(7);
        auto q = request(peer, 8).action_request();
        check(q.session_id() == "session-1" && q.expected_state_version() == 3 &&
                  q.encoded_action() == binary,
              "Incorrect action payload/version");
        m.Clear();
        m.set_in_reply_to(8);
        m.mutable_error_response()->set_code(proto::ERROR_CODE_STALE_STATE);
        m.mutable_error_response()->set_message("stale test");
        send(peer, m);
        send_legal(9);
        q = request(peer, 10).action_request();
        check(q.encoded_action() == binary, "Binary action corrupted");
        send(peer, playing(10, 4, "player-2"));
        m.Clear();
        auto* result = m.mutable_match_result();
        result->set_session_id("session-1");
        result->add_winner_player_ids("player-1");
        result->set_reason(proto::MATCH_END_REASON_COMPLETED);
        send(peer, m);
        send(peer, state(0, 5));
        check(request(peer, 11).has_list_sessions_request(), "Expected completion barrier");
        m.Clear();
        m.set_in_reply_to(11);
        m.mutable_list_sessions_response();
        send(peer, m);
        check(request(peer, 12).has_set_ready_request(), "Expected rematch ready");
        send(peer, playing(12, 6));
        check(request(peer, 13).has_leave_session_request(), "Expected leave");
        m.Clear();
        m.set_in_reply_to(13);
        m.mutable_leave_session_response()->set_session_id("session-1");
        send(peer, m);
    });
    ram::Client client;
    client.connect("127.0.0.1", std::to_string(listener.local_endpoint().port()));
    client.authenticate("Alice");
    client.create_session();
    client.set_ready(true);
    auto actions = client.legal_actions(*client.session());
    check(actions.response.legal_actions(0).payload() == binary, "Legal action not preserved");
    bool invalid = false;
    try {
        client.submit_action(actions, 1);
    } catch (const std::out_of_range&) {
        invalid = true;
    }
    check(invalid, "Invalid action index accepted");
    client.list_sessions();
    bool stale = false;
    try {
        client.submit_action(actions, 0);
    } catch (const std::runtime_error&) {
        stale = true;
    }
    check(stale && client.connected(), "Stale local action not rejected");
    actions = client.legal_actions(*client.session());
    bool refused = false;
    try {
        client.submit_action(actions, 0);
    } catch (const std::runtime_error& e) {
        refused = std::string(e.what()).find("stale test") != std::string::npos;
    }
    check(refused && client.connected(), "Server rejection should not disconnect");
    actions = client.legal_actions(*client.session());
    check(client.submit_action(actions, 0).state_version() == 4, "Action reply missing");
    client.list_sessions();
    check(client.session()->status() == proto::SESSION_STATUS_WAITING, "Did not return to lobby");
    check(client.match_result() && client.match_result()->winner_player_ids(0) == "player-1",
          "Result not retained");
    check(client.last_game_state() && client.last_game_state()->state_version() == 4,
          "Final board lost");
    client.set_ready(true);
    check(!client.match_result(), "Old result carried into rematch");
    client.leave_session();
    check(!client.last_game_state(), "Old game retained after leave");
    client.close();
    server.get();
}
int main() {
    try {
        asio::io_context io;
        tcp::acceptor listener(io, {asio::ip::address_v4::loopback(), 0});
        std::promise<void> heartbeat_seen;
        auto heartbeat_done = heartbeat_seen.get_future();
        auto server = std::async(std::launch::async, [&] {
            tcp::socket peer(io);
            listener.accept(peer);
            handshake(peer);
            auto j = request(peer, 3).join_session_request();
            check(j.create_new() && j.private_session() && j.game_id() == "gofish",
                  "Wrong create request");
            send(peer, state(3, 1));
            auto push = state(0, 2);
            push.mutable_state_update()->add_players()->set_player_id("player-2");
            send(peer, push);
            send_frame(peer, {});
            check(read_frame(peer).empty(), "No idle heartbeat response");
            heartbeat_seen.set_value();
            auto r = request(peer, 4);
            check(r.list_sessions_request().game_id() == "gofish", "Wrong list filter");
            send(peer, state(0, 3));
            send(peer, state(0, 2)); // stale snapshot should not replace newer one
            proto::ServerMessage m;
            m.set_in_reply_to(4);
            m.mutable_list_sessions_response();
            send(peer, m);
            r = request(peer, 5);
            check(r.set_ready_request().ready() &&
                      r.set_ready_request().session_id() == "session-1",
                  "Wrong ready request");
            m.Clear();
            m.set_in_reply_to(5);
            m.mutable_error_response()->set_code(proto::ERROR_CODE_INVALID_STATE);
            m.mutable_error_response()->set_message("test refusal");
            send(peer, m);
            r = request(peer, 6);
            check(r.leave_session_request().session_id() == "session-1", "Wrong leave ID");
            m.Clear();
            m.set_in_reply_to(6);
            m.mutable_leave_session_response()->set_session_id("session-1");
            send(peer, m);
            send(peer, state(0, 9)); // old broadcast after leaving must not restore membership
            r = request(peer, 7);
            check(r.join_session_request().session_id() == "token", "Wrong join ID/token");
            send(peer, state(7, 1, "session-2"));
            r = request(peer, 8);
            check(r.leave_session_request().session_id() == "session-2", "Wrong second leave");
            // Simulate connection loss while a request is waiting.
            peer.shutdown(tcp::socket::shutdown_both);
        });
        ram::Client client;
        client.connect("127.0.0.1", std::to_string(listener.local_endpoint().port()));
        client.authenticate("Alice");
        check(client.player_id() == "player-1", "Player ID missing");
        const auto initial = client.create_session(true);
        check(client.wait_for_update(initial, false, 2s), "Wait missed roster update");
        const auto deadline = std::chrono::steady_clock::now() + 2s;
        while (client.session()->state_version() < 2 && std::chrono::steady_clock::now() < deadline)
            std::this_thread::sleep_for(10ms);
        check(client.session()->players_size() == 2, "Idle roster update not processed");
        check(heartbeat_done.wait_for(2s) == std::future_status::ready,
              "Heartbeat was not handled while idle");
        check(!client.wait_for_update(*client.session(), false, 30ms),
              "Idle wait returned without state change");
        client.list_sessions();
        check(client.session()->state_version() == 3, "Push/reply handling or stale guard failed");
        bool refused = false;
        try {
            client.set_ready(true);
        } catch (const std::runtime_error& e) {
            refused = std::string(e.what()).find("test refusal") != std::string::npos;
        }
        check(refused && client.connected(), "Server error should not disconnect");
        client.leave_session();
        check(!client.session(), "Membership not cleared");
        client.join_session("token");
        check(client.session()->session_id() == "session-2", "Join did not replace snapshot");
        bool lost = false;
        try {
            client.leave_session();
        } catch (const std::runtime_error&) {
            lost = true;
        }
        check(lost && !client.connected(), "Disconnect did not wake request");
        client.close();
        server.get();
        gameplay_test();
        std::cout << "Client session and gameplay tests passed\n";
    } catch (const std::exception& e) {
        std::cerr << e.what() << '\n';
        return 1;
    }
}
