package server

import (
	"net/http/httptest"
	"testing"
)

func TestOriginPolicy(t *testing.T) {
	games := []string{"https://*.games.example"}
	tests := []struct {
		name    string
		allowed []string
		origin  string
		want    bool
	}{
		{"native client sends no origin", nil, "", true},
		{"same host", nil, "https://server.example", true},
		{"same host in another case", nil, "https://SERVER.example", true},
		{"localhost on any port", nil, "http://localhost:5173", true},
		{"localhost on another port", nil, "http://localhost:9", true},
		{"loopback IPv4", nil, "http://127.0.0.1:3000", true},
		{"loopback IPv6", nil, "http://[::1]:3000", true},
		{"another site by default", nil, "https://evil.example", false},
		{"opaque origin by default", nil, "null", false},

		{"listed origin", []string{"https://app.example"}, "https://app.example", true},
		{"listed origin, wrong scheme", []string{"https://app.example"}, "http://app.example", false},
		{"listed origin, wrong port", []string{"https://app.example"}, "https://app.example:8443", false},
		{"listed origin with a port", []string{"https://app.example:8443"}, "https://app.example:8443", true},

		{"wildcard matches a subdomain", games, "https://play.games.example", true},
		{"wildcard matches a deeper subdomain", games, "https://a.b.games.example", true},
		{"wildcard excludes the apex", games, "https://games.example", false},
		{"wildcard is not a plain suffix match", games, "https://evilgames.example", false},
		{"wildcard checks the scheme", games, "http://play.games.example", false},

		{"star allows any site", []string{"*"}, "https://evil.example", true},
		{"star allows the opaque origin", []string{"*"}, "null", true},
		{"malformed entries are ignored", []string{"not an origin", "https://*evil.example"}, "https://evil.example", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://server.example/connect", nil)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if got := newOriginPolicy(tt.allowed).allows(req); got != tt.want {
				t.Errorf("allows(%q) with %v = %v, want %v", tt.origin, tt.allowed, got, tt.want)
			}
		})
	}
}
