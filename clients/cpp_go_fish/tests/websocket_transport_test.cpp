#include "async_transport.hpp"
#include <boost/asio/ssl.hpp>
#include <boost/beast.hpp>
#include <boost/beast/websocket/ssl.hpp>
#include <future>
#include <iostream>
#include <type_traits>
namespace asio = boost::asio;
namespace beast = boost::beast;
namespace ws = beast::websocket;
namespace ssl = asio::ssl;
using asio::ip::tcp;
using namespace std::chrono_literals;
void check(bool ok, const char* msg) {
    if (!ok)
        throw std::runtime_error(msg);
}
std::string framed(std::string_view p) {
    std::string s(4, '\0');
    s[3] = static_cast<char>(p.size());
    s.append(p);
    return s;
}
template <class Peer> void write(Peer& peer, const std::string& data) {
    peer.write(asio::buffer(data));
}
template <class Peer> std::string read(Peer& peer) {
    beast::flat_buffer b;
    peer.read(b);
    check(peer.got_binary(), "Expected binary client message");
    return beast::buffers_to_string(b.data());
}
template <class Peer> void exchange(Peer& peer, std::promise<void>& heartbeat) {
    peer.accept();
    peer.binary(true);
    write(peer, framed(""));
    check(read(peer) == framed(""), "Heartbeat not echoed");
    heartbeat.set_value();
    check(read(peer) == framed("one"), "Wrong first outgoing frame");
    check(read(peer) == framed("two"), "Wrong second outgoing frame");
    // Prefix split in two WS messages; two frames also share one message.
    auto first = framed(std::string("a\0b", 3));
    write(peer, first.substr(0, 2));
    write(peer, first.substr(2, 2));
    write(peer, first.substr(4) + framed("next"));
    write(peer, std::string("\0\0\0\21", 4));
}
void run(bool secure, const char* cert, const char* key) {
    asio::io_context io;
    tcp::acceptor listener(io, {asio::ip::address_v4::loopback(), 0});
    ssl::context tls(ssl::context::tls_server);
    if (secure) {
        tls.use_certificate_chain_file(cert);
        tls.use_private_key_file(key, ssl::context::pem);
    }
    std::promise<void> heartbeat;
    auto heartbeat_result = heartbeat.get_future();
    std::promise<void> server_done;
    auto server_result = server_done.get_future();
    std::jthread server([&] {
        try {
            tcp::socket socket(io);
            listener.accept(socket);
            if (secure) {
                ws::stream<ssl::stream<tcp::socket>> peer(std::move(socket), tls);
                peer.next_layer().handshake(ssl::stream_base::server);
                exchange(peer, heartbeat);
            } else {
                ws::stream<tcp::socket> peer(std::move(socket));
                exchange(peer, heartbeat);
            }
            server_done.set_value();
        } catch (...) {
            server_done.set_exception(std::current_exception());
        }
    });
    std::promise<std::string> first, second, error;
    auto f = first.get_future(), s = second.get_future(), e = error.get_future();
    unsigned received = 0;
    ram::AsyncTransport client(16);
    client.connect(
        std::string(secure ? "wss://localhost:" : "ws://127.0.0.1:") +
            std::to_string(listener.local_endpoint().port()) + "/connect",
        "",
        [&](std::string p) {
            if (received++ == 0)
                first.set_value(std::move(p));
            else
                second.set_value(std::move(p));
        },
        [&](std::string p) { error.set_value(std::move(p)); });
    check(heartbeat_result.wait_for(3s) == std::future_status::ready, "Heartbeat timed out");
    client.send("one");
    client.send("two");
    try {
        client.send(std::string(17, 'x'));
        throw std::runtime_error("Oversized send accepted");
    } catch (const std::length_error&) {
    }
    check(f.wait_for(3s) == std::future_status::ready && f.get() == std::string("a\0b", 3),
          "First frame missing");
    check(s.wait_for(3s) == std::future_status::ready && s.get() == "next", "Second frame missing");
    check(e.wait_for(3s) == std::future_status::ready && e.get() == "Incoming frame too large",
          "Oversize not rejected");
    client.close();
    server_result.get();
}
// A trusted certificate for localhost must not authenticate a numeric IP.
void reject_tls(const char* cert, const char* key, bool wrong_hostname) {
    asio::io_context io;
    tcp::acceptor listener(io, {asio::ip::address_v4::loopback(), 0});
    ssl::context tls(ssl::context::tls_server);
    tls.use_certificate_chain_file(cert);
    tls.use_private_key_file(key, ssl::context::pem);
    std::promise<bool> rejected;
    auto result = rejected.get_future();
    std::jthread server([&] {
        try {
            tcp::socket socket(io);
            listener.accept(socket);
            ssl::stream<tcp::socket> peer(std::move(socket), tls);
            boost::system::error_code ec;
            peer.handshake(ssl::stream_base::server, ec);
            rejected.set_value(!!ec);
        } catch (...) {
            rejected.set_exception(std::current_exception());
        }
    });
    ram::AsyncTransport client;
    bool refused = false;
    try {
        auto host = wrong_hostname ? "127.0.0.1" : "localhost";
        client.connect(
            std::string("wss://") + host + ":" + std::to_string(listener.local_endpoint().port()) +
                "/connect",
            "", [](auto) {}, [](auto) {});
    } catch (const std::exception& e) {
        refused =
            std::string_view(e.what()).find("certificate verify failed") != std::string_view::npos;
    }
    client.close();
    check(result.wait_for(3s) == std::future_status::ready && result.get() && refused,
          "Invalid certificate was not rejected during TLS verification");
}
int main(int argc, char** argv) {
    try {
        check(argc == 4, "Expected mode, certificate and key");
        auto ep = ram::parse_websocket_url("wss://example.com/connect?x=1");
        check(ep.tls && ep.port == "443" && ep.target == "/connect?x=1", "URL parsing failed");
        ep = ram::parse_websocket_url("ws://[::1]:8080");
        check(ep.host == "::1" && ep.port == "8080" && ep.target == "/connect", "IPv6 URL failed");
        for (auto bad :
             {"ws://", "ws://host:", "ws://host:70000", "ws://user@host", "ws://host/#x"}) {
            try {
                ram::parse_websocket_url(bad);
                throw std::runtime_error("Invalid URL accepted");
            } catch (const std::invalid_argument&) {
            }
        }
        const std::string_view mode = argv[1];
        if (mode == "wrong-host")
            reject_tls(argv[2], argv[3], true);
        else if (mode == "untrusted")
            reject_tls(argv[2], argv[3], false);
        else
            run(mode == "tls", argv[2], argv[3]);
        std::cout << "WebSocket tests passed\n";
    } catch (const std::exception& e) {
        std::cerr << e.what() << '\n';
        return 1;
    }
}
