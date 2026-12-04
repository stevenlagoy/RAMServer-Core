#pragma once
#include <cerrno>
#include <chrono>
#include <functional>
#include <iostream>
#include <stdexcept>
#include <string>
#include <thread>
#include <utility>
#ifdef _WIN32
#ifndef NOMINMAX
#define NOMINMAX
#endif
#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#include <windows.h>
#else
#include <poll.h>
#include <unistd.h>
#endif

namespace ram::cli {
// Keep the menu and requests on one thread. Poll stdin without blocking on an
// unfinished line. Native Windows consoles supply key events; MSYS2/mintty and
// redirected stdin supply bytes. Unix terminal input retains normal line editing.
class LineInput {
  public:
    enum class Result { line, idle, eof };
    Result poll_line(std::string& line) {
        // Bound the work per poll so a large paste cannot starve server updates.
        for (int i = 0; i < 256; ++i) {
            char c = 0;
            const auto result = next(c);
            if (result == Result::idle)
                return result;
            if (result == Result::eof) {
                if (pending_.empty())
                    return result;
                line = std::exchange(pending_, {});
                return Result::line;
            }
            if (c == '\r')
                continue;
            if (c == '\n') {
                if (native_echo_)
                    std::cout << '\n' << std::flush;
                line = std::exchange(pending_, {});
                return Result::line;
            }
            if (native_echo_ && c == '\b') {
                if (!pending_.empty()) {
                    pending_.pop_back();
                    std::cout << "\b \b" << std::flush;
                }
            } else {
                pending_ += c;
                if (native_echo_)
                    std::cout << c << std::flush;
            }
        }
        return Result::idle;
    }
    void restore_prompt_input() const {
        // Native console keystrokes are ours to echo. A canonical terminal or
        // pipe may hold an unfinished line outside the process; never discard it.
        if (native_echo_)
            std::cout << pending_;
    }
    bool read_line(std::string& line, const std::function<bool()>& connected) {
        while (connected()) {
            auto result = poll_line(line);
            if (result == Result::line)
                return true;
            if (result == Result::eof)
                return false;
            std::this_thread::sleep_for(std::chrono::milliseconds(50));
        }
        return false;
    }

  private:
    std::string pending_;
    bool native_echo_ = false;
#ifdef _WIN32
    HANDLE handle_ = GetStdHandle(STD_INPUT_HANDLE);
    bool initialized_ = false;
    Result next(char& c) {
        if (handle_ == INVALID_HANDLE_VALUE || handle_ == nullptr)
            return Result::eof;
        if (!initialized_) {
            DWORD mode = 0;
            native_echo_ = GetConsoleMode(handle_, &mode) != 0;
            initialized_ = true;
        }
        if (native_echo_) {
            INPUT_RECORD record{};
            DWORD count = 0;
            if (!PeekConsoleInputW(handle_, &record, 1, &count))
                throw std::runtime_error("Could not inspect console input");
            if (!count)
                return Result::idle;
            if (!ReadConsoleInputW(handle_, &record, 1, &count))
                throw std::runtime_error("Could not read console input");
            if (record.EventType != KEY_EVENT || !record.Event.KeyEvent.bKeyDown)
                return Result::idle;
            const auto key = record.Event.KeyEvent.uChar.UnicodeChar;
            if (key == 26 && pending_.empty())
                return Result::eof; // Ctrl+Z
            if (key == L'\r')
                c = '\n';
            else if (key == L'\b' || (key >= 32 && key <= 126))
                c = static_cast<char>(key);
            else
                return Result::idle; // Commands, tokens, ranks and numbers are ASCII.
            return Result::line;
        }
        const auto type = GetFileType(handle_);
        if (type == FILE_TYPE_PIPE) {
            DWORD available = 0;
            if (!PeekNamedPipe(handle_, nullptr, 0, nullptr, &available, nullptr)) {
                const auto error = GetLastError();
                if (error == ERROR_BROKEN_PIPE || error == ERROR_PIPE_NOT_CONNECTED ||
                    error == ERROR_NO_DATA)
                    return Result::eof;
                throw std::runtime_error("Could not inspect terminal input pipe");
            }
            if (!available)
                return Result::idle;
        } else if (type != FILE_TYPE_DISK)
            return Result::eof;
        DWORD got = 0;
        if (!ReadFile(handle_, &c, 1, &got, nullptr)) {
            if (GetLastError() == ERROR_BROKEN_PIPE || GetLastError() == ERROR_HANDLE_EOF)
                return Result::eof;
            throw std::runtime_error("Could not read terminal input");
        }
        return got ? Result::line : Result::eof;
    }
#else
    Result next(char& c) {
        pollfd descriptor{STDIN_FILENO, POLLIN, 0};
        const int ready = ::poll(&descriptor, 1, 0);
        if (ready < 0) {
            if (errno == EINTR)
                return Result::idle;
            throw std::runtime_error("Could not inspect terminal input");
        }
        if (!ready)
            return Result::idle;
        if (descriptor.revents & (POLLERR | POLLNVAL))
            throw std::runtime_error("Terminal input unavailable");
        const auto got = ::read(STDIN_FILENO, &c, 1);
        if (got < 0) {
            if (errno == EINTR || errno == EAGAIN)
                return Result::idle;
            throw std::runtime_error("Could not read terminal input");
        }
        return got ? Result::line : Result::eof;
    }
#endif
};
} // namespace ram::cli
