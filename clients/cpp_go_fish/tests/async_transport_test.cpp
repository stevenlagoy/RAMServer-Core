#include "async_transport.hpp"
#include <future>
#include <iostream>
#include <stdexcept>

namespace asio = boost::asio;
using asio::ip::tcp;
using namespace std::chrono_literals;
void check(bool ok, const char* msg) {
    if (!ok)
        throw std::runtime_error(msg);
}
void write(tcp::socket& peer, const std::string& bytes) {
    asio::write(peer, asio::buffer(bytes));
}
std::string read(tcp::socket& peer, std::size_t n) {
    std::string data(n, '\0');
    asio::read(peer, asio::buffer(data));
    return data;
}
int main() {
    try {
        asio::io_context io;
        tcp::acceptor listener(io, {asio::ip::address_v4::loopback(), 0});
        // Declare callbacks' targets before transport so they outlive it.
        std::promise<std::string> received, failure;
        auto result = received.get_future(), error = failure.get_future();
        ram::AsyncTransport client(16);
        client.connect(
            "127.0.0.1", std::to_string(listener.local_endpoint().port()),
            [&](std::string p) { received.set_value(std::move(p)); },
            [&](std::string e) { failure.set_value(std::move(e)); });
        tcp::socket peer(io);
        listener.accept(peer);
        // Heartbeat must be echoed with no foreground request.
        write(peer, std::string(4, '\0'));
        check(read(peer, 4) == std::string(4, '\0'), "Idle heartbeat not echoed");
        client.send("one");
        client.send("two");
        check(read(peer, 14) == std::string("\0\0\0\3one\0\0\0\3two", 14),
              "Outgoing frames interleaved");
        write(peer, std::string("\0\0", 2));
        write(peer, std::string("\0\3a\0b", 5));
        check(result.wait_for(2s) == std::future_status::ready &&
                  result.get() == std::string("a\0b", 3),
              "Fragmented receive failed");
        try {
            client.send(std::string(17, 'x'));
            throw std::runtime_error("Oversized send accepted");
        } catch (const std::length_error&) {
        }
        write(peer, std::string("\0\0\0\21", 4));
        check(error.wait_for(2s) == std::future_status::ready &&
                  error.get() == "Incoming frame too large",
              "Oversized receive accepted");
        client.close();
        // Closing while blocked on an idle read must finish promptly.
        ram::AsyncTransport idle;
        idle.connect(
            "127.0.0.1", std::to_string(listener.local_endpoint().port()), [](auto) {},
            [](auto) {});
        tcp::socket peer2(io);
        listener.accept(peer2);
        idle.close();
        boost::system::error_code ec;
        std::array<char, 1> buffer{};
        peer2.read_some(asio::buffer(buffer), ec);
        check(ec == asio::error::eof || ec == asio::error::connection_reset,
              "Idle socket not closed");
        std::cout << "Async transport tests passed\n";
    } catch (const std::exception& e) {
        std::cerr << e.what() << '\n';
        return 1;
    }
}
