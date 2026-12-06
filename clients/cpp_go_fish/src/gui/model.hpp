#pragma once
#include <algorithm>
#include <array>
#include <cstdint>
#include <optional>
#include <string>
#include <string_view>
#include <vector>
#include <charconv>
#include <utility>

namespace ram::gui {
inline constexpr std::array<std::string_view, 13> ranks{
    "A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"};
inline constexpr std::array<std::string_view, 13> plurals{
    "aces", "twos", "threes", "fours", "fives", "sixes", "sevens", "eights", "nines",
    "tens", "jacks", "queens", "kings"};
struct Card {
    int rank = -1;
    char suit = '?';
};
inline std::vector<Card> cards(std::string_view text) {
    std::vector<Card> out;
    while (!text.empty()) {
        auto end = text.find(',');
        auto token = text.substr(0, end);
        if (token.size() >= 2) {
            char suit = '?';
            for (const auto& [suffix, code] : std::array<std::pair<std::string_view, char>, 8>{
                     {{"\xe2\x99\xa0", 'S'}, {"\xe2\x99\xa5", 'H'}, {"\xe2\x99\xa6", 'D'},
                      {"\xe2\x99\xa3", 'C'}, {"S", 'S'}, {"H", 'H'}, {"D", 'D'}, {"C", 'C'}}}) {
                if (token.ends_with(suffix)) {
                    token.remove_suffix(suffix.size());
                    suit = code;
                    break;
                }
            }
            auto r = std::find(ranks.begin(), ranks.end(), token);
            if (suit != '?' && r != ranks.end())
                out.push_back({static_cast<int>(r - ranks.begin()), suit});
        }
        if (end == text.npos) break;
        text.remove_prefix(end + 1);
    }
    std::sort(out.begin(), out.end(), [](Card a, Card b) {
        return a.rank == b.rank ? a.suit < b.suit : a.rank < b.rank;
    });
    return out;
}
inline int number(std::string_view s, int fallback = -1) {
    int n = 0;
    auto [p, ec] = std::from_chars(s.data(), s.data() + s.size(), n);
    return ec == std::errc{} && p == s.data() + s.size() ? n : fallback;
}
struct Stamp {
    std::string session;
    std::uint64_t version = 0;
    bool operator==(const Stamp&) const = default;
};
struct Action {
    std::size_t index = 0;
    std::string text;
    int rank = -1;
    int target = -1; // ruleset's one-based player number
};
// Interpret only the server's documented request descriptions. Preserve the original
// opaque index and provide a verbatim button for anything we cannot interpret.
inline Action describe(std::size_t index, std::string text) {
    Action a{index, std::move(text)};
    std::string_view s = a.text;
    constexpr std::string_view prefix = "Request all ", separator = " from Player ";
    if (!s.starts_with(prefix)) return a;
    s.remove_prefix(prefix.size());
    auto end = s.find(separator);
    if (end == s.npos) return a;
    auto r = std::find(plurals.begin(), plurals.end(), s.substr(0, end));
    int slot = number(s.substr(end + separator.size()));
    if (r != plurals.end() && slot >= 1 && slot <= 6) {
        a.rank = static_cast<int>(r - plurals.begin());
        a.target = slot;
    }
    return a;
}
struct Player {
    std::string id, name, role, books;
    int slot = 0, count = -1;
    bool self = false, active = false, ready = false, connected = false, owner = false;
};
struct Room {
    std::string id, names, status;
    int members = 0;
    bool joinable = false;
};
struct View {
    bool connected = false, busy = false, in_game = false, result = false, waiting = false;
    bool my_action = false, ready = false, spectator = false, actions_loaded = false;
    Stamp stamp;
    std::string error, task, token, turn, pool, self_books, actor, outcome, reason;
    std::vector<Player> players, scores;
    std::vector<Card> hand;
    std::vector<Action> actions;
    std::vector<Room> rooms;
    std::vector<std::string> activity;
};
// Decode only public facts from the pinned Go Fish view. Never expose a drawn
// card's identity. Unknown or malformed layouts fall back to a generic update.
inline std::string public_activity(std::string_view view, const std::vector<Player>& players) {
    auto byte = [&](std::size_t i) { return static_cast<unsigned char>(view[i]); };
    if (view.size() < 5 || byte(1) > 52) return {};
    std::size_t pos = 4 + byte(1);
    if (pos >= view.size()) return {};
    auto count = byte(pos++);
    if (count < 3 || count > 6 || pos + 4 * count + 2 >= view.size()) return {};
    for (unsigned i = 0; i < count; ++i)
        if (byte(pos + 4 * i) != i || byte(pos + 4 * i + 1) > 52) return {};
    view.remove_prefix(pos + 4 * count + 2);
    auto who = [&](int order) -> std::string {
        for (const auto& p : players)
            if (p.slot == order + 1) return p.name;
        return "Player " + std::to_string(order + 1);
    };
    if (view.size() < 2 || byte(1) >= count) return {};
    const auto from = who(byte(1));
    switch (byte(0)) {
    case 1:
        if (view.size() == 4 && byte(2) < count && byte(3) >= 1 && byte(3) <= 13)
            return from + " asked " + who(byte(2)) + " for " + std::string(plurals[byte(3)-1]);
        break;
    case 2:
        if (view.size() >= 4 && byte(2) < count) {
            auto n = byte(3);
            if (!n && (view.size() == 4 || view.size() == 5))
                return from + " told " + who(byte(2)) + " to Go Fish!";
            if (n > 0 && n <= 4 && view.size() == 4u + n)
                return from + " gave " + who(byte(2)) + " " + std::to_string(n) + " card(s)";
        }
        break;
    case 3:
        if (view.size() >= 5 && byte(2) < count && byte(4) > 0 && byte(4) <= 4 && view.size() == 5u + byte(4))
            return from + " gave " + who(byte(2)) + " " + std::to_string(byte(4)) + " card(s) and drew";
        break;
    case 4: case 10:
        if (view.size() == 3 && byte(2) >= 1 && byte(2) <= 13)
            return from + " placed a book of " + std::string(plurals[byte(2)-1]);
        break;
    case 5: case 6: case 9: case 11:
        if (view.size() == 3) return from + " drew a card";
        break;
    case 7:
        if (view.size() == 4 && byte(2) < count) return from + " ended their turn";
        break;
    case 8:
        if (view.size() == 3 && byte(2) < count) return from + " dealt cards";
        break;
    }
    return {};
}
inline bool visual_request(const View& v, const Action& a) {
    return a.rank >= 0 && a.target > 0 &&
           std::any_of(v.hand.begin(), v.hand.end(), [&](Card c) { return c.rank == a.rank; }) &&
           std::any_of(v.players.begin(), v.players.end(), [&](const Player& p) { return p.slot == a.target; });
}
struct Selection {
    Stamp stamp;
    int rank = -1, target = -1;
    void synchronize(const Stamp& current) {
        if (stamp != current) {
            stamp = current;
            rank = target = -1;
        }
    }
    std::optional<std::size_t> request(const View& v) const {
        if (v.stamp != stamp || !v.connected || v.busy || !v.my_action || !v.in_game ||
            !v.actions_loaded || v.result || rank < 0 || target < 1) return {};
        for (const auto& a : v.actions)
            if (a.rank == rank && a.target == target) return a.index;
        return {};
    }
};
inline bool legal_choice(const View& v, const Stamp& stamp, std::size_t index) {
    return v.connected && !v.busy && v.in_game && !v.result && v.my_action &&
           v.actions_loaded && v.stamp == stamp &&
           std::any_of(v.actions.begin(), v.actions.end(),
                       [index](const Action& a) { return a.index == index; });
}
// Automatically perform only the exact, sole end-turn action. A single
// request, draw, transfer or book action still needs the player's input.
inline std::optional<std::size_t> forced_end_turn(const View& v) {
    if (v.spectator || v.actions.size() != 1 || v.actions.front().text != "End your turn")
        return {};
    const auto index = v.actions.front().index;
    return legal_choice(v, v.stamp, index) ? std::optional<std::size_t>{index} : std::nullopt;
}
// Translate the server's player numbers only for recognized Go Fish labels.
// Never change the underlying action description, index or payload.
inline std::string action_label(const View& v, const Action& a) {
    std::string label = a.text;
    std::size_t start = std::string::npos;
    if (label.starts_with("Request all ")) {
        auto pos = label.find(" from Player ");
        if (pos != label.npos) start = pos + 6;
    } else if (label.starts_with("Tell Player ")) {
        start = 5;
    } else if (label.starts_with("Send the requested ")) {
        auto pos = label.find(" to Player ");
        if (pos != label.npos) start = pos + 4;
    }
    if (start == label.npos) return label;
    auto end = label.find_first_not_of("0123456789", start + 7);
    if (end == label.npos) end = label.size();
    int slot = number(std::string_view(label).substr(start + 7, end - start - 7));
    for (const auto& p : v.players)
        if (p.slot == slot && slot > 0 && !p.name.empty()) {
            label.replace(start, end - start, p.name);
            break;
        }
    return label;
}
} // namespace ram::gui
