#include "tcp_transport.hpp"
#include <array>
#include <stdexcept>

namespace ram {
namespace asio = boost::asio;
using asio::ip::tcp;
TcpTransport::TcpTransport(std::uint32_t max_frame) : max_frame_(max_frame) {
    if (!max_frame_)
        throw std::invalid_argument("Maximum frame size must be positive");
}
void TcpTransport::connect(const std::string& host, const std::string& port) {
    tcp::resolver resolver(io_);
    asio::connect(socket_, resolver.resolve(host, port));
}
void TcpTransport::close() noexcept {
    boost::system::error_code ignored;
    socket_.shutdown(tcp::socket::shutdown_both, ignored);
    socket_.close(ignored);
}
void TcpTransport::send_frame(std::string_view payload) {
    if (payload.size() > max_frame_)
        throw std::length_error("Outgoing frame too large");
    const auto n = static_cast<std::uint32_t>(payload.size());
    const std::array<unsigned char, 4> prefix{
        static_cast<unsigned char>(n >> 24), static_cast<unsigned char>(n >> 16),
        static_cast<unsigned char>(n >> 8), static_cast<unsigned char>(n)};
    try {
        asio::write(socket_, asio::buffer(prefix));
        if (!payload.empty())
            asio::write(socket_, asio::buffer(payload.data(), payload.size()));
    } catch (...) {
        close();
        throw;
    }
}
std::string TcpTransport::read_frame() {
    try {
        std::array<unsigned char, 4> prefix{};
        asio::read(socket_, asio::buffer(prefix));
        const std::uint32_t n = (std::uint32_t(prefix[0]) << 24) |
                                (std::uint32_t(prefix[1]) << 16) | (std::uint32_t(prefix[2]) << 8) |
                                prefix[3];
        if (n > max_frame_)
            throw std::length_error("Incoming frame too large");
        std::string payload(n, '\0');
        if (n)
            asio::read(socket_, asio::buffer(payload));
        return payload;
    } catch (...) {
        close();
        throw;
    }
}
} // namespace ram
