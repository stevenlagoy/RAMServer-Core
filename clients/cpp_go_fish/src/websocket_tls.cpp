#include "websocket_impl.hpp"
#include <cstdlib>
#ifdef _WIN32
#include <wincrypt.h>
#include <windows.h>
#endif
namespace ram::detail {
void configure_tls(ssl::context& ctx) {
    ctx.set_options(ssl::context::default_workarounds | ssl::context::no_sslv2 |
                    ssl::context::no_sslv3);
    if (!SSL_CTX_set_min_proto_version(ctx.native_handle(), TLS1_2_VERSION))
        throw std::runtime_error("Cannot set TLS minimum version");
    if (const char* path = std::getenv("SSL_CERT_FILE"); path && *path) {
        ctx.load_verify_file(path);
        return;
    }
    boost::system::error_code ec;
    ctx.set_default_verify_paths(ec);
#ifdef _WIN32
    auto store = CertOpenSystemStoreA(0, "ROOT");
    if (store) {
        PCCERT_CONTEXT cert = nullptr;
        auto* target = SSL_CTX_get_cert_store(ctx.native_handle());
        while ((cert = CertEnumCertificatesInStore(store, cert)) != nullptr) {
            const unsigned char* p = cert->pbCertEncoded;
            auto* x = d2i_X509(nullptr, &p, cert->cbCertEncoded);
            if (x) {
                X509_STORE_add_cert(target, x);
                X509_free(x);
            }
            ERR_clear_error();
        }
        CertCloseStore(store, 0);
        return;
    }
#endif
    if (ec)
        throw std::runtime_error("Cannot load TLS roots: " + ec.message());
}
} // namespace ram::detail
namespace ram {
std::unique_ptr<WebSocketTransport> make_secure_websocket(std::uint32_t max_frame) {
    return std::make_unique<detail::Ws<detail::Secure>>(max_frame);
}
} // namespace ram
