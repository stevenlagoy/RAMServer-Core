package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/stevenlagoy/ramserver-core/server/config"
	"github.com/stevenlagoy/ramserver-core/server/game"
	"github.com/stevenlagoy/ramserver-core/server/internal/persistence"
	"github.com/stevenlagoy/ramserver-core/server/internal/server"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/StubGame"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/chess"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/gofish"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/tictactoe"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/ultimatetictactoe"
)

func main() {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		log.Fatalf("Invalid configuration:\n%v", err)
	}
	logRing = captureLogs(cfg.Admin.LogLines)

	ctx, stop := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT,
		syscall.SIGTERM,
	)
	defer stop()

	games := registerGames(cfg.Games)

	store, closeStore := openStore(ctx, cfg.Persistence)
	defer closeStore()

	hub := server.NewHub()
	serverCfg := server.FromConfig(cfg)
	serverCfg.Hub = hub

	// Cloud serves the admin API on the main port; local uses its own listener
	var adminHandler http.Handler
	if cfg.Deployment.Mode == config.ModeCloud {
		adminHandler, err = startCloudAdmin(cfg.Admin, hub)
		if err != nil {
			log.Fatalf("Error starting Cloud Run admin API: %v", err)
		}
	} else if err := startAdmin(ctx, cfg.Admin, hub); err != nil {
		log.Fatalf("Error starting local admin API: %v", err)
	}

	handler := server.NewWebSocketHandler(ctx, serverCfg, games, adminHandler, store)

	httpServer := &http.Server{
		Addr:              cfg.Deployment.Addr,
		Handler:           handler,
		ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
	}

	go func() {
		log.Printf("HTTP/WebSocket server listening on %s", httpServer.Addr)

		if err := httpServer.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP server failed: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Shutdown signal received")

	// Finish active sessions and persist terminal match state before
	// closing the underlying persistence store.
	handler.Shutdown()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP shutdown error: %v", err)
	}
}

func registerGames(cfg config.Games) *game.Registry {
	games := game.NewRegistry()
	games.Register("chess", func() game.Game { return &chess.Game{} })
	games.Register("tictactoe", func() game.Game { return &tictactoe.Game{} })
	games.Register("gofish", func() game.Game { return &gofish.Game{} })
	games.Register("ultimate_tictactoe", func() game.Game { return &ultimatetictactoe.Game{} })
	if cfg.StubGame {
		games.Register("stub", func() game.Game { return &StubGame.StubGame{} })
	}
	return games
}

// Opens the configured match store and returns it with its close function.
// Any failure here is fatal: the server should not start without its store.
func openStore(ctx context.Context, cfg config.Persistence) (persistence.Store, func()) {
	if cfg.Backend == config.BackendFirestore {
		store, err := persistence.OpenFirestore(ctx, cfg.FirestoreProjectID)
		if err != nil {
			log.Fatalf("Failed to initialize Firestore: %v", err)
		}
		return store, func() { store.Close() }
	}

	sqliteStore, err := persistence.Open(cfg.SQLitePath)
	if err != nil {
		log.Fatalf("Failed to initialize SQLite: %v", err)
	}
	store := persistence.NewRecoverableStore(sqliteStore, cfg.PendingDir)

	recoveryCtx, cancel := context.WithTimeout(ctx, cfg.RecoveryTimeout)
	defer cancel()
	if err := store.RecoverPending(recoveryCtx); err != nil {
		log.Printf("Pending match recovery incomplete: %v", err)
	}

	log.Printf("SQLite database initialized at %s", cfg.SQLitePath)
	return store, func() { store.Close() }
}
