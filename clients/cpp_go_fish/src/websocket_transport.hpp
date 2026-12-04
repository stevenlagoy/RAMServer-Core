#pragma once
#include "endpoint.hpp"
#include <cstdint>
#include <functional>
#include <memory>
namespace ram {
class WebSocketTransport {
  public:
    using FrameHandler = std::function<void(std::string)>;
    using ErrorHandler = std::function<void(std::string)>;
    virtual ~WebSocketTransport() = default;
    virtual void connect(const Endpoint&, FrameHandler, ErrorHandler) = 0;
    virtual void send(std::string_view) = 0;
    virtual void close() noexcept = 0;
};
std::unique_ptr<WebSocketTransport> make_websocket_transport(bool tls, std::uint32_t max_frame);
} // namespace ram
