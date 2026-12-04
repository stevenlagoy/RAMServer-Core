#pragma once
#include "websocket_transport.hpp"
#include <boost/asio.hpp>
#include <boost/asio/ssl.hpp>
#include <boost/beast.hpp>
#include <boost/beast/ssl.hpp>
#include <boost/beast/websocket/ssl.hpp>
#include <deque>
#include <thread>
#include <type_traits>
#include <utility>
namespace ram::detail {
namespace asio = boost::asio;
namespace beast = boost::beast;
namespace ws = beast::websocket;
namespace ssl = asio::ssl;
using asio::ip::tcp;
using Plain = ws::stream<beast::tcp_stream>;
using Secure = ws::stream<beast::ssl_stream<beast::tcp_stream>>;
void configure_tls(ssl::context& ctx);
template <class Stream> class Ws final : public WebSocketTransport {
  public:
    explicit Ws(std::uint32_t max_frame) : max_frame_(max_frame) {
        if constexpr (std::is_same_v<Stream, Secure>)
            stream_ = std::make_unique<Stream>(io_, tls_);
        else
            stream_ = std::make_unique<Stream>(io_);
    }
    ~Ws() override {
        close();
    }
    void connect(const Endpoint& e, FrameHandler frame, ErrorHandler error) override {
        on_frame_ = std::move(frame);
        on_error_ = std::move(error);
        if constexpr (std::is_same_v<Stream, Secure>) {
            configure_tls(tls_);
            stream_->next_layer().set_verify_mode(ssl::verify_peer);
            stream_->next_layer().set_verify_callback(ssl::host_name_verification(e.host));
            boost::system::error_code ip_error;
            asio::ip::make_address(e.host, ip_error);
            if (ip_error &&
                !SSL_set_tlsext_host_name(stream_->next_layer().native_handle(), e.host.c_str()))
                throw std::runtime_error("Unable to set TLS server name");
        }
        tcp::resolver resolver(io_);
        asio::steady_timer deadline(io_);
        boost::system::error_code result;
        bool finished = false, timed_out = false;
        auto finish = [&](boost::system::error_code ec) {
            if (finished)
                return;
            finished = true;
            result = ec;
            deadline.cancel();
        };
        auto handshake = [&] {
            stream_->binary(true);
            stream_->read_message_max(static_cast<std::uint64_t>(max_frame_) + 4);
            stream_->set_option(ws::stream_base::timeout::suggested(beast::role_type::client));
            stream_->async_handshake(e.authority, e.target, [&](auto ec) { finish(ec); });
        };
        deadline.expires_after(std::chrono::seconds(20));
        deadline.async_wait([&](auto ec) {
            if (!ec && !finished) {
                timed_out = true;
                resolver.cancel();
                stop_socket();
            }
        });
        resolver.async_resolve(e.host, e.port, [&](auto ec, auto endpoints) {
            if (ec || timed_out) {
                finish(ec);
                return;
            }
            beast::get_lowest_layer(*stream_).async_connect(endpoints, [&](auto ec2, auto) {
                if (ec2 || timed_out) {
                    finish(ec2);
                    return;
                }
                if constexpr (std::is_same_v<Stream, Secure>)
                    stream_->next_layer().async_handshake(ssl::stream_base::client, [&](auto ec3) {
                        if (ec3 || timed_out)
                            finish(ec3);
                        else
                            handshake();
                    });
                else
                    handshake();
            });
        });
        io_.run();
        if (timed_out)
            throw std::runtime_error("WebSocket connection timed out");
        if (result)
            throw std::runtime_error("WebSocket connection: " + result.message());
        io_.restart();
        read_next();
        worker_ = std::thread([this] {
            try {
                io_.run();
            } catch (const std::exception& ex) {
                fail(ex.what());
            }
        });
    }
    void send(std::string_view payload) override {
        if (payload.size() > max_frame_)
            throw std::length_error("Outgoing frame too large");
        auto data = std::make_shared<std::string>(4, '\0');
        auto n = static_cast<std::uint32_t>(payload.size());
        for (unsigned i = 0; i < 4; ++i)
            (*data)[i] = static_cast<char>(n >> (24 - i * 8));
        if (!payload.empty())
            data->append(payload);
        asio::post(io_, [this, data] {
            if (failed_)
                return;
            bool idle = writes_.empty();
            writes_.push_back(data);
            if (idle)
                write_next();
        });
    }
    void close() noexcept override {
        if (worker_.joinable()) {
            asio::post(io_, [this] {
                failed_ = true;
                stop_socket();
            });
            worker_.join();
        }
        stop_socket();
    }

  private:
    void stop_socket() noexcept {
        boost::system::error_code ec;
        auto& socket = beast::get_lowest_layer(*stream_).socket();
        socket.shutdown(tcp::socket::shutdown_both, ec);
        socket.close(ec);
    }
    void fail(std::string error) {
        if (failed_)
            return;
        failed_ = true;
        stop_socket();
        on_error_(std::move(error));
    }
    void write_next() {
        if (failed_ || writes_.empty())
            return;
        auto data = writes_.front();
        stream_->async_write(asio::buffer(*data), [this, data](auto ec, std::size_t) {
            if (ec) {
                fail("WebSocket write: " + ec.message());
                return;
            }
            if (failed_)
                return;
            writes_.pop_front();
            write_next();
        });
    }
    void read_next() {
        if (failed_)
            return;
        stream_->async_read(buffer_, [this](auto ec, std::size_t) {
            if (ec) {
                fail("WebSocket read: " + ec.message());
                return;
            }
            if (failed_)
                return;
            if (!stream_->got_binary()) {
                fail("Expected binary WebSocket message");
                return;
            }
            try {
                auto bytes = beast::buffers_to_string(buffer_.data());
                buffer_.consume(buffer_.size());
                consume(bytes);
            } catch (const std::exception& ex) {
                fail(ex.what());
                return;
            }
            read_next();
        });
    }
    void consume(std::string_view bytes) {
        // RAMServer may split a single frame across multiple binary WS messages.
        while (!bytes.empty()) {
            if (header_.size() < 4) {
                auto n = std::min<std::size_t>(4 - header_.size(), bytes.size());
                header_.append(bytes.substr(0, n));
                bytes.remove_prefix(n);
                if (header_.size() != 4)
                    continue;
                expected_ = 0;
                for (unsigned char ch : header_)
                    expected_ = (expected_ << 8) | ch;
                if (expected_ > max_frame_)
                    throw std::length_error("Incoming frame too large");
                if (!expected_) {
                    header_.clear();
                    send({});
                    continue;
                }
            }
            auto n = std::min<std::size_t>(expected_ - payload_.size(), bytes.size());
            payload_.append(bytes.substr(0, n));
            bytes.remove_prefix(n);
            if (payload_.size() == expected_) {
                auto complete = std::move(payload_);
                payload_.clear();
                header_.clear();
                on_frame_(std::move(complete));
            }
        }
    }
    asio::io_context io_;
    ssl::context tls_{ssl::context::tls_client};
    std::unique_ptr<Stream> stream_;
    std::uint32_t max_frame_, expected_ = 0;
    beast::flat_buffer buffer_;
    std::string header_, payload_;
    std::deque<std::shared_ptr<std::string>> writes_;
    FrameHandler on_frame_;
    ErrorHandler on_error_;
    std::thread worker_;
    bool failed_ = false;
};
} // namespace ram::detail
