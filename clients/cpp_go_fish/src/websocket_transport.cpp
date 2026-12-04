#include "websocket_impl.hpp"
namespace ram {
std::unique_ptr<WebSocketTransport> make_secure_websocket(std::uint32_t);
std::unique_ptr<WebSocketTransport> make_websocket_transport(bool tls, std::uint32_t max_frame) {
    if (tls)
        return make_secure_websocket(max_frame);
    return std::make_unique<detail::Ws<detail::Plain>>(max_frame);
}
} // namespace ram
