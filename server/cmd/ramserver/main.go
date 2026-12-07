package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/stevenlagoy/ramserver-core/server/game"
	"github.com/stevenlagoy/ramserver-core/server/internal/persistence"
	"github.com/stevenlagoy/ramserver-core/server/internal/server"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/StubGame"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/chess"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/gofish"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/tictactoe"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/ultimatetictactoe"
)

const defaultAddr = "127.0.0.1:8080"

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT,
		syscall.SIGTERM,
	)
	defer stop()

	games := game.NewRegistry()
	games.Register("chess", func() game.Game {
		return &chess.Game{}
	})
	games.Register("tictactoe", func() game.Game {
		return &tictactoe.Game{}
	})
	games.Register("gofish", func() game.Game {
		return &gofish.Game{}
	})
	games.Register("ultimate_tictactoe", func() game.Game {
		return &ultimatetictactoe.Game{}
	})

	if os.Getenv("RAMSERVER_STUB_GAME") != "" {
		games.Register("stub", func() game.Game {
			return &StubGame.StubGame{}
		})
	}

	var store persistence.Store
	var closeStore func()

	switch os.Getenv("RAMSERVER_DEPLOYMENT_MODE") {
	case "cloud":
		cloudStore := openCloudStore(ctx)
		store = cloudStore
		closeStore = func() {
			cloudStore.Close()
		}

	case "", "local":
		localStore := openLocalStore(ctx)
		store = localStore
		closeStore = func() {
			localStore.Close()
		}

	default:
		log.Fatalf(
			"Invalid RAMSERVER_DEPLOYMENT_MODE: %q",
			os.Getenv("RAMSERVER_DEPLOYMENT_MODE"),
		)
	}
	defer closeStore()

	hub := server.NewHub()
	cfg := server.DefaultConfig()
	cfg.Hub = hub

	var adminHandler http.Handler

	if os.Getenv("RAMSERVER_DEPLOYMENT_MODE") == "cloud" {
		var err error
		adminHandler, err = startCloudAdmin(hub)
		if err != nil {
			log.Fatalf("Error starting Cloud Run admin API: %v", err)
		}
	} else {
		if err := startAdmin(ctx, hub); err != nil {
			log.Fatalf("Error starting local admin API: %v", err)
		}
	}

	handler := server.NewWebSocketHandler(
		ctx,
		cfg,
		games,
		adminHandler,
		store,
	)

	httpServer := &http.Server{
		Addr:              serverAddress(),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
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

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP shutdown error: %v", err)
	}
}

func serverAddress() string {
	if os.Getenv("RAMSERVER_DEPLOYMENT_MODE") == "cloud" {
		port := os.Getenv("PORT")
		if port == "" {
			log.Fatal("Cloud deployment requires PORT")
		}
		return ":" + port
	}

	if addr := os.Getenv("RAMSERVER_ADDR"); addr != "" {
		return addr
	}

	if port := os.Getenv("PORT"); port != "" {
		return ":" + port
	}

	return defaultAddr
}

func openCloudStore(ctx context.Context) *persistence.FirestoreStore {
	if os.Getenv("RAMSERVER_PERSISTENCE_BACKEND") != "firestore" {
		log.Fatal("Cloud deployment requires RAMSERVER_PERSISTENCE_BACKEND=firestore")
	}

	projectID := os.Getenv("FIRESTORE_PROJECT_ID")
	if projectID == "" {
		projectID = os.Getenv("GOOGLE_CLOUD_PROJECT")
	}

	store, err := persistence.OpenFirestore(ctx, projectID)
	if err != nil {
		log.Fatalf("Failed to initialize Firestore: %v", err)
	}

	return store
}

func openLocalStore(ctx context.Context) *persistence.RecoverableStore {
	dbPath := os.Getenv("RAMSERVER_DB_PATH")
	if dbPath == "" {
		dbPath = "data/ramserver.sqlite"
	}

	sqliteStore, err := persistence.Open(dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize SQLite: %v", err)
	}

	pendingDir := os.Getenv("RAMSERVER_PENDING_DIR")
	if pendingDir == "" {
		pendingDir = filepath.Join(filepath.Dir(dbPath), "pending")
	}

	store := persistence.NewRecoverableStore(sqliteStore, pendingDir)

	recoveryCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if err := store.RecoverPending(recoveryCtx); err != nil {
		log.Printf("Pending match recovery incomplete: %v", err)
	}

	log.Printf("SQLite database initialized at %s", dbPath)

	return store
}
