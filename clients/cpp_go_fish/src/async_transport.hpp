#pragma once
#include "tcp_transport.hpp"
#include "websocket_transport.hpp"
#include <array>
#include <deque>
#include <functional>
#include <memory>
#include <thread>

namespace ram {
// One I/O thread owns all socket operations after connect. UI calls send/close.
// One connection per instance; callbacks run on the I/O thread.
class AsyncTransport {
  public:
    using FrameHandler = std::function<void(std::string)>;
    using ErrorHandler = std::function<void(std::string)>;
    explicit AsyncTransport(std::uint32_t max_frame = TcpTransport::default_max_frame);
    ~AsyncTransport() {
        close();
    }
    void connect(const std::string& host, const std::string& port, FrameHandler on_frame,
                 ErrorHandler on_error);
    void send(std::string_view payload);
    void close() noexcept;

  private:
    void read_header();
    void read_payload();
    void write_next();
    void fail(std::string error);
    boost::asio::io_context io_;
    boost::asio::ip::tcp::socket socket_{io_};
    std::uint32_t max_frame_;
    std::array<unsigned char, 4> header_{};
    std::string payload_;
    std::deque<std::shared_ptr<std::string>> writes_;
    FrameHandler on_frame_;
    ErrorHandler on_error_;
    std::thread worker_;
    std::unique_ptr<WebSocketTransport> websocket_;
    bool failed_ = false; // I/O thread only
};
} // namespace ram
