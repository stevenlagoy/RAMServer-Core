package server

import (
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/stevenlagoy/ramserver-core/server/config"
)

// originPolicy decides which browser pages may open a WebSocket to the server.
//
// The check exists to stop cross-site WebSocket hijacking, where a hostile page rides on a
// victim's cookies. RAMServer reads no cookies: identity comes from the reconnect token inside
// the protocol and the admin API uses a bearer header, so a foreign page gains nothing it could
// not get by connecting as an anonymous player. Browsers are the only clients that enforce
// Origin at all, so it can never act as access control.
//
// If the server ever starts honoring an ambient credential such as a cookie, tighten this
// policy in the same change.
type originPolicy struct {
	allowAll bool
	patterns []config.OriginPattern
}

// newOriginPolicy builds the policy from RAMSERVER_ALLOWED_ORIGINS entries. config.Load already
// rejects malformed entries, so the log line below only appears for callers who bypass it.
func newOriginPolicy(allowed []string) originPolicy {
	var policy originPolicy
	for _, entry := range allowed {
		if entry == "*" {
			policy.allowAll = true
			continue
		}
		pattern, err := config.ParseOriginPattern(entry)
		if err != nil {
			log.Printf("ignoring allowed origin: %v", err)
			continue
		}
		policy.patterns = append(policy.patterns, pattern)
	}
	return policy
}

// allows is the upgrader's CheckOrigin function. The rules run in this order:
//  1. A request with no Origin header comes from a native client: allow.
//  2. "*" is configured: allow everything, including the opaque origin "null".
//  3. The origin is the server's own host: allow.
//  4. The origin is localhost or a loopback address on any port: allow, so web clients
//     can be tested against any server with no setup.
//  5. The origin matches a configured pattern: allow.
//  6. Anything else: reject.
func (p originPolicy) allows(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" || p.allowAll {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) || isLoopbackHost(u.Hostname()) {
		return true
	}
	for _, pattern := range p.patterns {
		if matchesPattern(pattern, u) {
			return true
		}
	}
	return false
}

func matchesPattern(pattern config.OriginPattern, origin *url.URL) bool {
	if pattern.Scheme != strings.ToLower(origin.Scheme) || pattern.Port != origin.Port() {
		return false
	}
	host := strings.ToLower(origin.Hostname())
	if pattern.Wildcard {
		return strings.HasSuffix(host, "."+pattern.Host)
	}
	return host == pattern.Host
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
