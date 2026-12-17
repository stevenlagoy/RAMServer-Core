package ramserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"

	"github.com/stevenlagoy/ramserver-core/server/config"
	"github.com/stevenlagoy/ramserver-core/server/game"
	"github.com/stevenlagoy/ramserver-core/server/internal/admin"
	"github.com/stevenlagoy/ramserver-core/server/internal/persistence"
	"github.com/stevenlagoy/ramserver-core/server/internal/server"
)

type (
	// Holds operator settings
	Config = config.Config
	// Save finished matches
	Store = persistence.Store
	// Log lines stored in memory for admin API
	LogRing = admin.LogRing
)

// Settings used when no environment variables are set.
func DefaultConfig() Config { return config.Default() }

// Read settings through getenv (normally os.Getenv) and validate them
func LoadConfig(getenv func(string) string) (Config, error) { return config.Load(getenv) }

// Sends the standard logger to stderr and to in-memory ring of the given size.
// This changes the global logger, so call once at startup.
func CaptureLogs(lines int) *LogRing {
	ring := admin.NewLogRing(lines)
	log.SetOutput(io.MultiWriter(os.Stderr, ring))
	return ring
}

// Open the match store chosen by cfg.Backend
func OpenStore(ctx context.Context, cfg config.Persistence) (Store, func(), error) {
	if cfg.Backend == config.BackendFirestore {
		store, err := persistence.OpenFirestore(ctx, cfg.FirestoreProjectID)
		if err != nil {
			return nil, nil, fmt.Errorf("initialize Firestore: %w", err)
		}
		return store, func() { store.Close() }, nil
	}

	sqliteStore, err := persistence.Open(cfg.SQLitePath)
	if err != nil {
		return nil, nil, fmt.Errorf("initialize SQLite: %w", err)
	}
	store := persistence.NewRecoverableStore(sqliteStore, cfg.PendingDir)

	recoveryCtx, cancel := context.WithTimeout(ctx, cfg.RecoveryTimeout)
	defer cancel()
	if err := store.RecoverPending(recoveryCtx); err != nil {
		log.Printf("Pending match recovery incomplete: %v", err)
	}

	log.Printf("SQLite database initialized at %s", cfg.SQLitePath)
	return store, func() { store.Close() }, nil
}

type Options struct {
	Config Config
	Games  *game.Registry // Required
	Store  Store          // Optional; nil disabled persistene
	Logs   *LogRing       // Optional; nil leaves admin logs empty
}

// RAMServer that serves HTTP and WebSocket clients. It implements http.Handler and can be mounted in a larger program
type Server struct {
	cfg          Config
	handler      *server.WebSocketHandler
	adminHandler http.Handler // Local mode only
}

// Build a Server
func New(ctx context.Context, opts Options) (*Server, error) {
	if opts.Games == nil {
		return nil, errors.New("ramserver: Options.Games is required")
	}
	cfg := opts.Config

	hub := server.NewHub()
	serverCfg := server.FromConfig(cfg)
	serverCfg.Hub = hub

	adminHandler, err := newAdminHandler(cfg, hub, opts.Logs)
	if err != nil {
		return nil, err
	}

	s := &Server{cfg: cfg}
	var mounted http.Handler // Cloud server /admin/v1/ on main port
	if cfg.Deployment.Mode == config.ModeCloud {
		mounted = adminHandler
	} else {
		s.adminHandler = adminHandler
	}
	s.handler = server.NewWebSocketHandler(ctx, serverCfg, opts.Games, mounted, opts.Store)
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

// End every session and wait until unfinished matches are saved
func (s *Server) Shutdown() {
	s.handler.Shutdown()
}

// Serve HTTP and WebSocket on cfg.Deployment.Addr until ctx is canelled, then shuts down gracefully.
// In local mode it also starts the admin API on cfg.Admin.Addr when configured.
// It returns an error if a listener cannot start.
func (s *Server) Run(ctx context.Context) error {
	if s.adminHandler != nil {
		ln, err := admin.Listen(s.cfg.Admin.Addr, s.cfg.Admin.AllowNonLoopback)
		if err != nil {
			s.Shutdown()
			return err
		}
		go func() {
			if err := admin.Serve(ctx, ln, s.adminHandler); err != nil {
				log.Printf("admin: API stopped: %v", err)
			}
		}()
	}

	httpServer := &http.Server{
		Addr:              s.cfg.Deployment.Addr,
		Handler:           s,
		ReadHeaderTimeout: s.cfg.Server.ReadHeaderTimeout,
	}
	failed := make(chan error, 1)
	go func() {
		log.Printf("HTTP/WebSocket server listening on %s", httpServer.Addr)
		if err := httpServer.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			failed <- err
		}
	}()

	select {
	case err := <-failed:
		s.Shutdown()
		return fmt.Errorf("HTTP server failed: %w", err)
	case <-ctx.Done():
	}
	log.Println("Shutdown signal received")

	// Finish active sessions and persist terminal match state before the caller closes the store
	s.Shutdown()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.cfg.Server.ShutdownTimeout)
	defer cancel()
	return httpServer.Shutdown(shutdownCtx)
}

// Serve accepts raw TCP connections on l until ctx is cancelled. It speaks the same framed
// protocol as the WebSocket path, minus the WebSocket layer. It does not start the admin API
// or apply the origin policy. Use it for tests and for programs that want no HTTP stack.
func Serve(ctx context.Context, l net.Listener, opts Options) error {
	if opts.Games == nil {
		return errors.New("ramserver: Options.Games is required")
	}
	return server.Serve(ctx, l, server.FromConfig(opts.Config), opts.Games, opts.Store)
}

// newAdminHandler builds the admin API, or returns nil when it is disabled. Cloud mode enables it
// with a token file alone; local mode also needs a listen address.
func newAdminHandler(cfg Config, hub *server.Hub, logs *LogRing) (http.Handler, error) {
	a := cfg.Admin
	cloud := cfg.Deployment.Mode == config.ModeCloud
	switch {
	case cloud && a.TokensFile == "":
		log.Println("Admin API disabled: set RAMSERVER_ADMIN_TOKENS_FILE to enable")
		return nil, nil
	case !cloud && a.Addr == "":
		log.Println("Admin API disabled: set RAMSERVER_ADMIN_ADDR to enable")
		return nil, nil
	case a.TokensFile == "":
		return nil, errors.New("RAMSERVER_ADMIN_TOKENS_FILE is required when RAMSERVER_ADMIN_ADDR is set")
	}

	tokens, err := admin.NewTokenStore(a.TokensFile)
	if err != nil {
		return nil, err
	}
	if logs == nil {
		logs = admin.NewLogRing(a.LogLines)
	}
	if cloud {
		log.Println("Admin API enabled on the main port at /admin/v1/")
	}
	return admin.NewHandler(admin.Options{
		Tokens:  tokens,
		Control: hub,
		Logs:    logs,
		Metrics: hub.Metrics,
	}), nil
}
