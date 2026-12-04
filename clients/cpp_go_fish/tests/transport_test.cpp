#include "tcp_transport.hpp"
#include <array>
#include <future>
#include <iostream>
#include <stdexcept>

namespace asio = boost::asio;
using asio::ip::tcp;
void check(bool condition, const char* message) {
    if (!condition)
        throw std::runtime_error(message);
}
int main() {
    try {
        asio::io_context io;
        tcp::acceptor listener(io, {asio::ip::address_v4::loopback(), 0});
        ram::TcpTransport client(16);
        client.connect("127.0.0.1", std::to_string(listener.local_endpoint().port()));
        tcp::socket peer(io);
        listener.accept(peer);
        client.send_frame("hello");
        std::array<unsigned char, 9> bytes{};
        asio::read(peer, asio::buffer(bytes));
        check(bytes == std::array<unsigned char, 9>{0, 0, 0, 5, 'h', 'e', 'l', 'l', 'o'},
              "Incorrect outgoing frame");
        client.send_frame({});
        std::array<unsigned char, 4> heartbeat{};
        asio::read(peer, asio::buffer(heartbeat));
        check(heartbeat == std::array<unsigned char, 4>{}, "Incorrect heartbeat");
        try {
            client.send_frame(std::string(17, 'x'));
            throw std::runtime_error("Oversized send accepted");
        } catch (const std::length_error&) {
        }
        // Send two frames over the same stream, including a fragmented prefix.
        asio::write(peer, asio::buffer(std::array<unsigned char, 2>{0, 0}));
        auto reader = std::async(std::launch::async, [&] { return client.read_frame(); });
        asio::write(peer,
                    asio::buffer(std::array<unsigned char, 9>{0, 3, 'a', '\0', 'b', 0, 0, 0, 0}));
        check(reader.get() == std::string("a\0b", 3), "Incorrect incoming frame");
        check(client.read_frame().empty(), "Incorrect incoming heartbeat");
        asio::write(peer, asio::buffer(std::array<unsigned char, 4>{0, 0, 0, 17}));
        try {
            client.read_frame();
            throw std::runtime_error("Oversized receive accepted");
        } catch (const std::length_error&) {
        }
        // A fresh connection must reject a truncated payload.
        ram::TcpTransport truncated;
        truncated.connect("127.0.0.1", std::to_string(listener.local_endpoint().port()));
        tcp::socket peer2(io);
        listener.accept(peer2);
        asio::write(peer2, asio::buffer(std::array<unsigned char, 5>{0, 0, 0, 3, 'a'}));
        peer2.shutdown(tcp::socket::shutdown_send);
        try {
            truncated.read_frame();
            throw std::runtime_error("Truncated payload accepted");
        } catch (const boost::system::system_error&) {
        }
        std::cout << "Transport tests passed\n";
    } catch (const std::exception& error) {
        std::cerr << error.what() << '\n';
        return 1;
    }
}
