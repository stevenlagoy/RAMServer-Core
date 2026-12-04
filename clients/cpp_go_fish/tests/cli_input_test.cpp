#include "cli_input.hpp"
#include <stdexcept>
void check(bool value) {
    if (!value)
        throw std::runtime_error("Line input check failed");
}
int main() {
    using ram::cli::LineInput;
    // Feed an actual pipe and keep its writing end open to exercise partial
    // lines without blocking. Windows uses the same branch as a mintty pipe.
#ifdef _WIN32
    HANDLE reader{}, writer{};
    check(CreatePipe(&reader, &writer, nullptr, 0) != 0);
    auto original = GetStdHandle(STD_INPUT_HANDLE);
    check(SetStdHandle(STD_INPUT_HANDLE, reader) != 0);
    auto write_text = [&](const std::string& text) {
        DWORD n = 0;
        check(WriteFile(writer, text.data(), static_cast<DWORD>(text.size()), &n, nullptr) != 0 &&
              n == text.size());
    };
#else
    int fds[2];
    check(pipe(fds) == 0);
    int original = dup(STDIN_FILENO);
    check(original >= 0 && dup2(fds[0], STDIN_FILENO) >= 0);
    close(fds[0]);
    auto write_text = [&](const std::string& text) {
        check(write(fds[1], text.data(), text.size()) == static_cast<ssize_t>(text.size()));
    };
#endif
    LineInput input;
    std::string line;
    check(input.poll_line(line) == LineInput::Result::idle);
    write_text("act");
    check(input.poll_line(line) == LineInput::Result::idle);
    check(input.poll_line(line) == LineInput::Result::idle);
    write_text("ion 25\r\nhelp\nlast");
    check(input.poll_line(line) == LineInput::Result::line && line == "action 25");
    check(input.poll_line(line) == LineInput::Result::line && line == "help");
    check(input.poll_line(line) == LineInput::Result::idle);
#ifdef _WIN32
    CloseHandle(writer);
#else
    close(fds[1]);
#endif
    check(input.poll_line(line) == LineInput::Result::line && line == "last");
    check(input.poll_line(line) == LineInput::Result::eof);
#ifdef _WIN32
    SetStdHandle(STD_INPUT_HANDLE, original);
    CloseHandle(reader);
#else
    dup2(original, STDIN_FILENO);
    close(original);
#endif
}
