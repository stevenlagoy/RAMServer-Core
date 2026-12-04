#include "cli_format.hpp"
#include <iostream>
#include <stdexcept>
void check(bool condition, const char* message) {
    if (!condition)
        throw std::runtime_error(message);
}
int main() {
    using ram::cli::format_cards;
    try {
        check(format_cards("8\xE2\x99\xA3,2\xE2\x99\xA0,4\xE2\x99\xA3,10\xE2\x99\xA3,K\xE2\x99\xA0,"
                           "6\xE2\x99\xA0,K\xE2\x99\xA3",
                           true) == "2S | 4C | 6S | 8C | 10C | KC KS",
              "Reported Windows hand should be ASCII and sorted");
        check(format_cards("A\xE2\x99\xA5,A\xE2\x99\xA6,A\xE2\x99\xA0,A\xE2\x99\xA3", true) ==
                  "AC AD AH AS",
              "All four suits");
        check(format_cards("K,2,A,10,J") == "A 2 10 J K", "Sorted books");
        check(format_cards("none", true) == "none" && format_cards("?", true) == "unknown",
              "Empty and missing values distinct");
        check(format_cards("", true) == "none", "Empty input");
        std::cout << "CLI formatting tests passed\n";
    } catch (const std::exception& e) {
        std::cerr << e.what() << '\n';
        return 1;
    }
}
