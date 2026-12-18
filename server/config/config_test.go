package config

import (
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaults(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Deployment.Addr != DefaultAddr || cfg.Persistence.Backend != BackendSQLite {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
	if cfg.Server.MaxConnections != 16 || cfg.Session.ReconnectGrace != 15*time.Second {
		t.Errorf("unexpected server defaults: %+v", cfg.Server)
	}
}

func TestListenAddress(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"default", nil, DefaultAddr},
		{"explicit address", map[string]string{"RAMSERVER_ADDR": ":9000"}, ":9000"},
		{"PORT alone", map[string]string{"PORT": "8081"}, ":8081"},
		{"address beats PORT", map[string]string{"RAMSERVER_ADDR": ":9000", "PORT": "8081"}, ":9000"},
		{"cloud uses PORT only", map[string]string{
			"RAMSERVER_DEPLOYMENT_MODE": "cloud", "PORT": "8080", "RAMSERVER_ADDR": ":9000", "FIRESTORE_PROJECT_ID": "p",
		}, ":8080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(env(tt.env))
			if err != nil || cfg.Deployment.Addr != tt.want {
				t.Fatalf("addr = %q, err = %v; want %q", cfg.Deployment.Addr, err, tt.want)
			}
		})
	}
}

func TestCloudDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"RAMSERVER_DEPLOYMENT_MODE": "cloud", "PORT": "8080", "GOOGLE_CLOUD_PROJECT": "demo",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Persistence.Backend != BackendFirestore || cfg.Persistence.FirestoreProjectID != "demo" {
		t.Errorf("unexpected cloud persistence: %+v", cfg.Persistence)
	}
}

func TestCloudRequiresPortAndProject(t *testing.T) {
	_, err := Load(env(map[string]string{"RAMSERVER_DEPLOYMENT_MODE": "cloud"}))
	if err == nil || !strings.Contains(err.Error(), "PORT") || !strings.Contains(err.Error(), "FIRESTORE_PROJECT_ID") {
		t.Fatalf("err = %v, want complaints about PORT and FIRESTORE_PROJECT_ID", err)
	}
}

func TestEveryProblemIsReported(t *testing.T) {
	_, err := Load(env(map[string]string{
		"RAMSERVER_READ_TIMEOUT":    "soon",
		"RAMSERVER_MAX_CONNECTIONS": "many",
		"RAMSERVER_DEPLOYMENT_MODE": "moon",
	}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, name := range []string{"RAMSERVER_READ_TIMEOUT", "RAMSERVER_MAX_CONNECTIONS", "RAMSERVER_DEPLOYMENT_MODE"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not mention %s: %v", name, err)
		}
	}
}

func TestPingMustBeShorterThanReadTimeout(t *testing.T) {
	_, err := Load(env(map[string]string{"RAMSERVER_PING_INTERVAL": "30s"}))
	if err == nil || !strings.Contains(err.Error(), "RAMSERVER_PING_INTERVAL") {
		t.Fatalf("err = %v, want a ping interval complaint", err)
	}
}

func TestOriginsAreSplitAndTrimmed(t *testing.T) {
	cfg, err := Load(env(map[string]string{"RAMSERVER_ALLOWED_ORIGINS": " https://a.example , ,https://*.b.example"}))
	if err != nil || len(cfg.Origins.Allowed) != 2 || cfg.Origins.Allowed[1] != "https://*.b.example" {
		t.Fatalf("origins = %v, err = %v", cfg.Origins.Allowed, err)
	}
}

func TestOriginPatterns(t *testing.T) {
	good := map[string]OriginPattern{
		"https://app.example":     {Scheme: "https", Host: "app.example"},
		"HTTPS://App.Example/":    {Scheme: "https", Host: "app.example"},
		"http://localhost:8080":   {Scheme: "http", Host: "localhost", Port: "8080"},
		"https://*.games.example": {Scheme: "https", Host: "games.example", Wildcard: true},
	}
	for input, want := range good {
		got, err := ParseOriginPattern(input)
		if err != nil || got != want {
			t.Errorf("ParseOriginPattern(%q) = %+v, %v; want %+v", input, got, err, want)
		}
	}

	bad := []string{"", "app.example", "https://", "https://app.example/path",
		"https://*evil.example", "https://a.*.example", "https://*."}
	for _, input := range bad {
		if _, err := ParseOriginPattern(input); err == nil {
			t.Errorf("ParseOriginPattern(%q) succeeded", input)
		}
	}
}

func TestAllowedOriginsAreValidated(t *testing.T) {
	if _, err := Load(env(map[string]string{"RAMSERVER_ALLOWED_ORIGINS": "*"})); err != nil {
		t.Fatalf("a lone * was rejected: %v", err)
	}
	_, err := Load(env(map[string]string{"RAMSERVER_ALLOWED_ORIGINS": "https://ok.example,nonsense"}))
	if err == nil || !strings.Contains(err.Error(), "RAMSERVER_ALLOWED_ORIGINS") {
		t.Fatalf("err = %v, want a complaint naming RAMSERVER_ALLOWED_ORIGINS", err)
	}
}
