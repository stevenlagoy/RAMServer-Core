package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/stevenlagoy/ramserver-core/server/game"
	"github.com/stevenlagoy/ramserver-core/server/internal/server"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/StubGame"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/chess"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/gofish"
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

		shutdownCtx, cancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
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

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal("Error creating listener:", err)
	}
	defer listener.Close()

	if err := server.Serve(ctx, listener, server.DefaultConfig(), games); err != nil {
		log.Fatal(err)
	}
}
