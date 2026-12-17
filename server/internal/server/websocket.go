package server

import (
	"context"
	"log"
	"net/http"

	"github.com/gorilla/websocket"
	"github.com/stevenlagoy/ramserver-core/server/game"
	"github.com/stevenlagoy/ramserver-core/server/internal/admin"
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

	// Connection cap, answer with 503 if above cap
	// No per-IP limit on this path since peer addresses are hidden by Google Cloud frontend
	slots := make(chan struct{}, config.MaxConnections)

	upgrader := websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin:     newOriginPolicy(config.AllowedOrigins).allows,
	}
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("RAMServer-Core is running"))
	})

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	if adminHandler != nil {
		mux.Handle("/admin/v1/", adminHandler)
	}

	// Websocket endpoint
	mux.HandleFunc("/connect", func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			hub.Metrics.Inc(admin.ConnectionsRejectedFull)
			http.Error(w, "server full", http.StatusServiceUnavailable)
			return
		}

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
