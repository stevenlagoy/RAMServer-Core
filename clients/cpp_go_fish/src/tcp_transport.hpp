#pragma once
#include <boost/asio.hpp>
#include <cstdint>
#include <string>
#include <string_view>
#include <utility>

namespace ram {
// Synchronous, single-threaded transport. An empty frame is a heartbeat.
class TcpTransport {
  public:
    static constexpr std::uint32_t default_max_frame = 65536;
    explicit TcpTransport(std::uint32_t max_frame = default_max_frame);
    void connect(const std::string& host, const std::string& port);
    void close() noexcept;
    void send_frame(std::string_view payload);
    std::string read_frame();

  private:
    boost::asio::io_context io_;
    boost::asio::ip::tcp::socket socket_{io_};
    std::uint32_t max_frame_;
};
} // namespace ram
