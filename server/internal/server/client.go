package server

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/stevenlagoy/ramserver-core/server/game"
	"github.com/stevenlagoy/ramserver-core/server/internal/admin"
	"github.com/stevenlagoy/ramserver-core/server/internal/session"
	"github.com/stevenlagoy/ramserver-core/server/internal/transport"
)

// Internal model of clients held by server
type Client struct {
	connection    net.Conn
	out           chan []byte // buffered: outQueueSize messages. Only writeLoop may call transport.WriteFrame on connection; send messages through this channel instead of writing directly.
	ID            string      // exported: persists across sessions/matches and used in lobby history
	config        ServerConfig
	games         *game.Registry
	sessions      *session.SessionStore
	players       *identities      // shared by all clients for resuming identities
	DisplayName   string           // cosmetic label from AuthRequest; never used as identity
	connected     bool             // true after a successful ConnectRequest
	authenticated bool             // true after a successful AuthRequest; readLoop rejects session messages while false
	session       *session.Session // nil until a JoinSessionRequest succeeds

	// Administration
	connID      string
	connSeq     uint64
	connectedAt time.Time
	msgsIn      atomic.Int64
	kicked      atomic.Bool // set when an administrator closes the connection
	meta        atomic.Pointer[clientMeta]
	metrics     *admin.Metrics
}

// Create a new client from the given connection, match, and server configuration
func NewClient(conn net.Conn, config ServerConfig, games *game.Registry, sessions *session.SessionStore, players *identities) *Client {
	return &Client{
		connection: conn,
		out:        make(chan []byte, config.OutQueueSize),
		ID:         conn.RemoteAddr().String(), // placeholder until handshake assigns real id
		config:     config,
		games:      games,
		sessions:   sessions,
		players:    players,
	}
}

var (
	errNotInSession    = transport.NewError(transport.CodeNotInSession, "not a member of that session")
	errSessionNotFound = transport.NewError(transport.CodeSessionNotFound, "session not found")
)

// Send a message to this client.
// Send does not block flow; clients with full queues are dropped to avoid stalling broadcast
func (c *Client) Send(message []byte) {
	select {
	case c.out <- message:
	default:
		log.Printf("%s: send queue full, dropping client", c.connection.RemoteAddr().String())
		c.connection.Close() // Too slow; drop to avoid stalling broadcast
	}
}

func recoverPanic(where string) {
	if r := recover(); r != nil {
		log.Printf("panic in %s: %v\n%s", where, r, debug.Stack())
	}
}

// Activates this client and begins the read and write loops
func (c *Client) Run(ctx context.Context) {
	defer recoverPanic(("client " + c.connection.RemoteAddr().String())) // Runs last
	defer c.leaveSessionOnExit(ctx)                                      // Runs second-to-last. After admin kick, frees the seat

	connCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait() // Runs third after writeLoop finished
	defer cancel()  // Runs second

	// Closing connection unblocks pending reads and writes
	go func() {
		<-connCtx.Done()
		c.connection.Close()
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		defer recoverPanic("writeLoop " + c.connection.RemoteAddr().String())
		defer cancel() // write failure ends whole client
		c.writeLoop(connCtx)
	}()

	c.readLoop(connCtx)
	c.connectionClosed(ctx) // connCtx is already done here
}

// Holds the player's seat for the grace period, unless a newer connection took over
func (c *Client) connectionClosed(ctx context.Context) {
	if !c.authenticated || !c.players.release(c.ID, c) {
		return
	}
	if c.kicked.Load() || c.session == nil || ctx.Err() != nil {
		return
	}
	if c.session != nil {
		c.session.Disconnect(ctx, c.ID, c, c.config.ReconnectGrace)
	}
}

// Records the client's session so a resumed connection can find it
func (c *Client) setSession(s *session.Session) {
	c.session = s
	c.players.setSession(c.ID, s)
}

func (c *Client) readLoop(ctx context.Context) {
	reader := bufio.NewReader(c.connection)
	receivedFirst := false
	for {
		deadline := c.config.ReadTimeout
		if !receivedFirst {
			deadline = c.config.FirstMessageTimeout
		}
		c.connection.SetReadDeadline(time.Now().Add(deadline))
		frame, err := transport.ReadFrame(reader)
		if err != nil {
			switch {
			case errors.Is(err, io.EOF), errors.Is(err, net.ErrClosed):
				// Normal disconnect or shutdown: no log
			case errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.Errno(10054)):
				// Client disconnected abruptly (happens in test teardowns): no log
			case errors.Is(err, os.ErrDeadlineExceeded):
				log.Printf("%s: read timeout", c.ID)
			default:
				log.Printf("%s: read error: %v", c.ID, err)
			}
			return
		}
		if len(frame) == 0 {
			continue // Heartbeat
		}
		receivedFirst = true
		c.msgsIn.Add(1)

		msg, err := transport.DecodeClientMessage(frame)
		if err != nil {
			c.metrics.Inc(admin.MessagesMalformed)
			c.Send(transport.EncodeError(msg.Sequence, err)) // Sequence is 0 if the envelope did not parse
			continue
		}
		c.metrics.Inc(admin.MessagesReceived)
		if !c.authenticated {
			if msg.Kind == transport.KindAction {
				slog.Warn("action rejected",
					"session_id", msg.SessionID,
					"connection_id", c.ID,
					"sequence", msg.Sequence,
					"error_code", transport.CodeInvalidState.String(),
					"reason", "action before authentication",
				)
			}
			c.handshake(ctx, msg)
			continue
		}
		c.dispatch(ctx, msg)
	}
}

// Handles one pre-authentication message: ConnectRequest, then AuthRequest
func (c *Client) handshake(ctx context.Context, msg transport.ClientMessage) {
	switch {
	case msg.Kind == transport.KindConnect && !c.connected:
		if !transport.CompatibleVersion(msg.ProtocolVersion) {
			c.Send(transport.EncodeError(msg.Sequence, transport.NewError(transport.CodeInvalidProtocolVersion,
				"client protocol %q is incompatible with server protocol %q", msg.ProtocolVersion, transport.ProtocolVersion)))
			c.closeAfterFlush()
			return
		}
		c.connected = true
		c.Send(transport.EncodeConnectResponse(msg.Sequence, c.connection.RemoteAddr().String()))
	case msg.Kind == transport.KindAuth && c.connected:
		if msg.PlayerID != "" || msg.ReconnectToken != "" {
			c.resume(ctx, msg)
			return
		}
		if msg.DisplayName == "" {
			c.Send(transport.EncodeError(msg.Sequence, transport.NewError(transport.CodeInvalidArgument, "display_name is required")))
			return
		}
		c.ID = newRandomID()
		c.DisplayName = msg.DisplayName
		c.authenticated = true
		c.meta.Store(&clientMeta{playerID: c.ID, displayName: c.DisplayName})
		c.metrics.Inc(admin.AuthSucceeded)
		reconnectToken := newRandomID()
		c.players.register(c.ID, reconnectToken, c.DisplayName, c)
		c.Send(transport.EncodeAuthResponse(msg.Sequence, c.ID, reconnectToken, ""))
	default:
		c.Send(transport.EncodeError(msg.Sequence, transport.NewError(transport.CodeInvalidState,
			"%v not valid before authentication completes", msg.Kind)))
	}
}

// Takes back an earlier identity and its seat, if it still has one
func (c *Client) resume(ctx context.Context, msg transport.ClientMessage) {
	displayName, previous, s, ok := c.players.resume(msg.PlayerID, msg.ReconnectToken, c)
	if !ok {
		c.Send(transport.EncodeError(msg.Sequence, transport.NewError(transport.CodeAuthFailed,
			"unknown player_id, or reconnect_token does not match")))
		return
	}
	c.ID = msg.PlayerID
	c.DisplayName = displayName
	c.authenticated = true
	c.meta.Store(&clientMeta{playerID: c.ID, displayName: c.DisplayName})
	c.metrics.Inc(admin.AuthSucceeded)
	if previous != nil {
		previous.connection.Close() // the newest authenticated connection wins
	}
	if s != nil && s.Resume(ctx, c.ID, msg.ReconnectToken, msg.Sequence, c) == nil {
		c.session = s // the session already sent the AuthResponse
		return
	}
	c.setSession(nil) // seat is gone
	c.Send(transport.EncodeAuthResponse(msg.Sequence, c.ID, msg.ReconnectToken, ""))
}

// Gives writeLoop time to send queued replies, then closes the connection
func (c *Client) closeAfterFlush() {
	time.AfterFunc(c.config.CloseTimeout, func() { c.connection.Close() })
}

func (c *Client) writeLoop(ctx context.Context) {
	ping := time.NewTicker(c.config.PingInterval)
	defer ping.Stop()
	for {
		var payload []byte // nil payload = zero-length heartbeat frame
		select {
		case payload = <-c.out:
		case <-ping.C:
		case <-ctx.Done():
			return
		}
		c.connection.SetWriteDeadline(time.Now().Add(c.config.WriteTimeout))
		if err := transport.WriteFrame(c.connection, payload); err != nil {
			if !errors.Is(err, net.ErrClosed) {
				log.Printf("%s: write error: %v", c.ID, err)
			}
			return
		}
	}
}

func (c *Client) dispatch(ctx context.Context, msg transport.ClientMessage) {
	switch msg.Kind {
	case transport.KindJoinSession:
		c.handleJoinSession(ctx, msg)
	case transport.KindLeaveSession:
		if !c.inSession(msg) {
			return
		}
		c.session.Leave(ctx, c.ID)
		c.setSession(nil)
		c.Send(transport.EncodeLeaveSessionResponse(msg.Sequence, msg.SessionID))
	case transport.KindListSessions:
		c.handleListSessions(ctx, msg)
	case transport.KindMatchHistory:
		if !c.inSession(msg) {
			return
		}
		c.Send(transport.EncodeMatchHistoryResponse(msg.Sequence, msg.SessionID, c.session.History(ctx)))
	case transport.KindGenerateJoinToken:
		c.handleGenerateJoinToken(ctx, msg)
	case transport.KindAction:
		if !c.inSession(msg) {
			slog.Warn("action rejected",
				"session_id", msg.SessionID,
				"player_id", c.ID,
				"sequence", msg.Sequence,
				"error_code", transport.CodeNotInSession.String(),
				"reason", "client not bound to requested session",
			)
			return
		}
		action := msg.Action
		action.ActorID = c.ID // Don't trust IDs claimed by frame
		c.session.Submit(
			ctx,
			action,
			msg.SessionID,
			msg.ExpectedStateVersion,
			c,
		)
	case transport.KindSetReady:
		if !c.inSession(msg) {
			return
		}
		c.session.SetReady(ctx, c.ID, msg.Ready, msg.Sequence) // the session replies
	case transport.KindLegalActions:
		if !c.inSession(msg) {
			return
		}
		c.Send(transport.EncodeLegalActionsResponse(msg.Sequence, c.ID, c.session.LegalMoves(ctx, c.ID)))
	case transport.KindConnect, transport.KindAuth:
		c.Send(transport.EncodeError(msg.Sequence,
			transport.NewError(transport.CodeInvalidState, "already authenticated")))
	case transport.KindFormattedState:
		if !c.inSession(msg) {
			return
		}
		c.Send(transport.EncodeFormattedStateUpdate(msg.Sequence, c.session.FormattedViewFor(c.ID)))
	case transport.KindRegisteredGameCatalog:
		c.Send(transport.EncodeRegisteredGameCatalogResponse(msg.Sequence, c.games))
	case transport.KindGameRegistered:
		registration, err := transport.GetGameRegistration(msg.GameID, c.games)
		if err != nil {
			c.Send(transport.EncodeGameRegisteredResponse(msg.Sequence, msg.GameID, registration))
		} else {
			c.Send(transport.EncodeGameRegisteredResponse(msg.Sequence, msg.GameID, nil))
		}
	default:
		c.Send(transport.EncodeError(msg.Sequence, transport.NewError(transport.CodeMalformedMessage, "unknown message kind %v", msg.Kind)))
	}
}

// Reports whether msg names the client's current session, replying ERROR_CODE_NOT_IN_SESSION if it does not
func (c *Client) inSession(msg transport.ClientMessage) bool {
	if c.session != nil && c.session.IsClosed() { // an administrator closed it
		c.session = nil
	}
	if c.session == nil || c.session.ID != msg.SessionID {
		c.Send(transport.EncodeError(msg.Sequence, errNotInSession))
		return false
	}
	return true
}

func (c *Client) handleJoinSession(ctx context.Context, msg transport.ClientMessage) {
	if c.session != nil && c.session.IsClosed() { // an administrator closed it
		c.session = nil
	}
	if c.session != nil {
		c.Send(transport.EncodeError(msg.Sequence, transport.NewError(transport.CodeAlreadyInSession, "already in session %q", c.session.ID)))
		return
	}
	if msg.GameID == "" {
		c.Send(transport.EncodeError(msg.Sequence, transport.NewError(transport.CodeInvalidArgument, "game_id is required")))
		return
	}
	if (msg.CreateNew && msg.SessionID != "") || (msg.PrivateSession && !msg.CreateNew) {
		c.Send(transport.EncodeError(msg.Sequence, transport.NewError(transport.CodeInvalidArgument,
			"create_new cannot be combined with session_id, and private_session requires create_new")))
		return
	}
	if msg.CreateNew {
		c.createAndJoin(ctx, msg)
		return
	}
	// No session_id: join an open session, or create one
	if msg.SessionID == "" {
		// Join an existing open session if available
		for _, s := range c.sessions.List(msg.GameID, true) {
			err := s.Join(ctx, c.ID, c.DisplayName, msg.Sequence, c)
			if err == nil {
				c.setSession(s)
				return
			}
			if !errors.Is(err, session.ErrLobbyFull) && !errors.Is(err, session.ErrAlreadyStarted) && !errors.Is(err, session.ErrSessionClosed) {
				c.Send(transport.EncodeError(msg.Sequence, err)) // e.g. ctx cancelled: don't create a session
				return
			}
		}
		// No open sessions, make a new one
		c.createAndJoin(ctx, msg)
		return
	}
	// Join an existing session
	s, ok := c.sessions.Get(msg.SessionID)
	if !ok || s.GameName != msg.GameID {
		c.Send(transport.EncodeError(msg.Sequence, errSessionNotFound))
		return
	}
	if err := s.Join(ctx, c.ID, c.DisplayName, msg.Sequence, c); err != nil {
		c.Send(transport.EncodeError(msg.Sequence, err))
		return
	}
	c.setSession(s)
}

// Creates a session for msg.GameID and joins as the first member. Sessions are public by default
func (c *Client) createAndJoin(ctx context.Context, msg transport.ClientMessage) {
	g, err := c.games.New(msg.GameID)
	if err != nil {
		c.Send(transport.EncodeError(msg.Sequence, transport.WrapError(transport.CodeUnknownGame, err)))
		return
	}
	s, err := c.sessions.Create(newSessionID(), msg.GameID, g, !msg.PrivateSession)
	if err != nil {
		c.Send(transport.EncodeError(msg.Sequence, err))
		return
	}
	// Joining like any other member replies with creator's StateUpdate
	if err := s.Join(ctx, c.ID, c.DisplayName, msg.Sequence, c); err != nil {
		c.sessions.Remove(s.ID) // never had a member
		c.Send(transport.EncodeError(msg.Sequence, err))
		return
	}
	c.setSession(s)
}

// Replies with public sessions which have a member. If a msg.GameID is given, only sessions for that game
func (c *Client) handleListSessions(ctx context.Context, msg transport.ClientMessage) {
	infos := []transport.SessionInfo{}
	for _, s := range c.sessions.List(msg.GameID, true) {
		info, ok := s.PublicInfo(ctx)
		if !ok {
			return // ctx was cancelled
		}
		if len(info.Players) > 0 {
			infos = append(infos, info)
		}
	}
	slices.SortFunc(infos, func(a, b transport.SessionInfo) int { return strings.Compare(a.SessionID, b.SessionID) })
	c.Send(transport.EncodeListSessionsResponse(msg.Sequence, infos))
}

func (c *Client) handleGenerateJoinToken(ctx context.Context, msg transport.ClientMessage) {
	if !c.inSession(msg) {
		return
	}
	if err := c.session.GenerateJoinToken(ctx, c.ID, msg.Sequence); err != nil {
		c.Send(transport.EncodeError(msg.Sequence, err))
	}
}

func newSessionID() string {
	return "session-" + newRandomID()
}

// Unguessable identifier; also used for reconnect tokens, which must stay secret
func newRandomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("crypto/rand: %v", err))
	}
	return hex.EncodeToString(b[:])
}
