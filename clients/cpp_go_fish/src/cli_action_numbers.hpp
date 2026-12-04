#pragma once
#include <cstdint>
#include <limits>
#include <optional>
#include <stdexcept>
#include <string>
namespace ram::cli {
// Never recycle an action number for a different menu. A command may have
// been typed before an asynchronous redraw, particularly with canonical stdin.
class ActionNumbers {
  public:
    void update(const std::string& session, std::uint64_t version, std::size_t count) {
        if (valid_ && session == session_ && version == version_ && count == count_)
            return;
        if (count > std::numeric_limits<std::uint64_t>::max() - next_)
            throw std::overflow_error("Action numbering exhausted");
        session_ = session;
        version_ = version;
        count_ = count;
        first_ = next_;
        next_ += count;
        valid_ = true;
    }
    void invalidate() {
        valid_ = false;
    }
    std::uint64_t number(std::size_t index) const {
        if (!valid_ || index >= count_)
            throw std::out_of_range("Invalid action index");
        return first_ + index;
    }
    std::optional<std::size_t> index(std::uint64_t number) const {
        if (!valid_ || number < first_ || number - first_ >= count_)
            return std::nullopt;
        return static_cast<std::size_t>(number - first_);
    }

  private:
    std::string session_;
    std::uint64_t version_ = 0, first_ = 1, next_ = 1;
    std::size_t count_ = 0;
    bool valid_ = false;
};
} // namespace ram::cli
