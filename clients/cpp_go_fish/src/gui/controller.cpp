#include "controller.hpp"
#include "client.hpp"
#include "cli_format.hpp"
#include <chrono>
#include <condition_variable>
#include <cstdlib>
#include <mutex>
#include <stdexcept>
#include <thread>

namespace ram::gui {
namespace {
namespace proto = ram::pb;
using namespace std::chrono_literals;
std::string annotation(const proto::StateUpdate& s, const std::string& key) {
    auto it = s.annotations().find(key);
    return it == s.annotations().end() ? "?" : it->second;
}
std::string name_of(const proto::StateUpdate& s, const std::string& id) {
    for (const auto& p : s.players())
        if (p.player_id() == id) return p.display_name().empty() ? id : p.display_name();
    return id.empty() ? "Unknown player" : id;
}
std::string status(proto::SessionStatus s) {
    const std::string text(proto::SessionStatus_Name(s));
    return text.starts_with("SESSION_STATUS_") ? text.substr(15) : text;
}
Player player(const proto::SessionPlayer& p, const proto::StateUpdate& s, const std::string& self) {
    Player out;
    out.id = p.player_id(); out.name = name_of(s, out.id); out.role = p.role();
    out.self = out.id == self; out.active = out.id == s.active_player_id();
    out.owner = out.id == s.owner_player_id(); out.ready = p.ready(); out.connected = p.connected();
    return out;
}
std::vector<Player> board(const proto::StateUpdate& s, const std::string& self) {
    std::vector<Player> out, dealers;
    for (const auto& id : s.player_order()) {
        for (const auto& p : s.players()) {
            if (p.player_id() != id) continue;
            if (p.role() == "Dealer") dealers.push_back(player(p, s, self));
            else if (p.role() != "spectator") out.push_back(player(p, s, self));
            break;
        }
    }
    out.insert(out.end(), dealers.begin(), dealers.end());
    int count = 0;
    while (count < 6 && s.annotations().find("player_" + std::to_string(count + 1) + "_hand_size") != s.annotations().end()) ++count;
    if (static_cast<int>(out.size()) != count) {
        out.clear();
        for (int i = 0; i < count; ++i) {
            Player p; p.name = "Player " + std::to_string(i + 1); out.push_back(std::move(p));
        }
    }
    for (int i = 0; i < count; ++i) {
        auto& p = out[i]; p.slot = i + 1;
        std::string prefix = "player_" + std::to_string(i + 1) + "_";
        p.count = number(annotation(s, prefix + "hand_size"));
        p.books = cli::format_cards(annotation(s, prefix + "books"));
    }
    return out;
}
std::uint32_t max_frame() {
    if (const char* v = std::getenv("RAMSERVER_MAX_FRAME_BYTES"); v && *v) {
        std::string text(v); std::size_t consumed = 0;
        auto n = std::stoull(text, &consumed);
        if (text.find_first_not_of("0123456789") != text.npos || !n || n > UINT32_MAX || consumed != text.size())
            throw std::invalid_argument("Invalid RAMSERVER_MAX_FRAME_BYTES");
        return static_cast<std::uint32_t>(n);
    }
    return TcpTransport::default_max_frame;
}
std::string task_name(Op op) {
    switch (op) {
    case Op::connect: return "Connecting and authenticating...";
    case Op::browse: return "Loading sessions...";
    case Op::action: return "Submitting action...";
    case Op::retry_actions: return "Loading legal actions...";
    default: return "Waiting for server...";
    }
}
} // namespace
struct Controller::Impl {
    mutable std::mutex mutex;
    std::condition_variable wake;
    View shown;
    std::optional<Command> queued;
    bool stopping = false;
    // Everything below is accessed only on the command worker.
    std::unique_ptr<Client> client;
    std::optional<LegalActions> legal;
    std::optional<Stamp> attempted;
    std::optional<Stamp> auto_ended;
    std::vector<Room> rooms;
    std::vector<std::string> activity;
    std::optional<Stamp> last_seen;
    bool last_result = false;
    std::string error;
    std::thread worker;
    Impl() : worker([this] { run(); }) {}
    ~Impl() {
        { std::lock_guard lock(mutex); stopping = true; queued.reset(); }
        wake.notify_one(); worker.join();
    }
    void note(std::string s) {
        activity.insert(activity.begin(), std::move(s));
        if (activity.size() > 20) activity.pop_back();
    }
    void reset_session() { legal.reset(); attempted.reset(); auto_ended.reset(); last_seen.reset(); last_result = false; activity.clear(); }
    void disconnect() {
        if (client) { client->close(); client.reset(); }
        reset_session(); rooms.clear();
    }
    void execute(const Command& c) {
        error.clear();
        if (c.op == Op::connect) {
            disconnect();
            try {
                client = std::make_unique<Client>(max_frame());
                client->connect(c.host, c.port);
                client->authenticate(c.name);
            } catch (...) { disconnect(); throw; }
            return;
        }
        if (c.op == Op::disconnect) { disconnect(); return; }
        if (!client || !client->connected()) throw std::runtime_error("Not connected");
        switch (c.op) {
        case Op::browse: {
            auto list = client->list_sessions(); rooms.clear();
            for (const auto& s : list.sessions()) {
                Room room{s.session_id(), {}, status(s.status()), s.players_size(), s.joinable()};
                for (const auto& p : s.players()) {
                    if (!room.names.empty()) room.names += ", ";
                    room.names += p.display_name();
                }
                rooms.push_back(std::move(room));
            }
            break;
        }
        case Op::create_public: client->create_session(false); reset_session(); break;
        case Op::create_private: client->create_session(true); reset_session(); break;
        case Op::join: client->join_session(c.id); reset_session(); break;
        case Op::quick_match: client->quick_match(); reset_session(); break;
        case Op::leave: client->leave_session(); reset_session(); rooms.clear(); break;
        case Op::ready: client->set_ready(true); break;
        case Op::unready: client->set_ready(false); break;
        case Op::retry_actions: attempted.reset(); legal.reset(); break;
        case Op::action: {
            if (!legal || Stamp{legal->session_id, legal->state_version} != c.stamp ||
                c.index >= static_cast<std::size_t>(legal->response.legal_actions_size()))
                throw std::runtime_error("Action no longer available");
            client->submit_action(*legal, c.index);
            legal.reset(); attempted.reset();
            break;
        }
        default: break;
        }
    }
    View snapshot() {
        View v; v.error = error; v.rooms = rooms;
        if (!client) return v;
        v.connected = client->connected();
        if (!v.connected) {
            if (v.error.empty()) v.error = client->connection_error();
            return v;
        }
        auto s = client->session();
        if (!s) return v;
        auto self = client->player_id();
        auto result = client->match_result();
        v.stamp = {s->session_id(), s->state_version()};
        v.token = s->session_join_token();
        v.result = result.has_value();
        v.in_game = s->status() == proto::SESSION_STATUS_IN_PROGRESS;
        v.waiting = s->status() == proto::SESSION_STATUS_WAITING || s->status() == proto::SESSION_STATUS_READY;
        v.my_action = v.in_game && !v.result && s->active_player_id() == self;
        for (const auto& p : s->players()) {
            if (p.player_id() == self) { v.ready = p.ready(); v.spectator = p.role() == "spectator"; }
            if (!v.in_game) v.players.push_back(player(p, *s, self));
        }
        if (v.in_game) {
            v.players = board(*s, self);
            v.hand = cards(annotation(*s, "hand"));
            v.self_books = cli::format_cards(annotation(*s, "books"));
            v.pool = annotation(*s, "pool_size"); v.turn = annotation(*s, "turn");
            v.actor = name_of(*s, s->active_player_id());
            if (!last_seen || *last_seen != v.stamp) {
                auto event = public_activity(s->encoded_view(), v.players);
                note(event.empty() ? "Update " + std::to_string(v.stamp.version) + ": " + v.actor + " to act; pool " + v.pool : event);
            }
        }
        if (result) {
            if (!last_result) note("Match ended");
            v.reason = result->termination_reason();
            auto final = client->last_game_state();
            if (final) v.scores = board(*final, self);
            if (result->draw()) v.outcome = "Draw";
            else if (result->winner_player_ids_size()) {
                v.outcome = result->winner_player_ids_size() > 1 ? "Joint winners: " : "Winner: ";
                for (int i = 0; i < result->winner_player_ids_size(); ++i) {
                    if (i) v.outcome += ", ";
                    v.outcome += name_of(final ? *final : *s, result->winner_player_ids(i));
                }
            } else v.outcome = "Match ended - no winner reported";
        }
        last_seen = v.stamp; last_result = v.result; v.activity = activity;
        if (v.my_action && legal && Stamp{legal->session_id, legal->state_version} == v.stamp) {
            v.actions_loaded = true;
            for (int i = 0; i < legal->response.legal_actions_size(); ++i)
                v.actions.push_back(describe(static_cast<std::size_t>(i), legal->response.legal_actions(i).description()));
        }
        return v;
    }
    void publish(View v) {
        std::lock_guard lock(mutex);
        // A command may have been queued while we were constructing the view.
        if (queued) { v.busy = true; v.task = task_name(queued->op); }
        shown = std::move(v);
    }
    void run() {
        for (;;) {
            std::optional<Command> command;
            { std::unique_lock lock(mutex);
              wake.wait_for(lock, 40ms, [&] { return stopping || queued.has_value(); });
              if (stopping) break;
              command = std::move(queued); queued.reset(); }
            try {
                if (command) execute(*command);
                auto v = snapshot();
                if (v.my_action && !v.actions_loaded && attempted != v.stamp) {
                    // Do not overwrite a queued user command or issue concurrent requests.
                    bool fetch = false;
                    { std::lock_guard lock(mutex);
                      if (!queued && !stopping) {
                          v.busy = true; v.task = "Loading legal actions...";
                          shown = v; fetch = true;
                      } }
                    if (fetch) {
                        attempted = v.stamp;
                        auto state = client->session();
                        try {
                            if (state && Stamp{state->session_id(), state->state_version()} == v.stamp)
                                legal = client->legal_actions(*state);
                        } catch (const std::exception& e) { error = e.what(); }
                        v = snapshot();
                    }
                }
                // This is done on the command worker, never the render thread.
                // Mark the version before sending so a refused or uncertain
                // request is not automatically repeated. Manual retry remains possible.
                if (auto index = forced_end_turn(v); index && auto_ended != v.stamp) {
                    bool submit = false;
                    {
                        std::lock_guard lock(mutex);
                        if (!queued && !stopping) {
                            v.busy = true;
                            v.task = "Ending turn automatically...";
                            shown = v;
                            submit = true;
                        }
                    }
                    if (submit) {
                        auto_ended = v.stamp;
                        Command end{Op::action};
                        end.stamp = v.stamp;
                        end.index = *index;
                        execute(end); // shares the normal version-checked submission path
                        v = snapshot();
                    }
                }
                publish(std::move(v));
            } catch (const std::exception& e) {
                error = e.what(); publish(snapshot());
            }
        }
        disconnect();
    }
};
Controller::Controller() : impl_(std::make_unique<Impl>()) {}
Controller::~Controller() = default;
View Controller::view() const { std::lock_guard lock(impl_->mutex); return impl_->shown; }
bool Controller::post(Command c) {
    std::lock_guard lock(impl_->mutex);
    auto& v = impl_->shown;
    if (impl_->stopping || v.busy || impl_->queued) return false;
    if (c.op == Op::action && !legal_choice(v, c.stamp, c.index)) return false;
    if (c.op != Op::connect && c.op != Op::disconnect && !v.connected) return false;
    v.busy = true; v.task = task_name(c.op); impl_->queued = std::move(c);
    impl_->wake.notify_one(); return true;
}
} // namespace ram::gui
