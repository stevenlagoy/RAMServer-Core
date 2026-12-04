#include "async_transport.hpp"
#include <stdexcept>

namespace ram {
namespace asio = boost::asio;
using asio::ip::tcp;
AsyncTransport::AsyncTransport(std::uint32_t max_frame) : max_frame_(max_frame) {
    if (!max_frame_)
        throw std::invalid_argument("Maximum frame size must be positive");
}
void AsyncTransport::connect(const std::string& host, const std::string& port,
                             FrameHandler on_frame, ErrorHandler on_error) {
    if (websocket_ || worker_.joinable() || io_.stopped())
        throw std::logic_error("Transport cannot be reused");
    if (is_websocket_url(host)) {
        auto endpoint = parse_websocket_url(host);
        websocket_ = make_websocket_transport(endpoint.tls, max_frame_);
        websocket_->connect(endpoint, std::move(on_frame), std::move(on_error));
        return;
    }
    if (host.find("://") != std::string::npos)
        throw std::invalid_argument("Unsupported URL scheme; use ws:// or wss://");
    tcp::resolver resolver(io_);
    asio::connect(socket_, resolver.resolve(host, port));
    on_frame_ = std::move(on_frame);
    on_error_ = std::move(on_error);
    read_header();
    worker_ = std::thread([this] {
        try {
            io_.run();
        } catch (const std::exception& e) {
            fail(e.what());
        }
    });
}
void AsyncTransport::send(std::string_view payload) {
    if (websocket_) {
        websocket_->send(payload);
        return;
    }
    if (payload.size() > max_frame_)
        throw std::length_error("Outgoing frame too large");
    const auto n = static_cast<std::uint32_t>(payload.size());
    auto frame = std::make_shared<std::string>(4, '\0');
    for (unsigned i = 0; i < 4; ++i)
        (*frame)[i] = static_cast<char>(n >> (24 - i * 8));
    if (!payload.empty())
        frame->append(payload);
    asio::post(io_, [this, frame] {
        if (failed_)
            return;
        const bool idle = writes_.empty();
        writes_.push_back(frame);
        if (idle)
            write_next();
    });
}
void AsyncTransport::write_next() {
    if (failed_ || writes_.empty())
        return;
    auto frame = writes_.front();
    asio::async_write(socket_, asio::buffer(*frame), [this, frame](auto ec, std::size_t) {
        if (ec) {
            fail("Write: " + ec.message());
            return;
        }
        if (failed_)
            return;
        writes_.pop_front();
        write_next();
    });
}
void AsyncTransport::read_header() {
    if (failed_)
        return;
    asio::async_read(socket_, asio::buffer(header_), [this](auto ec, std::size_t) {
        if (ec) {
            fail("Read: " + ec.message());
            return;
        }
        if (failed_)
            return;
        const std::uint32_t n = (std::uint32_t(header_[0]) << 24) |
                                (std::uint32_t(header_[1]) << 16) |
                                (std::uint32_t(header_[2]) << 8) | header_[3];
        if (n > max_frame_) {
            fail("Incoming frame too large");
            return;
        }
        if (!n) {
            send({});
            read_header();
            return;
        } // Server heartbeat: echo once.
        payload_.assign(n, '\0');
        read_payload();
    });
}
void AsyncTransport::read_payload() {
    asio::async_read(socket_, asio::buffer(payload_), [this](auto ec, std::size_t) {
        if (ec) {
            fail("Read: " + ec.message());
            return;
        }
        if (failed_)
            return;
        try {
            on_frame_(std::move(payload_));
        } catch (const std::exception& e) {
            fail(e.what());
            return;
        }
        read_header();
    });
}
void AsyncTransport::fail(std::string error) {
    if (failed_)
        return;
    failed_ = true;
    boost::system::error_code ignored;
    socket_.close(ignored);
    on_error_(std::move(error));
}
void AsyncTransport::close() noexcept {
    if (websocket_) {
        websocket_->close();
        return;
    }
    // Cancel on the I/O thread and drain completions before destroying buffers.
    if (worker_.joinable()) {
        asio::post(io_, [this] {
            failed_ = true;
            boost::system::error_code ignored;
            socket_.shutdown(tcp::socket::shutdown_both, ignored);
            socket_.close(ignored);
        });
        worker_.join();
    }
    boost::system::error_code ignored;
    socket_.shutdown(tcp::socket::shutdown_both, ignored);
    socket_.close(ignored);
}
} // namespace ram
