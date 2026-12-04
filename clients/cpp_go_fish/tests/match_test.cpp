#include "cli_format.hpp"
#include "client.hpp"
#include <algorithm>
#include <array>
#include <chrono>
#include <iostream>
#include <limits>
#include <map>
#include <memory>
#include <random>
#include <set>
#include <stdexcept>
#include <thread>
#include <vector>

// Opt-in end-to-end test of the real C++ backend against a running RAMServer.
namespace proto = ram::pb;
using namespace std::chrono_literals;
using Clock = std::chrono::steady_clock;
using Players = std::vector<std::unique_ptr<ram::Client>>;
using State = proto::StateUpdate;
using States = std::vector<State>;

void check(bool condition, const std::string& message) {
    if (!condition)
        throw std::runtime_error(message);
}
const std::string& fact(const State& s, const std::string& key) {
    auto it = s.annotations().find(key);
    check(it != s.annotations().end(), "Missing annotation: " + key);
    return it->second;
}
unsigned number(const std::string& s) {
    check(!s.empty() && s.find_first_not_of("0123456789") == std::string::npos,
          "Invalid numeric value: " + s);
    const auto value = std::stoul(s);
    check(value <= std::numeric_limits<unsigned>::max(), "Numeric value out of range: " + s);
    return static_cast<unsigned>(value);
}
std::vector<std::string> slots(const State& s) {
    std::vector<std::string> ids, dealers;
    for (const auto& id : s.player_order()) {
        auto it = std::find_if(s.players().begin(), s.players().end(),
                               [&](const auto& p) { return p.player_id() == id; });
        check(it != s.players().end(), "Player order contains unknown ID");
        if (it->role() == "Dealer")
            dealers.push_back(id);
        else if (it->role() == "player")
            ids.push_back(id);
        else
            check(it->role() == "spectator", "Unexpected player role");
    }
    check(dealers.size() == 1, "Expected one dealer");
    ids.insert(ids.end(), dealers.begin(), dealers.end());
    return ids;
}
struct Board {
    unsigned pool = 0, hands = 0;
    std::map<std::string, unsigned> scores;
    bool terminal() const {
        return pool == 0 && hands == 0;
    }
};
// Compare each player's legitimately visible view. Never inspect action payloads
// or hidden encoded state. Combine private hands only inside this test oracle.
Board verify_board(const States& states, const Players& players, const std::string& session_id) {
    const auto& first = states.front();
    const auto order = slots(first);
    check(order.size() == players.size(), "Wrong number of playing slots");
    const std::set<std::string> ids(order.begin(), order.end());
    check(ids.size() == order.size() && ids.contains(first.active_player_id()),
          "Invalid active player or roster");
    Board b;
    b.pool = number(fact(first, "pool_size"));
    check(b.pool <= 52, "Pool exceeds deck size");
    std::set<std::string> books, cards;
    std::array<unsigned, 13> held{};
    for (std::size_t j = 0; j < order.size(); ++j) {
        const std::string prefix = "player_" + std::to_string(j + 1) + "_";
        auto hand_count = number(fact(first, prefix + "hand_size"));
        check(hand_count <= 52, "Invalid hand size");
        b.hands += hand_count;
        auto completed = ram::cli::split_cards(fact(first, prefix + "books"));
        b.scores[order[j]] = static_cast<unsigned>(completed.size());
        for (const auto& rank : completed) {
            check(ram::cli::rank_order(rank) < 13 &&
                      rank.find_first_of("SHDC") == std::string::npos,
                  "Invalid book rank: " + rank);
            check(books.insert(rank).second, "Duplicate completed book: " + rank);
        }
    }
    for (std::size_t i = 0; i < states.size(); ++i) {
        const auto& s = states[i];
        check(s.session_id() == session_id && s.game_id() == "gofish" &&
                  s.status() == proto::SESSION_STATUS_IN_PROGRESS &&
                  s.state_version() == first.state_version() &&
                  s.active_player_id() == first.active_player_id() && slots(s) == order,
              "Clients disagree about session state");
        for (const auto& [key, value] : first.annotations()) {
            if (key == "hand" || key == "books")
                continue;
            check(fact(s, key) == value, "Clients disagree about " + key);
        }
        auto position = std::find(order.begin(), order.end(), players[i]->player_id());
        check(position != order.end(), "Client missing from playing slots");
        const auto prefix = "player_" + std::to_string(position - order.begin() + 1) + "_";
        auto hand = ram::cli::split_cards(ram::cli::ascii_suits(fact(s, "hand")));
        check(hand.size() == number(fact(s, prefix + "hand_size")),
              "Private hand size disagrees with public count");
        check(fact(s, "books") == fact(s, prefix + "books"),
              "Private books disagree with public books");
        for (const auto& card : hand) {
            auto rank = ram::cli::rank_order(card);
            check(card.size() >= 2 && std::string("SHDC").find(card.back()) != std::string::npos &&
                      rank < 13,
                  "Invalid card: " + card);
            check(cards.insert(card).second, "Duplicate card across hands: " + card);
            ++held[rank];
            check(!books.contains(card.substr(0, card.size() - 1)), "Booked rank still in a hand");
        }
    }
    check(std::all_of(held.begin(), held.end(), [](auto n) { return n <= 4; }),
          "More than four cards of a rank");
    check(cards.size() == b.hands && b.pool + b.hands + 4 * books.size() == 52,
          "Card conservation failed");
    if (b.terminal())
        check(books.size() == 13, "Terminal game must have 13 books");
    return b;
}
States await_board(const Players& players, std::uint64_t version, Clock::time_point deadline) {
    while (Clock::now() < deadline) {
        States states;
        for (const auto& p : players) {
            check(p->connected(), "Client disconnected: " + p->connection_error());
            auto s = p->last_game_state();
            if (!s || s->state_version() < version)
                break;
            check(s->state_version() == version, "Unexpected extra game state update");
            states.push_back(*s);
        }
        if (states.size() == players.size())
            return states;
        std::this_thread::sleep_for(5ms);
    }
    throw std::runtime_error("Timed out waiting for all clients at version " +
                             std::to_string(version));
}
proto::MatchResult await_result(const Players& players, const Board& b, const std::string& id,
                                std::uint64_t version, Clock::time_point deadline) {
    while (Clock::now() < deadline) {
        bool ready = true;
        for (const auto& p : players) {
            check(p->connected(), "Client disconnected before result");
            auto s = p->session();
            if (!p->match_result() || !s || s->status() != proto::SESSION_STATUS_WAITING)
                ready = false;
        }
        if (!ready) {
            std::this_thread::sleep_for(5ms);
            continue;
        }
        const auto result = *players.front()->match_result();
        check(result.session_id() == id && result.reason() == proto::MATCH_END_REASON_COMPLETED &&
                  !result.draw(),
              "Unexpected match result");
        unsigned high = 0;
        for (const auto& [_, score] : b.scores)
            high = std::max(high, score);
        std::set<std::string> expected;
        for (const auto& [pid, score] : b.scores)
            if (score == high)
                expected.insert(pid);
        std::set<std::string> actual(result.winner_player_ids().begin(),
                                     result.winner_player_ids().end());
        check(actual == expected &&
                  actual.size() == static_cast<std::size_t>(result.winner_player_ids_size()),
              "Winners do not match final book counts");
        for (const auto& p : players) {
            check(p->match_result()->SerializeAsString() == result.SerializeAsString(),
                  "Clients disagree on result");
            const auto lobby = *p->session();
            check(lobby.session_id() == id && lobby.state_version() == version + 1 &&
                      lobby.players_size() == static_cast<int>(players.size()),
                  "Incorrect post-match lobby");
            for (const auto& member : lobby.players())
                check(!member.ready(), "Ready flag not cleared after match");
        }
        return result;
    }
    throw std::runtime_error("Timed out waiting for match result and lobby");
}
void run_match(const Players& players, const std::string& id, std::mt19937& rng, bool verbose) {
    const auto start = Clock::now();
    const auto deadline = start + 120s;
    State initial;
    for (const auto& p : players)
        initial = p->set_ready(true);
    check(initial.status() == proto::SESSION_STATUS_IN_PROGRESS,
          "All ready but match did not start");
    auto version = initial.state_version();
    unsigned accepted = 0;
    std::string last_action = "none";
    try {
        for (;;) {
            auto states = await_board(players, version, deadline);
            auto board = verify_board(states, players, id);
            if (accepted == 0)
                check(board.pool == 52 && board.hands == 0, "Initial deck not intact");
            if (accepted == 1) {
                unsigned dealt = players.size() <= 4 ? 7 : 5;
                check(board.hands == dealt * players.size() && board.pool == 52 - board.hands,
                      "Incorrect initial deal");
                for (unsigned j = 1; j <= players.size(); ++j)
                    check(number(fact(states.front(),
                                      "player_" + std::to_string(j) + "_hand_size")) == dealt,
                          "Unequal initial hands");
            }
            if (board.terminal()) {
                auto result = await_result(players, board, id, version, deadline);
                std::cout << "PASS: " << players.size() << " players, " << accepted
                          << " actions, 13 books, server seed " << result.random_seed()
                          << ", scores:";
                for (const auto& p : players)
                    std::cout << ' ' << board.scores.at(p->player_id());
                std::cout << " (" << result.winner_player_ids_size() << " winner(s))\n";
                return;
            }
            check(Clock::now() < deadline && accepted < 2000, "Match exceeded action/time limit");
            auto active = std::find_if(players.begin(), players.end(), [&](const auto& p) {
                return p->player_id() == states.front().active_player_id();
            });
            check(active != players.end(), "No client for active player");
            const auto index = static_cast<std::size_t>(active - players.begin());
            auto& p = **active;
            check(!p.match_result(), "Result received before terminal board");
            auto actions = p.legal_actions(states[index]);
            const auto n = actions.response.legal_actions_size();
            check(n > 0,
                  "Active player has no legal actions at version " + std::to_string(version));
            const auto selected = std::uniform_int_distribution<int>(0, n - 1)(rng);
            const auto description = actions.response.legal_actions(selected).description();
            if (!accepted)
                check(description == "Deal cards", "First action must deal");
            auto next = p.submit_action(actions, static_cast<std::size_t>(selected));
            check(next.state_version() == version + 1,
                  "Action did not advance state version by one");
            version = next.state_version();
            ++accepted;
            last_action = description;
            if (verbose)
                std::cout << accepted << ": " << description << '\n';
        }
    } catch (const std::exception& e) {
        throw std::runtime_error("After " + std::to_string(accepted) +
                                 " accepted actions, version " + std::to_string(version) +
                                 ", last action: " + last_action + ": " + e.what());
    }
}
int main(int argc, char** argv) {
    try {
        const bool url =
            argc > 1 && std::string_view(argv[1]).find("://") != std::string_view::npos;
        const int offset = url ? 1 : 0;
        check(argc <= 7 - offset,
              "Usage: gofish_match_test [host] [port] [players: 0 or 3-6] [rounds] [seed] "
              "[--verbose] or gofish_match_test ws[s]://host[:port]/connect [players] [rounds] "
              "[seed] [--verbose]");
        const std::string host = argc > 1 ? argv[1] : "127.0.0.1",
                          port = url ? "" : (argc > 2 ? argv[2] : "8080");
        const auto count = argc > 3 - offset ? number(argv[3 - offset]) : 0;
        const auto rounds = argc > 4 - offset ? number(argv[4 - offset]) : 1;
        const auto seed = argc > 5 - offset ? number(argv[5 - offset]) : 42;
        const bool verbose = argc > 6 - offset && std::string(argv[6 - offset]) == "--verbose";
        check(argc <= 6 - offset || verbose, "Unknown option");
        check((count == 0 || (count >= 3 && count <= 6)) && rounds >= 1 && rounds <= 100,
              "Choose 0 or 3-6 players and 1-100 rounds");
        std::mt19937 rng(seed);
        unsigned passed = 0;
        for (unsigned n = count ? count : 3; n <= (count ? count : 6); ++n) {
            Players players;
            try {
                for (unsigned i = 0; i < n; ++i) {
                    players.push_back(std::make_unique<ram::Client>());
                    players.back()->connect(host, port);
                    players.back()->authenticate("Match Test " + std::to_string(i + 1));
                }
                const auto session = players.front()->create_session(true);
                const auto id = session.session_id();
                const auto join =
                    session.session_join_token().empty() ? id : session.session_join_token();
                for (unsigned i = 1; i < n; ++i)
                    check(players[i]->join_session(join).session_id() == id,
                          "Joined wrong session");
                for (unsigned round = 1; round <= rounds; ++round) {
                    std::cout << "Testing " << n << " players, round " << round << "/" << rounds
                              << ", action seed " << seed << std::endl;
                    run_match(players, id, rng, verbose);
                    ++passed;
                }
                // Leave owner last to avoid unnecessary owner promotion.
                for (auto it = players.rbegin(); it != players.rend(); ++it) {
                    (*it)->leave_session();
                    check(!(*it)->session(), "Session not cleared after leaving");
                }
            } catch (...) {
                for (auto it = players.rbegin(); it != players.rend(); ++it) {
                    try {
                        if ((*it)->connected() && (*it)->session())
                            (*it)->leave_session();
                    } catch (...) {
                    }
                }
                throw;
            }
        }
        std::cout << "PASS: " << passed << " complete match(es)\n";
        return 0;
    } catch (const std::exception& e) {
        std::cerr << "Live match test failed: " << e.what() << '\n';
        return 1;
    }
}
