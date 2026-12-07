package server

import (
	"context"
	"log"
	"net/http"

	"github.com/gorilla/websocket"
	"github.com/stevenlagoy/ramserver-core/server/game"
	"github.com/stevenlagoy/ramserver-core/server/internal/persistence"
	"github.com/stevenlagoy/ramserver-core/server/internal/session"
	"github.com/stevenlagoy/ramserver-core/server/internal/transport"
)

// WebSocketHandler owns the sessions created by the HTTP/WebSocket service.
// The caller must call Shutdown before closing its persistence store.
type WebSocketHandler struct {
	handler  http.Handler
	sessions *session.SessionStore
}

func (h *WebSocketHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.handler.ServeHTTP(w, r)
}

func (h *WebSocketHandler) Shutdown() {
	h.sessions.Shutdown()
}

func NewWebSocketHandler(
	ctx context.Context,
	config ServerConfig,
	games *game.Registry,
	adminHandler http.Handler,
	stores ...persistence.Store,
) *WebSocketHandler {
	sessions := session.NewSessionStore(ctx, stores...)
	players := newIdentities()

	hub := config.Hub
	if hub == nil {
		hub = NewHub()
	}
	hub.attach(sessions)
	config.Hub = hub
	upgrader := websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin: func(r *http.Request) bool {
			origin := r.Header.Get("Origin")
			// Allow non-browser clients that don't send an Origin header
			if origin == "" {
				return true
			}
			allowedOrigins := map[string]bool{
				"http://localhost:5173":                               true,
				"http://127.0.0.1:5173":                               true,
				"https://ramserver-capricorn-idhjadsisq-ul.a.run.app": true,
				"https://capricornsandgophers.website":                true,
			}

			return allowedOrigins[origin]
		},
	}
	mux := http.NewServeMux()

	// Health endpoint
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("RAMServer-Core is running"))
	})
	if adminHandler != nil {
		mux.Handle("/v1/", adminHandler)
	}

	// Websocket endpoint
	mux.HandleFunc("/connect", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("Websocket upgrade failed: %v", err)
			return
		}
		defer conn.Close()
		log.Printf("WebSocket client connected: %s", r.RemoteAddr)

		netConn := transport.NewWebSocketNetConn(conn)
		client := NewClient(netConn, config, games, sessions, players)
		remove := hub.add(client)
		defer remove()
		client.Run(r.Context())
		log.Printf("WebSocket client disconnected: %s", r.RemoteAddr)
	})

	return &WebSocketHandler{handler: mux, sessions: sessions}
}
