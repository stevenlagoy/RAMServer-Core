package main

import (
	"context"
	"errors"
	"log"
	"net"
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
	"github.com/stevenlagoy/ramserver-core/server/rulesets/ultimatetictactoe"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/tictactoe"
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
	games.Register("gofish", func() game.Game {
		return &gofish.Game{}
	})
	games.Register("ultimate_tictactoe", func() game.Game {
		return &ultimatetictactoe.Game{}
	})
	if os.Getenv("RAMSERVER_STUB_GAME") != "" {
		games.Register("stub", func() game.Game { return &StubGame.StubGame{} })
	}

	// Cloud Run supplies PORT. Use HTTP/WebSocket mode
	if port := os.Getenv("PORT"); port != "" {
		addr := ":" + port

		httpServer := &http.Server{
			Addr:              addr,
			Handler:           server.NewWebSocketHandler(server.DefaultConfig(), games),
	games.Register("tictactoe", func() game.Game {
		return &tictactoe.Game{}
	})
	games.Register("gofish", func() game.Game {
		return &gofish.Game{}
	})

	// Cloud Run supplies PORT. Keep its match records in durable Firestore,
	// never in the ephemeral Cloud Run container filesystem.
	if port := os.Getenv("PORT"); port != "" {
		if os.Getenv("RAMSERVER_PERSISTENCE_BACKEND") != "firestore" {
			log.Fatal("Cloud Run requires RAMSERVER_PERSISTENCE_BACKEND=firestore")
		}
		projectID := os.Getenv("FIRESTORE_PROJECT_ID")
		if projectID == "" {
			projectID = os.Getenv("GOOGLE_CLOUD_PROJECT")
		}
		cloudStore, err := persistence.OpenFirestore(ctx, projectID)
		if err != nil {
			log.Fatalf("Failed to initialize Firestore: %v", err)
		}
		defer cloudStore.Close()

		addr := ":" + port

		hub := server.NewHub()
		cfg := server.DefaultConfig()
		cfg.Hub = hub

		adminHandler, err := startCloudAdmin(hub)
		if err != nil {
			log.Fatalf("Error starting the Cloud Run admin API: %v", err)
		}

		handler := server.NewWebSocketHandler(
			ctx,
			cfg,
			games,
			adminHandler,
			cloudStore,
		)

		httpServer := &http.Server{
			Addr:              addr,
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
		}

		go func() {
			log.Printf("HTTP/WebSocket server listening on %s", addr)

			if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Fatalf("HTTP server failed: %v", err)
			}
		}()

		<-ctx.Done()
		log.Println("Shutdown signal received")

		// The HTTP server does not wait for hijacked WebSocket connections.
		// Finish the session actors (including their terminal match saves)
		// before closing the Firestore client.
		handler.Shutdown()

		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("HTTP shutdown error: %v", err)
		}

		return
	}

	// Local TCP server mode
	addr := os.Getenv("RAMSERVER_ADDR")
	if addr == "" {
		addr = defaultAddr
	}

	dbPath := os.Getenv("RAMSERVER_DB_PATH")
	if dbPath == "" {
		dbPath = "data/ramserver.sqlite"
	}

	sqliteStore, err := persistence.Open(dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize persistence: %v", err)
	}
	defer sqliteStore.Close()

	pendingDir := os.Getenv("RAMSERVER_PENDING_DIR")
	if pendingDir == "" {
		pendingDir = filepath.Join(filepath.Dir(dbPath), "pending")
	}

	store := persistence.NewRecoverableStore(sqliteStore, pendingDir)

	recoveryCtx, cancelRecovery := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	if err := store.RecoverPending(recoveryCtx); err != nil {
		log.Printf("Pending match recovery incomplete: %v", err)
	}
	cancelRecovery()

	log.Printf("SQLite database initialized at %s", dbPath)

	// Create a TCP listener
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal("Error creating listener:", err)
	}
	defer listener.Close()

	if os.Getenv("RAMSERVER_STUB_GAME") != "" {
		games.Register("stub", func() game.Game {
			return &StubGame.StubGame{}
		})
	}

	hub := server.NewHub()
	if err := startAdmin(ctx, hub); err != nil {
		log.Fatal("Error starting the admin API:", err)
	}

	cfg := server.DefaultConfig()
	cfg.Hub = hub

	if err := server.Serve(ctx, listener, cfg, games, store); err != nil {
		log.Fatal(err)
	}
}
