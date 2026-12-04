#include "cli_action_numbers.hpp"
#include <stdexcept>
void check(bool value) {
    if (!value)
        throw std::runtime_error("Action numbering check failed");
}
int main() {
    ram::cli::ActionNumbers numbers;
    numbers.update("session", 5, 3);
    check(numbers.number(0) == 1 && numbers.number(2) == 3 && numbers.index(2) == 1);
    numbers.update("session", 5, 3); // filter/redisplay preserves IDs
    check(numbers.number(0) == 1);
    numbers.update("session", 6, 2); // asynchronous state change
    check(!numbers.index(1) && !numbers.index(3) && numbers.index(4) == 0);
    numbers.invalidate();
    check(!numbers.index(4));
    numbers.update("different", 6, 1);
    check(numbers.number(0) == 6 && !numbers.index(5));
    numbers.update("different", 7, 0);
    check(!numbers.index(6));
    numbers.update("different", 8, 1);
    check(numbers.number(0) == 7);
}
