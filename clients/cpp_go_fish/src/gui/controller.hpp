#pragma once
#include "model.hpp"
#include <memory>

namespace ram::gui {
enum class Op { connect, disconnect, browse, create_public, create_private, join, quick_match,
                ready, unready, leave, action, retry_actions };
struct Command {
    Op op;
    std::string host, port, name, id;
    Stamp stamp;
    std::size_t index = 0;
};
// This header intentionally contains neither Raylib nor the networking/Protobuf headers.
// Raylib and Win32 have conflicting declarations; keep the two translation units separate.
class Controller {
  public:
    Controller();
    ~Controller();
    Controller(const Controller&) = delete;
    Controller& operator=(const Controller&) = delete;
    View view() const;
    bool post(Command command);
  private:
    struct Impl;
    std::unique_ptr<Impl> impl_;
};
} // namespace ram::gui
