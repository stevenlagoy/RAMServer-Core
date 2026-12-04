#include "cli_action_numbers.hpp"
#include "cli_format.hpp"
#include "cli_input.hpp"
#include "client.hpp"
#include <algorithm>
#include <cctype>
#include <chrono>
#include <cstdlib>
#include <iomanip>
#include <iostream>
#include <sstream>
#include <stdexcept>
#include <thread>
#include <vector>

namespace {
namespace pb = ram::pb;

std::string status(pb::SessionStatus value) {
    const std::string name(pb::SessionStatus_Name(value));
    constexpr std::string_view prefix = "SESSION_STATUS_";
    return name.starts_with(prefix) ? name.substr(prefix.size()) : name;
}
std::string name_of(const pb::StateUpdate& state, const std::string& id) {
    for (const auto& p : state.players())
        if (p.player_id() == id)
            return p.display_name().empty() ? id : p.display_name();
    return id;
}
std::string annotation(const pb::StateUpdate& state, const std::string& key) {
    const auto it = state.annotations().find(key);
    return it == state.annotations().end() ? "?" : it->second;
}
// The Go Fish ruleset orders ordinary players first, dealer last, excluding spectators.
// StateUpdate.player_order is the original session roster, NOT the Go Fish order.
void show_game(const pb::StateUpdate& state, const std::string& self) {
    std::cout << "Turn: " << annotation(state, "turn")
              << " | Pool: " << annotation(state, "pool_size") << " cards\n";
    std::cout << "Your hand:  " << ram::cli::format_cards(annotation(state, "hand"), true)
              << "\nYour books: " << ram::cli::format_cards(annotation(state, "books")) << '\n';
    std::vector<std::string> ordered, dealers;
    for (const auto& id : state.player_order()) {
        // Dealer is moved to the end by the ruleset at match initialization.
        for (const auto& p : state.players()) {
            if (p.player_id() != id)
                continue;
            if (p.role() == "Dealer")
                dealers.push_back(id);
            else if (p.role() != "spectator")
                ordered.push_back(id);
            break;
        }
    }
    ordered.insert(ordered.end(), dealers.begin(), dealers.end());
    // A departed player's role can disappear from the live roster. In that case
    // preserve the ruleset's numbered slots rather than attaching incorrect names.
    std::size_t count = 0;
    while (state.annotations().find("player_" + std::to_string(count + 1) + "_hand_size") !=
           state.annotations().end())
        ++count;
    std::cout << "\nPlayers (numbers match action descriptions):\n";
    for (std::size_t i = 0; i < count; ++i) {
        const auto prefix = "player_" + std::to_string(i + 1) + "_";
        std::cout << "  Player " << i + 1;
        if (ordered.size() == count) {
            std::cout << " (" << name_of(state, ordered[i]) << ")"
                      << (ordered[i] == self ? " [you]" : "")
                      << (ordered[i] == state.active_player_id() ? " [active]" : "");
        }
        std::cout << ": " << annotation(state, prefix + "hand_size") << " cards | Books: "
                  << ram::cli::format_cards(annotation(state, prefix + "books")) << '\n';
    }
}
void show_session(ram::Client& client, const pb::StateUpdate& state) {
    std::cout << "\n------------------------------------------------------------\n"
              << (state.status() == pb::SESSION_STATUS_IN_PROGRESS ? "GO FISH" : "LOBBY") << " | "
              << status(state.status()) << " | update " << state.state_version() << '\n';
    if (!state.session_join_token().empty())
        std::cout << "Join token: " << state.session_join_token() << '\n';
    else
        std::cout << "Session ID: " << state.session_id() << '\n';
    const auto self = client.player_id();
    if (state.status() != pb::SESSION_STATUS_IN_PROGRESS)
        for (const auto& player : state.players()) {
            std::cout << "  " << player.display_name() << " [" << player.role() << "]"
                      << (player.player_id() == self ? " (you)" : "")
                      << (player.player_id() == state.owner_player_id() ? " (owner)" : "")
                      << (player.ready() ? " ready" : " not ready")
                      << (player.connected() ? "" : " disconnected") << '\n';
        }
    if (const auto result = client.match_result(); result) {
        std::cout << "\nMatch ended: " << pb::MatchEndReason_Name(result->reason()) << " | "
                  << result->termination_reason() << '\n';
        if (result->draw())
            std::cout << "Draw\n";
        else if (result->winner_player_ids_size()) {
            std::cout << (result->winner_player_ids_size() > 1 ? "Joint winners:" : "Winner:");
            const auto final = client.last_game_state();
            for (const auto& id : result->winner_player_ids())
                std::cout << ' ' << name_of(final ? *final : state, id)
                          << (id == self ? " (you)" : "");
            std::cout << '\n';
        } else
            std::cout << "No winner reported.\n";
        std::cout << "Accepted actions: " << result->turns() << '\n';
        if (const auto final = client.last_game_state(); final) {
            std::cout << "Last game snapshot:\n";
            show_game(*final, self);
        }
    } else if (state.status() == pb::SESSION_STATUS_IN_PROGRESS) {
        show_game(state, self);
        if (state.active_player_id() == self)
            std::cout << "\n>>> YOUR ACTION <<<\n";
        else
            std::cout << "\nWaiting for " << name_of(state, state.active_player_id())
                      << " to act.\n";
    } else
        std::cout << "All playing participants must ready up (3-6 including dealer).\n";
}
void help(bool in_session) {
    std::cout << "\nCommands (shortcuts in brackets):\n";
    if (!in_session) {
        std::cout << "  browse [b]          List public sessions; enter a number to join\n"
                     "  join [j] ID/TOKEN   Join directly\n"
                     "  match [m]           Quick match\n"
                     "  create [c]          Create public session\n"
                     "  private [p]         Create private session\n";
    } else {
        std::cout << "  ready [r] / unready [u]   Change readiness in the lobby\n"
                     "  N or action N           Perform displayed action N\n"
                     "  filter TEXT [f TEXT]    Filter actions by description; f clears\n"
                     "  refresh [s] / Enter      Redisplay (updates are automatic)\n"
                     "  wait [w]                 Wait up to 30 seconds for a state change\n"
                     "  turn [t]                 Wait up to 30 seconds until your action\n"
                     "  info [i]                 Show full session ID and join token\n"
                     "  leave [l]                Leave the session\n";
    }
    std::cout << "  help [h] / ?            Show commands\n"
                 "  quit [q]                Disconnect\n";
}
std::string lower(std::string s) {
    for (auto& c : s)
        c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
    return s;
}
bool numeric(const std::string& s) {
    return !s.empty() && s.find_first_not_of("0123456789") == std::string::npos;
}
bool confirm(ram::cli::LineInput& keyboard, ram::Client& client, const char* message) {
    std::cout << message << " [y/N] " << std::flush;
    std::string yes;
    return keyboard.read_line(yes, [&] { return client.connected(); }) &&
           (lower(yes) == "y" || lower(yes) == "yes");
}
void wait_for_turn(ram::Client& client, pb::StateUpdate snapshot, bool had_result,
                   bool until_turn) {
    using namespace std::chrono;
    const auto deadline = steady_clock::now() + seconds(30);
    std::cout << (until_turn ? "Waiting for your action" : "Waiting for a session update")
              << " (up to 30 seconds)...\n"
              << std::flush;
    while (client.connected()) {
        if (until_turn && snapshot.status() == pb::SESSION_STATUS_IN_PROGRESS &&
            snapshot.active_player_id() == client.player_id() && !had_result)
            return;
        const auto remaining = duration_cast<milliseconds>(deadline - steady_clock::now());
        if (remaining <= milliseconds::zero() ||
            !client.wait_for_update(snapshot, had_result, remaining)) {
            std::cout << "No requested update yet.\n";
            return;
        }
        if (!until_turn)
            return;
        const auto current = client.session();
        const bool result = client.match_result().has_value();
        if (!current || current->session_id() != snapshot.session_id() || (result && !had_result) ||
            (snapshot.status() == pb::SESSION_STATUS_IN_PROGRESS &&
             current->status() != snapshot.status()))
            return;
        snapshot = *current;
        had_result = result;
    }
}
void run_menu(ram::Client& client) {
    ram::cli::LineInput keyboard;
    ram::cli::ActionNumbers numbers;
    std::vector<std::string> listed;
    std::string filter, filter_session;
    std::uint64_t filter_version = 0;
    std::optional<ram::LegalActions> cached_actions;
    std::cout << "Card suits: S=spades H=hearts D=diamonds C=clubs. Type help for commands.\n";
    while (client.connected()) {
        const auto displayed = client.session();
        const bool in_session = displayed.has_value();
        const bool had_result = client.match_result().has_value();
        const bool playing = in_session && displayed->status() == pb::SESSION_STATUS_IN_PROGRESS;
        if (!displayed || displayed->session_id() != filter_session ||
            displayed->state_version() != filter_version)
            filter.clear();
        std::optional<ram::LegalActions> actions;
        std::vector<std::uint64_t> visible;
        if (in_session) {
            show_session(client, *displayed);
            if (playing && displayed->active_player_id() == client.player_id() && !had_result) {
                try {
                    if (!cached_actions || cached_actions->session_id != displayed->session_id() ||
                        cached_actions->state_version != displayed->state_version())
                        cached_actions = client.legal_actions(*displayed);
                    actions = cached_actions;
                    numbers.update(displayed->session_id(), displayed->state_version(),
                                   actions->response.legal_actions_size());
                    std::cout << "\nAvailable actions:\n";
                    if (!filter.empty())
                        std::cout << "  Filter: " << filter << " (f clears)\n";
                    for (int i = 0; i < actions->response.legal_actions_size(); ++i) {
                        const auto& description = actions->response.legal_actions(i).description();
                        if (!filter.empty() && lower(description).find(filter) == std::string::npos)
                            continue;
                        visible.push_back(numbers.number(i));
                        std::cout << "  " << std::setw(3) << numbers.number(i) << ". "
                                  << description << '\n';
                    }
                    if (!filter.empty())
                        std::cout << "  Showing " << visible.size() << " of "
                                  << actions->response.legal_actions_size() << " actions.\n";
                    if (!actions->response.legal_actions_size())
                        std::cout << "  No actions reported by server.\n";
                    if (actions->response.legal_actions_size() == 1 && !visible.empty())
                        std::cout << "  (Enter " << visible.front()
                                  << " to perform this action.)\n";
                } catch (const std::exception& e) {
                    std::cerr << "Actions unavailable: " << e.what() << '\n';
                }
            }
            if (!actions) {
                numbers.invalidate();
                cached_actions.reset();
            }
            if (!playing)
                std::cout << "\n[r] Ready  [u] Unready  ";
            else if (actions && actions->response.legal_actions_size())
                std::cout << "\n[number] Act  [f TEXT] Filter  ";
            else
                std::cout << '\n';
            std::cout << "[l] Leave  [h] Help  [q] Quit  (live updates)\n";
        } else {
            numbers.invalidate();
            cached_actions.reset();
            std::cout << "\nMAIN MENU\n[b] Browse  [j] Join ID/token  [m] Quick match\n"
                         "[c] Create public  [p] Create private  [h] Help  [q] Quit\n";
            if (!listed.empty())
                std::cout << "Enter a number from the last session list to join.\n";
        }
        std::cout << (in_session ? "session> " : "gofish> ");
        keyboard.restore_prompt_input();
        std::cout << std::flush;
        std::string command;
        bool redraw = false;
        auto input_result = ram::cli::LineInput::Result::idle;
        while (client.connected()) {
            // Only the foreground loop requests actions and writes the menu.
            // Check for a new snapshot before accepting a completed command.
            if (displayed &&
                client.wait_for_update(*displayed, had_result, std::chrono::milliseconds(0))) {
                redraw = true;
                break;
            }
            input_result = keyboard.poll_line(command);
            if (input_result != ram::cli::LineInput::Result::idle)
                break;
            if (displayed) {
                if (client.wait_for_update(*displayed, had_result, std::chrono::milliseconds(50))) {
                    redraw = true;
                    break;
                }
            } else
                std::this_thread::sleep_for(std::chrono::milliseconds(50));
        }
        if (!client.connected() || input_result == ram::cli::LineInput::Result::eof)
            break;
        if (redraw) {
            std::cout << '\n';
            continue;
        }
        if (input_result != ram::cli::LineInput::Result::line)
            break;
        std::istringstream input(command);
        std::string choice;
        input >> choice;
        choice = lower(choice);
        if (choice == "h" || choice == "help" || choice == "?") {
            help(in_session);
            continue;
        }
        if (choice == "q" || choice == "quit" || choice == "exit") {
            if (const auto current = client.session();
                current && current->status() == pb::SESSION_STATUS_IN_PROGRESS)
                if (!confirm(keyboard, client, "Leaving an active match may forfeit. Quit?"))
                    continue;
            break;
        }
        try {
            if (in_session) {
                if (choice == "s" || choice == "refresh" || choice.empty())
                    continue;
                if (choice == "w" || choice == "wait" || choice == "t" || choice == "turn") {
                    wait_for_turn(client, *displayed, had_result,
                                  choice == "t" || choice == "turn");
                } else if (choice == "f" || choice == "filter") {
                    if (!actions)
                        throw std::runtime_error("No action menu to filter");
                    filter.clear();
                    std::getline(input >> std::ws, filter);
                    filter = lower(filter);
                    filter_session = displayed->session_id();
                    filter_version = displayed->state_version();
                } else if (choice == "i" || choice == "info") {
                    std::cout << "Session ID: " << displayed->session_id() << "\nJoin token: "
                              << (displayed->session_join_token().empty()
                                      ? "not available"
                                      : displayed->session_join_token())
                              << '\n';
                } else if (numeric(choice) || choice == "action" || choice == "a" ||
                           choice == "act") {
                    if (choice == "action")
                        input >> choice;
                    else if (choice == "a" || choice == "act") {
                        throw std::runtime_error("Use the displayed action number; bare act is "
                                                 "disabled for live updates");
                    }
                    if (!numeric(choice))
                        throw std::runtime_error("Enter a displayed action number");
                    const auto number = std::stoull(choice);
                    const auto index = numbers.index(number);
                    if (!actions || !index)
                        throw std::runtime_error(
                            "Action number expired or invalid; select a current action");
                    if (std::find(visible.begin(), visible.end(), number) == visible.end())
                        throw std::runtime_error(
                            "Select a visible action number or clear the filter");
                    const auto description =
                        actions->response.legal_actions(static_cast<int>(*index)).description();
                    client.submit_action(*actions, *index);
                    std::cout << "Accepted: " << description << '\n';
                } else if (choice == "r" || choice == "ready" || choice == "u" ||
                           choice == "unready") {
                    const auto current = client.session();
                    if (!current || current->status() == pb::SESSION_STATUS_IN_PROGRESS)
                        throw std::runtime_error("Readiness can only be changed in the lobby");
                    client.set_ready(choice == "r" || choice == "ready");
                } else if (choice == "l" || choice == "leave") {
                    if (const auto current = client.session();
                        current && current->status() == pb::SESSION_STATUS_IN_PROGRESS)
                        if (!confirm(keyboard, client, "Leaving may forfeit. Leave?"))
                            continue;
                    client.leave_session();
                    listed.clear();
                } else
                    std::cout << "Unknown session command. Type help.\n";
            } else if (choice == "b" || choice == "browse" || choice == "list") {
                const auto sessions = client.list_sessions();
                listed.clear();
                std::cout << "\nPublic Go Fish sessions: " << sessions.sessions_size() << '\n';
                for (const auto& session : sessions.sessions()) {
                    listed.push_back(session.session_id());
                    std::cout << "  " << listed.size() << ". " << status(session.status()) << " | "
                              << session.players_size() << " members | "
                              << (session.joinable() ? "joinable" : "not joinable") << '\n';
                    std::cout << "     ";
                    for (int i = 0; i < session.players_size(); ++i) {
                        if (i)
                            std::cout << ", ";
                        std::cout << session.players(i).display_name();
                    }
                    std::cout << "\n     ID: " << session.session_id() << '\n';
                }
                if (listed.empty())
                    std::cout << "No public sessions. Create one or quick match.\n";
            } else if (choice == "c" || choice == "create") {
                client.create_session();
                listed.clear();
            } else if (choice == "p" || choice == "private") {
                client.create_session(true);
                listed.clear();
            } else if (choice == "m" || choice == "match") {
                client.quick_match();
                listed.clear();
            } else if (choice == "j" || choice == "join") {
                std::string id;
                input >> id;
                if (id.empty()) {
                    std::cout << "Session ID or token (Enter cancels): " << std::flush;
                    if (!keyboard.read_line(id, [&] { return client.connected(); }))
                        break;
                }
                if (!id.empty()) {
                    client.join_session(id);
                    listed.clear();
                }
            } else if (numeric(choice)) {
                const auto index = std::stoull(choice);
                if (!index || index > listed.size())
                    throw std::runtime_error("Browse and select a valid session number");
                client.join_session(listed.at(static_cast<std::size_t>(index - 1)));
                listed.clear();
            } else if (!choice.empty())
                std::cout << "Unknown menu command. Type help.\n";
        } catch (const std::exception& e) {
            std::cerr << "Request failed: " << e.what() << '\n';
        }
    }
    if (!client.connected())
        throw std::runtime_error(client.connection_error());
    if (client.session()) {
        try {
            client.leave_session();
        } catch (const std::exception& e) {
            std::cerr << "Leave failed: " << e.what() << '\n';
        }
    }
}
} // namespace

int main(int argc, char** argv) {
    if (argc == 2 && (std::string_view(argv[1]) == "--help" || std::string_view(argv[1]) == "-h")) {
        std::cout << "Usage: gofish [host] [port] [display-name]\n       gofish "
                     "ws[s]://host[:port]/connect [display-name]\n";
        return 0;
    }
    const bool url = argc > 1 && std::string_view(argv[1]).find("://") != std::string_view::npos;
    if (argc > (url ? 3 : 4)) {
        std::cerr << "Usage: gofish [host] [port] [display-name]\n       gofish "
                     "ws[s]://host[:port]/connect [display-name]\n";
        return 2;
    }
    try {
        std::uint32_t max_frame = ram::TcpTransport::default_max_frame;
        if (const char* value = std::getenv("RAMSERVER_MAX_FRAME_BYTES"); value && *value) {
            std::string text(value);
            std::size_t consumed = 0;
            if (text.find_first_not_of("0123456789") != std::string::npos)
                throw std::invalid_argument("Invalid RAMSERVER_MAX_FRAME_BYTES");
            auto n = std::stoull(text, &consumed);
            if (!n || n > UINT32_MAX || consumed != text.size())
                throw std::invalid_argument("Invalid RAMSERVER_MAX_FRAME_BYTES");
            max_frame = static_cast<std::uint32_t>(n);
        }
        ram::Client client(max_frame);
        auto connected = client.connect(argc > 1 ? argv[1] : "127.0.0.1",
                                        url ? "" : (argc > 2 ? argv[2] : "8080"));
        std::cout << "Connected: " << connected.connection_id() << " (protocol "
                  << connected.server_protocol_version() << ")\n";
        auto authenticated =
            client.authenticate(argc > (url ? 2 : 3) ? argv[url ? 2 : 3] : "Go Fish Test");
        std::cout << "Authenticated: " << authenticated.player_id() << '\n';
        run_menu(client);
        client.close();
        std::cout << "Disconnected.\n";
    } catch (const std::exception& error) {
        std::cerr << "Client error: " << error.what() << '\n';
        return 1;
    }
}
