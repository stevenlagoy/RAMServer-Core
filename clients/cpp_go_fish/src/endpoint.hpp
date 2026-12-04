#pragma once
#include <stdexcept>
#include <string>
#include <string_view>
namespace ram {
struct Endpoint {
    bool tls = false;
    std::string host, port, authority, target;
};
inline bool is_websocket_url(std::string_view s) {
    return s.starts_with("ws://") || s.starts_with("wss://");
}
inline Endpoint parse_websocket_url(std::string_view url) {
    Endpoint e;
    e.tls = url.starts_with("wss://");
    if (!is_websocket_url(url))
        throw std::invalid_argument("Expected ws:// or wss:// URL");
    url.remove_prefix(e.tls ? 6 : 5);
    if (url.find_first_of("# \t\r\n") != url.npos)
        throw std::invalid_argument("Invalid WebSocket URL");
    auto split = url.find_first_of("/?");
    auto a = url.substr(0, split);
    e.authority = a;
    e.target = split == url.npos ? "/connect" : std::string(url.substr(split));
    if (e.target.starts_with('?'))
        e.target.insert(0, "/connect");
    if (a.empty() || a.find('@') != a.npos)
        throw std::invalid_argument("Invalid WebSocket authority");
    std::string_view p;
    bool explicit_port = false;
    if (a.starts_with('[')) {
        auto end = a.find(']');
        if (end == a.npos)
            throw std::invalid_argument("Invalid IPv6 address");
        e.host = a.substr(1, end - 1);
        if (end + 1 < a.size()) {
            if (a[end + 1] != ':')
                throw std::invalid_argument("Invalid authority");
            p = a.substr(end + 2);
            explicit_port = true;
        }
    } else {
        auto colon = a.find(':');
        e.host = a.substr(0, colon);
        if (colon != a.npos) {
            p = a.substr(colon + 1);
            explicit_port = true;
        }
    }
    if (e.host.empty() || e.host.find_first_of("[]\\") != e.host.npos)
        throw std::invalid_argument("Invalid WebSocket host");
    if (explicit_port) {
        if (p.empty() || p.size() > 5 || p.find_first_not_of("0123456789") != p.npos ||
            std::stoi(std::string(p)) < 1 || std::stoi(std::string(p)) > 65535)
            throw std::invalid_argument("Invalid WebSocket port");
        e.port = p;
    } else
        e.port = e.tls ? "443" : "80";
    return e;
}
} // namespace ram
