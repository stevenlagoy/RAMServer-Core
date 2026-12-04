#pragma once
#include <algorithm>
#include <array>
#include <string>
#include <string_view>
#include <utility>
#include <vector>

namespace ram::cli {
// The server uses UTF-8 suits. ASCII is deliberately independent of the terminal code page.
inline std::string ascii_suits(std::string text) {
    constexpr std::array<std::pair<std::string_view, std::string_view>, 4> suits{
        {{"\xE2\x99\xA0", "S"},
         {"\xE2\x99\xA5", "H"},
         {"\xE2\x99\xA6", "D"},
         {"\xE2\x99\xA3", "C"}}};
    for (const auto& [symbol, letter] : suits) {
        std::size_t pos = 0;
        while ((pos = text.find(symbol, pos)) != std::string::npos) {
            text.replace(pos, symbol.size(), letter);
            pos += letter.size();
        }
    }
    return text;
}
inline std::vector<std::string> split_cards(std::string_view text) {
    std::vector<std::string> cards;
    if (text.empty() || text == "none" || text == "?")
        return cards;
    while (!text.empty()) {
        auto end = text.find(',');
        if (end != 0)
            cards.emplace_back(text.substr(0, end));
        if (end == std::string_view::npos)
            break;
        text.remove_prefix(end + 1);
    }
    return cards;
}
inline int rank_order(std::string_view card) {
    constexpr std::array<std::string_view, 13> ranks{"A", "2", "3",  "4", "5", "6", "7",
                                                     "8", "9", "10", "J", "Q", "K"};
    // Cards end in one ASCII suit letter after conversion. Books have no suit.
    if (card.size() > 1 && std::string_view("SHDC").find(card.back()) != std::string_view::npos)
        card.remove_suffix(1);
    const auto it = std::find(ranks.begin(), ranks.end(), card);
    return static_cast<int>(it - ranks.begin());
}
inline std::string format_cards(std::string_view text, bool hand = false) {
    if (text == "?")
        return "unknown";
    auto cards = split_cards(ascii_suits(std::string(text)));
    if (cards.empty())
        return "none";
    std::stable_sort(cards.begin(), cards.end(), [](const auto& a, const auto& b) {
        if (rank_order(a) != rank_order(b))
            return rank_order(a) < rank_order(b);
        return a < b;
    });
    std::string out;
    for (std::size_t i = 0; i < cards.size(); ++i) {
        if (i)
            out += hand && rank_order(cards[i]) != rank_order(cards[i - 1]) ? " | " : " ";
        out += cards[i];
    }
    return out;
}
} // namespace ram::cli
