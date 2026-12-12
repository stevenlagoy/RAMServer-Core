package config

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type DeploymentMode string
type PersistenceBackend string

const (
	ModeLocal DeploymentMode = "local"
	ModeCloud DeploymentMode = "cloud"

	BackendSQLite    PersistenceBackend = "sqlite"
	BackendFirestore PersistenceBackend = "firestore"

	DefaultAddr = "127.0.0.1:8080"
)

// Every operator-controlled setting grouped by subsystem
type Config struct {
	Deployment  Deployment
	Server      Server
	Session     Session
	Persistence Persistence
	Admin       Admin
	Origins     Origins
	Games       Games
}

type Deployment struct {
	Mode DeploymentMode // ModeLocal or ModeCloud
	Addr string         // Listen address of HTTP/WebSocket server
}

type Server struct {
	MaxConnections      int           // Scale as #matches * 6 + some headroom
	MaxConnectionsPerIP int           // Concurrent connections allowed from one IP address
	ReadTimeout         time.Duration // A client must send some frame (including heartbeats) this often
	FirstMessageTimeout time.Duration // A new connection must send its first frame within this time
	WriteTimeout        time.Duration
	CloseTimeout        time.Duration // How long queued replies get to flush before a connection is closed
	PingInterval        time.Duration // Must be shorter than ReadTimeout
	OutQueueSize        int           // Messages queued per client before it is dropped as too slow
	ReadHeaderTimeout   time.Duration // HTTP header read limit
	ShutdownTimeout     time.Duration // HTTP graceful shutdown limit
}

type Session struct {
	ReconnectGrace time.Duration // How long a disconnected player keeps their seat
}

type Persistence struct {
	Backend            PersistenceBackend
	SQLitePath         string
	PendingDir         string // Recovery files for SQLite; defaults to "pending" beside SQLitePath
	FirestoreProjectID string
	RecoveryTimeout    time.Duration // Limit for replaying pending matches at startup
}

type Admin struct {
	Addr             string // Local admin listener; empty to disable
	TokensFile       string
	AllowNonLoopback bool
	LogLines         int // Log lines kept in memory for admin API
}

// Lists non-local browser origins allowed to open a WebSocket
type Origins struct {
	Allowed []string // "*" or entries like https://app.example or htts://*.example.com
}

// One parsed entry of Origins.Allowed
type OriginPattern struct {
	Scheme   string // lower case, like "https"
	Host     string // lower case, no port
	Port     string // empty for scheme's default port
	Wildcard bool   // matches any subdomain of Host but not Host iteself
}

// Parses an entry of the form scheme://host[:port]
func ParseOriginPattern(s string) (OriginPattern, error) {
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		return OriginPattern{}, fmt.Errorf("%q must look like scheme://host[:post]", s)
	}
	host := strings.ToLower(u.Hostname())
	wildcard := strings.HasPrefix(host, "*.")
	host = strings.TrimPrefix(host, "*.")
	if host == "" || strings.Contains(host, "*") {
		return OriginPattern{}, fmt.Errorf("%q may only use * as a leading subdomain wildcard, as in https://*.example.com", s)
	}
	return OriginPattern{Scheme: strings.ToLower(u.Scheme), Host: host, Port: u.Port(), Wildcard: wildcard}, nil
}

type Games struct {
	StubGame bool // Registers the test-only "stub" game
}

// Configuration used when no environment variables are set
func Default() Config {
	cfg, _ := Load(func(string) string { return "" })
	return cfg
}

// Reads the configuration through getenv (normally os.Getenv)
func Load(getenv func(string) string) (Config, error) {
	l := &loader{getenv: getenv}
	var c Config

	c.Deployment.Mode = DeploymentMode(l.str("RAMSERVER_DEPLOYMENT_MODE", string(ModeLocal)))
	c.Deployment.Addr = l.listenAddr(c.Deployment.Mode)

	c.Server = Server{
		MaxConnections:      l.integer("RAMSERVER_MAX_CONNECTIONS", 16),
		MaxConnectionsPerIP: l.integer("RAMSERVER_MAX_CONNECTIONS_PER_IP", 4),
		ReadTimeout:         l.duration("RAMSERVER_READ_TIMEOUT", 30*time.Second),
		FirstMessageTimeout: l.duration("RAMSERVER_FIRST_MESSAGE_TIMEOUT", 5*time.Second),
		WriteTimeout:        l.duration("RAMSERVER_WRITE_TIMEOUT", 10*time.Second),
		CloseTimeout:        l.duration("RAMSERVER_CLOSE_TIMEOUT", 10*time.Second),
		PingInterval:        l.duration("RAMSERVER_PING_INTERVAL", 10*time.Second),
		OutQueueSize:        l.integer("RAMSERVER_OUT_QUEUE_SIZE", 32),
		ReadHeaderTimeout:   l.duration("RAMSERVER_HTTP_READ_HEADER_TIMEOUT", 10*time.Second),
		ShutdownTimeout:     l.duration("RAMSERVER_SHUTDOWN_TIMEOUT", 10*time.Second),
	}

	c.Session.ReconnectGrace = l.duration("RAMSERVER_RECONNECT_GRACE", 15*time.Second)

	defaultBackend := BackendSQLite
	if c.Deployment.Mode == ModeCloud {
		defaultBackend = BackendFirestore
	}
	c.Persistence.Backend = PersistenceBackend(l.str("RAMSERVER_PERSISTENCE_BACKEND", string(defaultBackend)))
	c.Persistence.SQLitePath = l.str("RAMSERVER_DB_PATH", "data/ramserver.sqlite")
	c.Persistence.PendingDir = l.str("RAMSERVER_PENDING_DIR",
		filepath.Join(filepath.Dir(c.Persistence.SQLitePath), "pending"))
	c.Persistence.FirestoreProjectID = l.str("FIRESTORE_PROJECT_ID", l.str("GOOGLE_CLOUD_PROJECT", ""))
	c.Persistence.RecoveryTimeout = l.duration("RAMSERVER_RECOVERY_TIMEOUT", 30*time.Second)

	c.Admin = Admin{
		Addr:             l.str("RAMSERVER_ADMIN_ADDR", ""),
		TokensFile:       l.str("RAMSERVER_ADMIN_TOKENS_FILE", ""),
		AllowNonLoopback: l.flag("RAMSERVER_ADMIN_ALLOW_NONLOOPBACK"),
		LogLines:         l.integer("RAMSERVER_ADMIN_LOG_LINES", 2000),
	}

	c.Origins.Allowed = l.list("RAMSERVER_ALLOWED_ORIGINS")
	c.Games.StubGame = l.str("RAMSERVER_STUB_GAME", "") != ""

	return c, errors.Join(append(l.errs, c.validate()...)...)
}

func (c Config) validate() []error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	switch c.Deployment.Mode {
	case ModeLocal, ModeCloud:
	default:
		bad("RAMSERVER_DEPLOYMENT_MODE: %q must be %q or %q", c.Deployment.Mode, ModeLocal, ModeCloud)
	}

	switch c.Persistence.Backend {
	case BackendSQLite:
	case BackendFirestore:
		if c.Persistence.FirestoreProjectID == "" {
			bad("FIRESTORE_PROJECT_ID (or GOOGLE_CLOUD_PROJECT) is required for the firestore backend")
		}
	default:
		bad("RAMSERVER_PERSISTENCE_BACKEND: %q must be %q or %q", c.Persistence.Backend, BackendSQLite, BackendFirestore)
	}

	for _, origin := range c.Origins.Allowed {
		if origin == "*" {
			continue
		}
		if _, err := ParseOriginPattern(origin); err != nil {
			bad("RAMSERVER_ALLOWED_ORIGINS: %v", err)
		}
	}

	for _, n := range []struct {
		name  string
		value int
	}{
		{"RAMSERVER_MAX_CONNECTIONS", c.Server.MaxConnections},
		{"RAMSERVER_MAX_CONNECTIONS_PER_IP", c.Server.MaxConnectionsPerIP},
		{"RAMSERVER_OUT_QUEUE_SIZE", c.Server.OutQueueSize},
		{"RAMSERVER_ADMIN_LOG_LINES", c.Admin.LogLines},
	} {
		if n.value < 1 {
			bad("%s: must be at least 1, got %d", n.name, n.value)
		}
	}

	for _, d := range []struct {
		name  string
		value time.Duration
	}{
		{"RAMSERVER_READ_TIMEOUT", c.Server.ReadTimeout},
		{"RAMSERVER_FIRST_MESSAGE_TIMEOUT", c.Server.FirstMessageTimeout},
		{"RAMSERVER_WRITE_TIMEOUT", c.Server.WriteTimeout},
		{"RAMSERVER_CLOSE_TIMEOUT", c.Server.CloseTimeout},
		{"RAMSERVER_PING_INTERVAL", c.Server.PingInterval},
		{"RAMSERVER_HTTP_READ_HEADER_TIMEOUT", c.Server.ReadHeaderTimeout},
		{"RAMSERVER_SHUTDOWN_TIMEOUT", c.Server.ShutdownTimeout},
		{"RAMSERVER_RECONNECT_GRACE", c.Session.ReconnectGrace},
		{"RAMSERVER_RECOVERY_TIMEOUT", c.Persistence.RecoveryTimeout},
	} {
		if d.value <= 0 {
			bad("%s: must be greater than zero, got %s", d.name, d.value)
		}
	}

	if c.Server.PingInterval >= c.Server.ReadTimeout {
		bad("RAMSERVER_PING_INTERVAL (%s) must be shorter than RAMSERVER_READ_TIMEOUT (%s)",
			c.Server.PingInterval, c.Server.ReadTimeout)
	}
	return errs
}

type loader struct {
	getenv func(string) string
	errs   []error
}

func (l *loader) fail(name, format string, args ...any) {
	l.errs = append(l.errs, fmt.Errorf("%s: %s", name, fmt.Sprintf(format, args...)))
}

func (l *loader) str(name, def string) string {
	if v := strings.TrimSpace(l.getenv(name)); v != "" {
		return v
	}
	return def
}

func (l *loader) integer(name string, def int) int {
	v := l.str(name, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		l.fail(name, "%q is not an integer", v)
		return def
	}
	return n
}

// Accepts Go syntax like "500ms", "15s", "2m"
func (l *loader) duration(name string, def time.Duration) time.Duration {
	v := l.str(name, "")
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		l.fail(name, "%q is not a duration", v)
		return def
	}
	return d
}

func (l *loader) flag(name string) bool {
	v := l.str(name, "")
	return v == "1" || strings.EqualFold(v, "true")
}

// Splits a comma-separated variable, dropping empty items
func (l *loader) list(name string) []string {
	var items []string
	for _, item := range strings.Split(l.str(name, ""), ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func (l *loader) listenAddr(mode DeploymentMode) string {
	port := l.str("PORT", "")
	if mode == ModeCloud {
		if port == "" {
			l.fail("PORT", "required when RAMSERVER_DEPLOYMENT_MODE=cloud")
		}
		return ":" + port
	}
	if addr := l.str("RAMSERVER_ADDR", ""); addr != "" {
		return addr
	}
	if port != "" {
		return ":" + port
	}
	return DefaultAddr
}
