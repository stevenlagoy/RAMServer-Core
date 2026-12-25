package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/StubGame"

	"github.com/stevenlagoy/ramserver-core/server/game"
	"google.golang.org/protobuf/proto"

	pb "github.com/stevenlagoy/ramserver-core/server/gen/ramserver/v1"
	"github.com/stevenlagoy/ramserver-core/server/internal/admin"
	"github.com/stevenlagoy/ramserver-core/server/internal/transport"
)

func TestWebSocketHandlerMountsAdminAPI(t *testing.T) {
	token := "ramadm_test"
	tokenFile := filepath.Join(t.TempDir(), "admin-tokens")
	if err := os.WriteFile(tokenFile, []byte("alice "+admin.HashToken(token)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tokens, err := admin.NewTokenStore(tokenFile)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	hub := NewHub()
	cfg := DefaultConfig()
	cfg.Hub = hub
	adminHandler := admin.NewHandler(admin.Options{
		Tokens:  tokens,
		Control: hub,
		Logs:    admin.NewLogRing(10),
		Metrics: hub.Metrics,
	})
	handler := NewWebSocketHandler(ctx, cfg, game.NewRegistry(), adminHandler)
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/v1/whoami", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("whoami status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["admin"] != "alice" {
		t.Fatalf("whoami admin = %q, want alice", body["admin"])
	}
}

func testConfig() ServerConfig {
	return ServerConfig{
		MaxConnections:      16,
		ReadTimeout:         200 * time.Millisecond,
		FirstMessageTimeout: 200 * time.Millisecond,
		WriteTimeout:        time.Second,
		CloseTimeout:        time.Second,
		PingInterval:        50 * time.Millisecond,
		OutQueueSize:        8,
		MaxConnectionsOneIP: 8,
		ReconnectGrace:      time.Minute, // expiry tests set their own
	}
}

// dialTestClient connects to addr and fails the test immediately if the dial fails, so call sites don't need their own error handling.
func dialTestClient(t *testing.T, addr string) net.Conn {
	t.Helper()
	if strings.HasPrefix(addr, "ws://") { // same byte stream as TCP, so every helper works
		ws, _, err := websocket.DefaultDialer.Dial(addr, nil)
		if err != nil {
			t.Fatalf("failed to dial %s: %v", addr, err)
		}
		conn := transport.NewWebSocketNetConn(ws)
		t.Cleanup(func() { conn.Close() })
		return conn
	}
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("failed to dial %s: %v", addr, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// readNonHeartbeatFrame reads frames until it gets a non-empty one or the connection's read deadline (set by the caller) expires.
// Heartbeats are zero-length by contract (see transport.ReadFrame), so this skips what a real client's read loop would skip.
func readNonHeartbeatFrame(t *testing.T, conn net.Conn, r *bufio.Reader) ([]byte, error) {
	t.Helper()
	for {
		frame, err := transport.ReadFrame(r)
		if err != nil {
			return nil, err
		}
		if len(frame) > 0 {
			return frame, nil
		}
		// Heartbeat: reply immediately like a regular client
		if err := transport.WriteFrame(conn, nil); err != nil {
			return nil, err
		}
	}
}

func startTestServer(t *testing.T, cfg ServerConfig) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0") // port 0: OS picks a free port, so tests don't collide
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		Serve(ctx, ln, cfg, testGames(), nil)
	}()
	stop := func() {
		cancel()
		_ = ln.Close()
		<-done
	}
	return ln.Addr().String(), stop
}

func testGames() *game.Registry {
	games := game.NewRegistry()
	games.Register("stub", func() game.Game { return &StubGame.StubGame{} })
	games.Register("stub-solo", func() game.Game { return &StubGame.StubGame{MaxNumPlayers: 1} })
	return games
}

// startWebSocketTestServer serves the WebSocket handler and returns its ws:// connect address
func startWebSocketTestServer(t *testing.T, cfg ServerConfig) (string, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	token := "ramadm_test"
	tokenFile := filepath.Join(t.TempDir(), "admin-tokens")
	if err := os.WriteFile(tokenFile, []byte("alice "+admin.HashToken(token)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tokens, err := admin.NewTokenStore(tokenFile)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(cancel)
	hub := NewHub()
	cfg.Hub = hub
	adminHandler := admin.NewHandler(admin.Options{
		Tokens:  tokens,
		Control: hub,
		Logs:    admin.NewLogRing(10),
		Metrics: hub.Metrics,
	})
	srv := httptest.NewServer(NewWebSocketHandler(ctx, cfg, testGames(), adminHandler))
	stop := func() {
		cancel()
		srv.Close()
	}
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/connect", stop
}

// forEachTransport runs fn as a subtest against a fresh server on each transport
func forEachTransport(t *testing.T, cfg ServerConfig, fn func(t *testing.T, addr string)) {
	for name, start := range map[string]func(*testing.T, ServerConfig) (string, func()){
		"tcp":       startTestServer,
		"websocket": startWebSocketTestServer,
	} {
		t.Run(name, func(t *testing.T) {
			addr, stop := start(t, cfg)
			defer stop()
			fn(t, addr)
		})
	}
}

func TestSilentClientTimesOut(t *testing.T) {
	cfg := testConfig()
	addr, stopServer := startTestServer(t, cfg)
	defer stopServer()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err = io.Copy(io.Discard, conn) // Returns once server closes the connection
	if err != nil && !errors.Is(err, io.EOF) {
		t.Fatalf("expected server to close the connection, got %v", err)
	}
}

func TestActionRejectedBeforeHandshake(t *testing.T) {
	cfg := testConfig()
	addr, stopServer := startTestServer(t, cfg)
	conn := dialTestClient(t, addr)
	defer stopServer()

	action, err := proto.Marshal(&pb.ClientMessage{
		Sequence: 1,
		Payload:  &pb.ClientMessage_ActionRequest{ActionRequest: &pb.ActionRequest{SessionId: "s1", EncodedAction: []byte("move")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := transport.WriteFrame(conn, action); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(time.Second))
	frame, err := readNonHeartbeatFrame(t, conn, bufio.NewReader(conn))
	if err != nil {
		t.Fatalf("expected a response frame: %v", err)
	}
	var resp pb.ServerMessage
	if err := proto.Unmarshal(frame, &resp); err != nil {
		t.Fatalf("response is not a ServerMessage: %v", err)
	}
	if resp.GetInReplyTo() != 1 || resp.GetErrorResponse().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_STATE {
		t.Fatalf("expected ERROR_CODE_INVALID_STATE in reply to 1, got %v", &resp)
	}
}

func TestIPLimiterDoesNotLeakEntries(t *testing.T) {
	l := newIPLimiter()
	for i := 0; i < 1000; i++ {
		addr := &net.TCPAddr{IP: net.ParseIP(fmt.Sprintf("10.0.%d.%d", i/256, i%256)), Port: 12345}
		release, ok := l.allow(addr, 4)
		if !ok {
			t.Fatalf("connection %d unexpectedly rejected", i)
		}
		release()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.counts) != 0 {
		t.Fatalf("expected no leftover entries after all releases, got %d", len(l.counts))
	}
}

// sendMessage marshals msg and writes it as one frame
func sendMessage(t *testing.T, conn net.Conn, msg *pb.ClientMessage) {
	t.Helper()
	frame, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := transport.WriteFrame(conn, frame); err != nil {
		t.Fatal(err)
	}
}

// expectMessage reads the next non-heartbeat frame as a ServerMessage, failing after one second
func expectMessage(t *testing.T, conn net.Conn, r *bufio.Reader) *pb.ServerMessage {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(time.Second))
	frame, err := readNonHeartbeatFrame(t, conn, r)
	if err != nil {
		t.Fatalf("expected a response frame: %v", err)
	}
	var msg pb.ServerMessage
	if err := proto.Unmarshal(frame, &msg); err != nil {
		t.Fatalf("response is not a ServerMessage: %v", err)
	}
	return &msg
}

// expectNoMessage fails if a non-heartbeat frame arrives within 100ms
func expectNoMessage(t *testing.T, conn net.Conn, r *bufio.Reader) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	frame, err := readNonHeartbeatFrame(t, conn, r)
	if err == nil {
		var msg pb.ServerMessage
		proto.Unmarshal(frame, &msg)
		t.Fatalf("expected no message, got %v", &msg)
	}
	var netErr net.Error
	if !errors.Is(err, os.ErrDeadlineExceeded) && !(errors.As(err, &netErr) && netErr.Timeout()) {
		t.Fatalf("expected a read timeout, got %v", err)
	}
}

// authenticate dials addr and completes Connect and Auth, returning the connection, its reader, and the issued player_id
func authenticate(t *testing.T, addr, displayName string) (net.Conn, *bufio.Reader, string) {
	t.Helper()
	conn, r, playerID, _ := authenticateWithToken(t, addr, displayName)
	return conn, r, playerID
}

// authenticateWithToken is authenticate, also returning the issued reconnect_token
func authenticateWithToken(t *testing.T, addr, displayName string) (net.Conn, *bufio.Reader, string, string) {
	t.Helper()
	conn := dialTestClient(t, addr)
	r := bufio.NewReader(conn)
	sendMessage(t, conn, &pb.ClientMessage{
		Sequence: 1,
		Payload:  &pb.ClientMessage_ConnectRequest{ConnectRequest: &pb.ConnectRequest{ProtocolVersion: transport.ProtocolVersion}},
	})
	if resp := expectMessage(t, conn, r); resp.GetConnectResponse() == nil {
		t.Fatalf("expected ConnectResponse, got %v", resp)
	}
	sendMessage(t, conn, &pb.ClientMessage{
		Sequence: 2,
		Payload:  &pb.ClientMessage_AuthRequest{AuthRequest: &pb.AuthRequest{DisplayName: displayName}},
	})
	resp := expectMessage(t, conn, r)
	auth := resp.GetAuthResponse()
	if auth == nil || resp.GetInReplyTo() != 2 {
		t.Fatalf("expected AuthResponse in reply to 2, got %v", resp)
	}
	if auth.GetPlayerId() == "" || auth.GetReconnectToken() == "" || auth.GetPlayerId() == auth.GetReconnectToken() {
		t.Fatalf("expected a server-issued player_id and a separate reconnect_token, got %v", auth)
	}
	return conn, r, auth.GetPlayerId(), auth.GetReconnectToken()
}

// connectOnly dials addr and completes ConnectRequest but not AuthRequest
func connectOnly(t *testing.T, addr string) (net.Conn, *bufio.Reader) {
	t.Helper()
	conn := dialTestClient(t, addr)
	r := bufio.NewReader(conn)
	sendMessage(t, conn, connectRequest(1, transport.ProtocolVersion))
	if resp := expectMessage(t, conn, r); resp.GetConnectResponse() == nil {
		t.Fatalf("expected ConnectResponse, got %v", resp)
	}
	return conn, r
}

// expectError reads the next message and fails unless it is an ErrorResponse with code, replying to seq
func expectError(t *testing.T, conn net.Conn, r *bufio.Reader, seq uint64, code pb.ErrorCode) {
	t.Helper()
	resp := expectMessage(t, conn, r)
	if resp.GetInReplyTo() != seq || resp.GetErrorResponse().GetCode() != code {
		t.Fatalf("expected %v in reply to %d, got %v", code, seq, resp)
	}
}

func connectRequest(seq uint64, version string) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload:  &pb.ClientMessage_ConnectRequest{ConnectRequest: &pb.ConnectRequest{ProtocolVersion: version}},
	}
}

func authRequest(seq uint64, displayName string) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload:  &pb.ClientMessage_AuthRequest{AuthRequest: &pb.AuthRequest{DisplayName: displayName}},
	}
}

func joinRequest(seq uint64, gameID, sessionID string) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload:  &pb.ClientMessage_JoinSessionRequest{JoinSessionRequest: &pb.JoinSessionRequest{GameId: gameID, SessionId: sessionID}},
	}
}

func leaveRequest(seq uint64, sessionID string) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload:  &pb.ClientMessage_LeaveSessionRequest{LeaveSessionRequest: &pb.LeaveSessionRequest{SessionId: sessionID}},
	}
}

func generateJoinTokenRequest(seq uint64, sessionID string) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload: &pb.ClientMessage_GenerateJoinTokenRequest{
			GenerateJoinTokenRequest: &pb.GenerateJoinTokenRequest{
				SessionId: sessionID,
			},
		},
	}
}

func formattedStateRequest(seq uint64, sessionID string) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload: &pb.ClientMessage_FormattedStateRequest{FormattedStateRequest: &pb.FormattedStateRequest{
			SessionId: sessionID,
		}},
	}
}

// createSession sends a JoinSessionRequest with no session_id and returns the new session's id
func createSession(t *testing.T, conn net.Conn, r *bufio.Reader, seq uint64) string {
	t.Helper()
	sendMessage(t, conn, joinRequest(seq, "stub", ""))
	resp := expectMessage(t, conn, r)
	if resp.GetStateUpdate() == nil || resp.GetInReplyTo() != seq {
		t.Fatalf("expected StateUpdate in reply to %d, got %v", seq, resp)
	}
	return resp.GetStateUpdate().GetSessionId()
}

func TestCreatorReceivesStateUpdate(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	conn, r, playerID := authenticate(t, addr, "Alice")

	sendMessage(t, conn, &pb.ClientMessage{
		Sequence: 5,
		Payload:  &pb.ClientMessage_JoinSessionRequest{JoinSessionRequest: &pb.JoinSessionRequest{GameId: "stub"}},
	})
	resp := expectMessage(t, conn, r)
	state := resp.GetStateUpdate()
	if state == nil || resp.GetInReplyTo() != 5 {
		t.Fatalf("expected StateUpdate in reply to 5, got %v", resp)
	}
	if state.GetSessionId() == "" || state.GetGameId() != "stub" || state.GetStatus() != pb.SessionStatus_SESSION_STATUS_WAITING {
		t.Fatalf("unexpected session fields: %v", state)
	}
	if players := state.GetPlayers(); len(players) != 1 || players[0].GetPlayerId() != playerID {
		t.Fatalf("expected creator %q as the only player, got %v", playerID, players)
	}
}

func TestJoinerAndCreatorBothReceiveStateUpdate(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, aliceID := authenticate(t, addr, "Alice")
	bob, bobR, bobID := authenticate(t, addr, "Bob")

	sendMessage(t, alice, &pb.ClientMessage{
		Sequence: 3,
		Payload:  &pb.ClientMessage_JoinSessionRequest{JoinSessionRequest: &pb.JoinSessionRequest{GameId: "stub"}},
	})
	sessionID := expectMessage(t, alice, aliceR).GetStateUpdate().GetSessionId()

	sendMessage(t, bob, &pb.ClientMessage{
		Sequence: 9,
		Payload:  &pb.ClientMessage_JoinSessionRequest{JoinSessionRequest: &pb.JoinSessionRequest{GameId: "stub", SessionId: sessionID}},
	})
	bobResp := expectMessage(t, bob, bobR)
	aliceResp := expectMessage(t, alice, aliceR)

	if bobResp.GetInReplyTo() != 9 {
		t.Fatalf("joiner's StateUpdate should reply to 9, got %v", bobResp)
	}
	if aliceResp.GetInReplyTo() != 0 {
		t.Fatalf("creator's copy should be unsolicited, got %v", aliceResp)
	}
	for _, resp := range []*pb.ServerMessage{bobResp, aliceResp} {
		players := resp.GetStateUpdate().GetPlayers()
		if len(players) != 2 || players[0].GetPlayerId() != aliceID || players[1].GetPlayerId() != bobID {
			t.Fatalf("expected players [%s %s] in join order, got %v", aliceID, bobID, players)
		}
		if players[0].GetDisplayName() != "Alice" || players[1].GetDisplayName() != "Bob" {
			t.Fatalf("expected display names [Alice Bob], got %v", players)
		}
	}
}

func TestHandshakeIssuesUniqueIdentities(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	_, _, alice := authenticate(t, addr, "Alice")
	_, _, alsoAlice := authenticate(t, addr, "Alice") // same display name, different identity
	if alice == alsoAlice {
		t.Fatalf("two connections were issued the same player_id %q", alice)
	}
}

func TestIncompatibleVersionDisconnects(t *testing.T) {
	cfg := testConfig()
	cfg.ReadTimeout = 5 * time.Second // long, so only the version check can close the connection
	cfg.FirstMessageTimeout = 5 * time.Second
	cfg.CloseTimeout = 100 * time.Millisecond
	addr, stopServer := startTestServer(t, cfg)
	defer stopServer()
	conn := dialTestClient(t, addr)
	r := bufio.NewReader(conn)

	sendMessage(t, conn, connectRequest(1, "2.0"))
	expectError(t, conn, r, 1, pb.ErrorCode_ERROR_CODE_INVALID_PROTOCOL_VERSION)

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.Copy(io.Discard, r); err != nil {
		t.Fatalf("expected the server to close the connection, got %v", err)
	}
}

func TestMessagesBeforeAuthRejected(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()

	conn := dialTestClient(t, addr)
	r := bufio.NewReader(conn)
	sendMessage(t, conn, authRequest(1, "Alice")) // Auth before Connect
	expectError(t, conn, r, 1, pb.ErrorCode_ERROR_CODE_INVALID_STATE)

	conn, r = connectOnly(t, addr)
	sendMessage(t, conn, joinRequest(2, "stub", "")) // session message before Auth
	expectError(t, conn, r, 2, pb.ErrorCode_ERROR_CODE_INVALID_STATE)
	sendMessage(t, conn, connectRequest(3, transport.ProtocolVersion)) // second Connect
	expectError(t, conn, r, 3, pb.ErrorCode_ERROR_CODE_INVALID_STATE)
}

func TestHandshakeMessagesAfterAuthRejected(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	conn, r, _ := authenticate(t, addr, "Alice")

	sendMessage(t, conn, connectRequest(3, transport.ProtocolVersion))
	expectError(t, conn, r, 3, pb.ErrorCode_ERROR_CODE_INVALID_STATE)
	sendMessage(t, conn, authRequest(4, "Alice"))
	expectError(t, conn, r, 4, pb.ErrorCode_ERROR_CODE_INVALID_STATE)
}

func TestAuthRequiresDisplayName(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	conn, r := connectOnly(t, addr)

	sendMessage(t, conn, authRequest(2, ""))
	expectError(t, conn, r, 2, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT)
}

func TestLeaveSession(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, aliceID := authenticate(t, addr, "Alice")
	bob, bobR, _ := authenticate(t, addr, "Bob")
	sessionID := createSession(t, alice, aliceR, 3)
	sendMessage(t, bob, joinRequest(3, "stub", sessionID))
	expectMessage(t, bob, bobR)     // Bob's join reply
	expectMessage(t, alice, aliceR) // Alice's copy of the join broadcast

	sendMessage(t, bob, leaveRequest(4, sessionID))
	resp := expectMessage(t, bob, bobR)
	if resp.GetInReplyTo() != 4 || resp.GetLeaveSessionResponse().GetSessionId() != sessionID {
		t.Fatalf("expected LeaveSessionResponse for %q in reply to 4, got %v", sessionID, resp)
	}
	players := expectMessage(t, alice, aliceR).GetStateUpdate().GetPlayers()
	if len(players) != 1 || players[0].GetPlayerId() != aliceID {
		t.Fatalf("expected only Alice left in the session, got %v", players)
	}
}

func TestJoinSessionErrors(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, _ := authenticate(t, addr, "Alice")
	sessionID := createSession(t, alice, aliceR, 3)
	bob, bobR, _ := authenticate(t, addr, "Bob")

	tests := []struct {
		name string
		msg  *pb.ClientMessage
		code pb.ErrorCode
	}{
		{"empty game_id", joinRequest(10, "", ""), pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		{"unknown game", joinRequest(11, "nope", ""), pb.ErrorCode_ERROR_CODE_UNKNOWN_GAME},
		{"unknown session", joinRequest(12, "stub", "session-missing"), pb.ErrorCode_ERROR_CODE_SESSION_NOT_FOUND},
		{"session for another game", joinRequest(13, "chess", sessionID), pb.ErrorCode_ERROR_CODE_SESSION_NOT_FOUND},
		{"leave without a session", leaveRequest(14, sessionID), pb.ErrorCode_ERROR_CODE_NOT_IN_SESSION},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sendMessage(t, bob, tt.msg)
			expectError(t, bob, bobR, tt.msg.GetSequence(), tt.code)
		})
	}
}

func TestPlayerCannotJoinTwoSessions(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, _ := authenticate(t, addr, "Alice")
	bob, bobR, _ := authenticate(t, addr, "Bob")
	aliceSession := createSession(t, alice, aliceR, 3)
	sendMessage(t, alice, readyRequest(4, aliceSession, true)) // a started session isn't joinable, so Bob gets his own
	expectState(t, alice, aliceR, 4, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)
	bobSession := createSession(t, bob, bobR, 3)

	sendMessage(t, alice, joinRequest(5, "stub", ""))
	expectError(t, alice, aliceR, 5, pb.ErrorCode_ERROR_CODE_ALREADY_IN_SESSION)
	sendMessage(t, alice, joinRequest(6, "stub", bobSession))
	expectError(t, alice, aliceR, 6, pb.ErrorCode_ERROR_CODE_ALREADY_IN_SESSION)

	sendMessage(t, alice, leaveRequest(7, bobSession)) // a session Alice is not a member of
	expectError(t, alice, aliceR, 7, pb.ErrorCode_ERROR_CODE_NOT_IN_SESSION)
	sendMessage(t, alice, &pb.ClientMessage{
		Sequence: 8,
		Payload:  &pb.ClientMessage_ActionRequest{ActionRequest: &pb.ActionRequest{SessionId: bobSession, EncodedAction: []byte("move")}},
	})
	expectError(t, alice, aliceR, 8, pb.ErrorCode_ERROR_CODE_NOT_IN_SESSION)

	sendMessage(t, alice, leaveRequest(9, aliceSession)) // still a member of her own session
	if resp := expectMessage(t, alice, aliceR); resp.GetLeaveSessionResponse() == nil {
		t.Fatalf("expected Alice to still be in her own session, got %v", resp)
	}
}

func readyRequest(seq uint64, sessionID string, ready bool) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload:  &pb.ClientMessage_SetReadyRequest{SetReadyRequest: &pb.SetReadyRequest{SessionId: sessionID, Ready: ready}},
	}
}

func legalActionsRequest(seq uint64, sessionID string) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload:  &pb.ClientMessage_LegalActionsRequest{LegalActionsRequest: &pb.LegalActionsRequest{SessionId: sessionID}},
	}
}

func actionRequest(seq uint64, sessionID, payload string) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload:  &pb.ClientMessage_ActionRequest{ActionRequest: &pb.ActionRequest{SessionId: sessionID, EncodedAction: []byte(payload)}},
	}
}

// expectState reads the next message and fails unless it is a StateUpdate with status, replying to seq (0 for a broadcast)
func expectState(t *testing.T, conn net.Conn, r *bufio.Reader, seq uint64, status pb.SessionStatus) *pb.StateUpdate {
	t.Helper()
	resp := expectMessage(t, conn, r)
	state := resp.GetStateUpdate()
	if state == nil || resp.GetInReplyTo() != seq || state.GetStatus() != status {
		t.Fatalf("expected %v StateUpdate in reply to %d, got %v", status, seq, resp)
	}
	return state
}

// Plays a whole stub match using only protocol messages: join, ready up, act, and receive the result
func TestStubMatchOverProtocol(t *testing.T) {
	forEachTransport(t, testConfig(), testStubMatchOverProtocol)
}

func testStubMatchOverProtocol(t *testing.T, addr string) {
	alice, aliceR, aliceID := authenticate(t, addr, "Alice")
	bob, bobR, _ := authenticate(t, addr, "Bob")
	sessionID := createSession(t, alice, aliceR, 3)
	sendMessage(t, bob, joinRequest(3, "stub", sessionID))
	expectState(t, bob, bobR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
	expectState(t, alice, aliceR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)

	// Alice readies: her reply is the lobby state, and the match has not started
	sendMessage(t, alice, readyRequest(4, sessionID, true))
	expectState(t, alice, aliceR, 4, pb.SessionStatus_SESSION_STATUS_WAITING)
	expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)

	// Bob readies last, so his reply is the first in-progress state
	sendMessage(t, bob, readyRequest(4, sessionID, true))
	started := expectState(t, bob, bobR, 4, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)
	expectState(t, alice, aliceR, 0, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)
	if started.GetActivePlayerId() != aliceID {
		t.Fatalf("expected Alice to move first, got %q", started.GetActivePlayerId())
	}

	// Only the player to move has legal actions
	sendMessage(t, alice, legalActionsRequest(5, sessionID))
	resp := expectMessage(t, alice, aliceR)
	legal := resp.GetLegalActionsResponse()
	if resp.GetInReplyTo() != 5 || legal.GetPlayerId() != aliceID || len(legal.GetLegalActions()) != 1 || string(legal.GetLegalActions()[0].GetPayload()) != "NoOp" {
		t.Fatalf("expected Alice's NoOp action in reply to 5, got %v", resp)
	}
	sendMessage(t, bob, legalActionsRequest(5, sessionID))
	if resp := expectMessage(t, bob, bobR); resp.GetInReplyTo() != 5 || len(resp.GetLegalActionsResponse().GetLegalActions()) != 0 {
		t.Fatalf("expected no legal actions for Bob in reply to 5, got %v", resp)
	}

	// Readying again once the match is running is rejected
	sendMessage(t, alice, readyRequest(6, sessionID, false))
	expectError(t, alice, aliceR, 6, pb.ErrorCode_ERROR_CODE_INVALID_STATE)

	// The stub match ends after four actions, alternating players
	players := []struct {
		conn net.Conn
		r    *bufio.Reader
	}{{alice, aliceR}, {bob, bobR}}
	for i := range 4 {
		actor, other := players[i%2], players[(i+1)%2]
		seq := uint64(10 + i)
		sendMessage(t, actor.conn, actionRequest(seq, sessionID, "NoOp"))
		expectState(t, actor.conn, actor.r, seq, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)
		expectState(t, other.conn, other.r, 0, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)
	}
	for name, p := range map[string]struct {
		conn net.Conn
		r    *bufio.Reader
	}{"Alice": players[0], "Bob": players[1]} {
		resp := expectMessage(t, p.conn, p.r)
		if resp.GetMatchResult() == nil || resp.GetInReplyTo() != 0 || !resp.GetMatchResult().GetDraw() {
			t.Fatalf("%s: expected an unsolicited drawn MatchResult, got %v", name, resp)
		}
	}
	for _, p := range players {
		expectState(t, p.conn, p.r, 0, pb.SessionStatus_SESSION_STATUS_WAITING)
	}

	// The finished match is in the session's history
	sendMessage(t, alice, matchHistoryRequest(30, sessionID))
	history := expectMessage(t, alice, aliceR)
	matches := history.GetMatchHistoryResponse().GetMatches()
	if history.GetInReplyTo() != 30 || len(matches) != 1 || matches[0].GetTurns() != 4 || !matches[0].GetDraw() {
		t.Fatalf("expected one drawn four-turn match in reply to 30, got %v", history)
	}
}

func TestReadyAndLegalActionsRequireSession(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	conn, r, _ := authenticate(t, addr, "Alice")

	sendMessage(t, conn, readyRequest(3, "session-missing", true))
	expectError(t, conn, r, 3, pb.ErrorCode_ERROR_CODE_NOT_IN_SESSION)
	sendMessage(t, conn, legalActionsRequest(4, "session-missing"))
	expectError(t, conn, r, 4, pb.ErrorCode_ERROR_CODE_NOT_IN_SESSION)

	// Before the match starts there are no legal actions yet
	sessionID := createSession(t, conn, r, 5)
	sendMessage(t, conn, legalActionsRequest(6, sessionID))
	if resp := expectMessage(t, conn, r); resp.GetInReplyTo() != 6 || resp.GetLegalActionsResponse() == nil || len(resp.GetLegalActionsResponse().GetLegalActions()) != 0 {
		t.Fatalf("expected an empty LegalActionsResponse in reply to 6, got %v", resp)
	}
}

func TestJoinWithoutSessionIDJoinsOpenSession(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, aliceID := authenticate(t, addr, "Alice")
	bob, bobR, bobID := authenticate(t, addr, "Bob")

	sendMessage(t, alice, &pb.ClientMessage{
		Sequence: 3,
		Payload:  &pb.ClientMessage_JoinSessionRequest{JoinSessionRequest: &pb.JoinSessionRequest{GameId: "stub"}},
	})
	aliceResp := expectMessage(t, alice, aliceR)
	if aliceResp.GetStateUpdate() == nil || aliceResp.GetInReplyTo() != 3 {
		t.Fatalf("expected StateUpdate in reply to 3, got %v", aliceResp)
	}
	aliceSessionID := aliceResp.GetStateUpdate().GetSessionId()

	sendMessage(t, bob, &pb.ClientMessage{
		Sequence: 4,
		Payload:  &pb.ClientMessage_JoinSessionRequest{JoinSessionRequest: &pb.JoinSessionRequest{GameId: "stub"}},
	})
	bobResp := expectMessage(t, bob, bobR)
	if bobResp.GetStateUpdate() == nil || bobResp.GetInReplyTo() != 4 {
		t.Fatalf("expected StateUpdate in reply to 4, got %v", bobResp)
	}
	bobSessionID := bobResp.GetStateUpdate().GetSessionId()

	if aliceSessionID != bobSessionID {
		t.Fatalf("expected alice and bob sessionID to be the same [ aliceSessionID: %v, bobSessionID: %v ]", aliceSessionID, bobSessionID)
	}

	if players := bobResp.GetStateUpdate().GetPlayers(); len(players) != 2 || players[0].GetPlayerId() != aliceID || players[1].GetPlayerId() != bobID {
		t.Fatalf("expected both players to be in state update to Bob: %v", bobResp)
	}

	resp := expectMessage(t, alice, aliceR)
	state := resp.GetStateUpdate()

	if state == nil || resp.GetInReplyTo() != 0 {
		t.Fatalf("expected StateUpdate in reply to 0, got %v", resp)
	}
	if state.GetSessionId() == "" || state.GetGameId() != "stub" || state.GetStatus() != pb.SessionStatus_SESSION_STATUS_WAITING {
		t.Fatalf("unexpected session fields: %v", state)
	}
	if players := state.GetPlayers(); len(players) != 2 || players[0].GetPlayerId() != aliceID || players[1].GetPlayerId() != bobID {
		t.Fatalf("expected both players to be in state update broadcast: %v", state)
	}
	expectNoMessage(t, bob, bobR) // Bob joined one session, not one plus a new one
}

func TestJoinWithoutSessionIDSkipsStartedSession(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, _ := authenticate(t, addr, "Alice")
	bob, bobR, bobID := authenticate(t, addr, "Bob")
	aliceSession := createSession(t, alice, aliceR, 3)
	sendMessage(t, alice, readyRequest(4, aliceSession, true)) // the stub starts with one ready player
	expectState(t, alice, aliceR, 4, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)

	sendMessage(t, bob, joinRequest(3, "stub", ""))
	state := expectState(t, bob, bobR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
	if state.GetSessionId() == aliceSession {
		t.Fatalf("expected a new session, got the started session %q", aliceSession)
	}
	if players := state.GetPlayers(); len(players) != 1 || players[0].GetPlayerId() != bobID {
		t.Fatalf("expected Bob alone in the new session, got %v", players)
	}
	expectNoMessage(t, alice, aliceR)
}

func TestJoinWithoutSessionIDSkipsFullSession(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, _ := authenticate(t, addr, "Alice")
	bob, bobR, bobID := authenticate(t, addr, "Bob")
	sendMessage(t, alice, joinRequest(3, "stub-solo", "")) // stub-solo fits one player
	aliceSession := expectState(t, alice, aliceR, 3, pb.SessionStatus_SESSION_STATUS_WAITING).GetSessionId()

	sendMessage(t, bob, joinRequest(3, "stub-solo", ""))
	state := expectState(t, bob, bobR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
	if state.GetSessionId() == aliceSession {
		t.Fatalf("expected a new session, got the full session %q", aliceSession)
	}
	if players := state.GetPlayers(); len(players) != 1 || players[0].GetPlayerId() != bobID {
		t.Fatalf("expected Bob alone in the new session, got %v", players)
	}
	expectNoMessage(t, alice, aliceR)
}

func listSessionsRequest(seq uint64, gameID string) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload:  &pb.ClientMessage_ListSessionsRequest{ListSessionsRequest: &pb.ListSessionsRequest{GameId: gameID}},
	}
}

func matchHistoryRequest(seq uint64, sessionID string) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload:  &pb.ClientMessage_MatchHistoryRequest{MatchHistoryRequest: &pb.MatchHistoryRequest{SessionId: sessionID}},
	}
}

func createRequest(seq uint64, gameID string, private bool) *pb.ClientMessage {
	return &pb.ClientMessage{
		Sequence: seq,
		Payload: &pb.ClientMessage_JoinSessionRequest{JoinSessionRequest: &pb.JoinSessionRequest{
			GameId: gameID, CreateNew: true, PrivateSession: private,
		}},
	}
}

func TestListSessions(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, aliceID := authenticate(t, addr, "Alice")
	bob, bobR, _ := authenticate(t, addr, "Bob")

	sendMessage(t, bob, listSessionsRequest(3, ""))
	resp := expectMessage(t, bob, bobR)
	if resp.GetInReplyTo() != 3 || resp.GetListSessionsResponse() == nil || len(resp.GetListSessionsResponse().GetSessions()) != 0 {
		t.Fatalf("expected an empty listing in reply to 3, got %v", resp)
	}

	sessionID := createSession(t, alice, aliceR, 3)
	sendMessage(t, bob, listSessionsRequest(4, "stub"))
	resp = expectMessage(t, bob, bobR)
	sessions := resp.GetListSessionsResponse().GetSessions()
	if resp.GetInReplyTo() != 4 || len(sessions) != 1 {
		t.Fatalf("expected one session in reply to 4, got %v", resp)
	}
	info := sessions[0]
	if info.GetSessionId() != sessionID || info.GetGameId() != "stub" || info.GetStatus() != pb.SessionStatus_SESSION_STATUS_WAITING ||
		!info.GetJoinable() || info.GetOwnerPlayerId() != aliceID {
		t.Fatalf("unexpected session info: %v", info)
	}
	if players := info.GetPlayers(); len(players) != 1 || players[0].GetPlayerId() != aliceID || players[0].GetRole() != "player" || players[0].GetReady() {
		t.Fatalf("expected Alice as the only, unready player, got %v", players)
	}

	sendMessage(t, bob, listSessionsRequest(5, "stub-solo")) // the game filter excludes the stub session
	resp = expectMessage(t, bob, bobR)
	if resp.GetInReplyTo() != 5 || len(resp.GetListSessionsResponse().GetSessions()) != 0 {
		t.Fatalf("expected no stub-solo sessions, got %v", resp)
	}
}

func TestListAndHistoryRequireAuthentication(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	conn, r := connectOnly(t, addr)

	sendMessage(t, conn, listSessionsRequest(2, ""))
	expectError(t, conn, r, 2, pb.ErrorCode_ERROR_CODE_INVALID_STATE)
	sendMessage(t, conn, matchHistoryRequest(3, "s1"))
	expectError(t, conn, r, 3, pb.ErrorCode_ERROR_CODE_INVALID_STATE)
}

func TestCreateNewAlwaysMakesASession(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, _ := authenticate(t, addr, "Alice")
	bob, bobR, bobID := authenticate(t, addr, "Bob")
	aliceSession := createSession(t, alice, aliceR, 3) // open and joinable

	sendMessage(t, bob, createRequest(3, "stub", false))
	state := expectState(t, bob, bobR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
	if state.GetSessionId() == aliceSession {
		t.Fatalf("create_new joined the open session %q", aliceSession)
	}
	if players := state.GetPlayers(); len(players) != 1 || players[0].GetPlayerId() != bobID {
		t.Fatalf("expected Bob alone in the new session, got %v", players)
	}
	expectNoMessage(t, alice, aliceR)
}

func TestCreateNewArgumentErrors(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	conn, r, _ := authenticate(t, addr, "Alice")

	tests := []struct {
		name string
		msg  *pb.ClientMessage
		code pb.ErrorCode
	}{
		{"create_new with a session_id", &pb.ClientMessage{Sequence: 3, Payload: &pb.ClientMessage_JoinSessionRequest{
			JoinSessionRequest: &pb.JoinSessionRequest{GameId: "stub", SessionId: "s1", CreateNew: true}}}, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		{"private_session without create_new", &pb.ClientMessage{Sequence: 4, Payload: &pb.ClientMessage_JoinSessionRequest{
			JoinSessionRequest: &pb.JoinSessionRequest{GameId: "stub", PrivateSession: true}}}, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
		{"create_new for an unknown game", createRequest(5, "nope", false), pb.ErrorCode_ERROR_CODE_UNKNOWN_GAME},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sendMessage(t, conn, tt.msg)
			expectError(t, conn, r, tt.msg.GetSequence(), tt.code)
		})
	}
}

func TestPrivateSessionsAreNotListedOrAutoJoined(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, _ := authenticate(t, addr, "Alice")
	bob, bobR, _ := authenticate(t, addr, "Bob")
	carol, carolR, _ := authenticate(t, addr, "Carol")

	sendMessage(t, alice, createRequest(3, "stub", true))
	privateID := expectState(t, alice, aliceR, 3, pb.SessionStatus_SESSION_STATUS_WAITING).GetSessionId()

	// Bob asks for any open session and is not put into Alice's private one
	sendMessage(t, bob, joinRequest(3, "stub", ""))
	bobSession := expectState(t, bob, bobR, 3, pb.SessionStatus_SESSION_STATUS_WAITING).GetSessionId()
	if bobSession == privateID {
		t.Fatalf("an open join was placed in the private session %q", privateID)
	}

	sendMessage(t, carol, listSessionsRequest(3, ""))
	sessions := expectMessage(t, carol, carolR).GetListSessionsResponse().GetSessions()
	if len(sessions) != 1 || sessions[0].GetSessionId() != bobSession {
		t.Fatalf("expected only Bob's public session in the listing, got %v", sessions)
	}

	// The private session is still joinable by its ID
	sendMessage(t, carol, joinRequest(4, "stub", privateID))
	state := expectState(t, carol, carolR, 4, pb.SessionStatus_SESSION_STATUS_WAITING)
	if state.GetSessionId() != privateID || len(state.GetPlayers()) != 2 {
		t.Fatalf("expected Carol to join the private session, got %v", state)
	}
}

func TestMatchHistoryRequiresMembershipAndStartsEmpty(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, _ := authenticate(t, addr, "Alice")
	bob, bobR, _ := authenticate(t, addr, "Bob")
	sessionID := createSession(t, alice, aliceR, 3)

	sendMessage(t, alice, matchHistoryRequest(4, sessionID))
	resp := expectMessage(t, alice, aliceR)
	history := resp.GetMatchHistoryResponse()
	if resp.GetInReplyTo() != 4 || history == nil || history.GetSessionId() != sessionID || len(history.GetMatches()) != 0 {
		t.Fatalf("expected an empty history for %q in reply to 4, got %v", sessionID, resp)
	}

	sendMessage(t, bob, matchHistoryRequest(3, sessionID)) // Bob is not a member
	expectError(t, bob, bobR, 3, pb.ErrorCode_ERROR_CODE_NOT_IN_SESSION)
}

// A session keeps running after the player who created it disconnects: the others can still act, receive
// the resulting broadcast, and leave. It used to stop with its creator's connection and block their requests
func TestSessionOutlivesItsCreator(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, _ := authenticate(t, addr, "Alice")
	bob, bobR, _ := authenticate(t, addr, "Bob")
	sessionID := createSession(t, alice, aliceR, 3)
	sendMessage(t, bob, joinRequest(3, "stub", sessionID))
	expectState(t, bob, bobR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
	expectState(t, alice, aliceR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)
	sendMessage(t, alice, readyRequest(4, sessionID, true))
	expectState(t, alice, aliceR, 4, pb.SessionStatus_SESSION_STATUS_WAITING)
	expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)
	sendMessage(t, bob, readyRequest(4, sessionID, true))
	expectState(t, bob, bobR, 4, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)
	expectState(t, alice, aliceR, 0, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)
	sendMessage(t, alice, actionRequest(5, sessionID, "NoOp")) // so it is Bob's turn
	expectState(t, alice, aliceR, 5, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)
	expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)

	alice.Close()
	// Bob seeing Alice disconnect means her context was cancelled
	if alice := expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS).GetPlayers()[0]; alice.GetConnected() {
		t.Fatalf("expected Alice to be shown disconnected, got %v", alice)
	}

	sendMessage(t, bob, actionRequest(5, sessionID, "NoOp"))
	expectState(t, bob, bobR, 5, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)
	sendMessage(t, bob, leaveRequest(6, sessionID))
	if resp := expectMessage(t, bob, bobR); resp.GetLeaveSessionResponse() == nil || resp.GetInReplyTo() != 6 {
		t.Fatalf("expected LeaveSessionResponse in reply to 6, got %v", resp)
	}
}

// Once its last member leaves, a session is removed, so a join without session_id creates a new one
func TestEmptySessionIsRemoved(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	alice, aliceR, _ := authenticate(t, addr, "Alice")
	bob, bobR, bobID := authenticate(t, addr, "Bob")
	emptied := createSession(t, alice, aliceR, 3)
	sendMessage(t, alice, leaveRequest(4, emptied))
	if resp := expectMessage(t, alice, aliceR); resp.GetLeaveSessionResponse() == nil {
		t.Fatalf("expected LeaveSessionResponse, got %v", resp)
	}

	sendMessage(t, bob, joinRequest(3, "stub", ""))
	state := expectState(t, bob, bobR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
	if state.GetSessionId() == emptied {
		t.Fatalf("joined the emptied session %q instead of a new one", emptied)
	}
	if players := state.GetPlayers(); len(players) != 1 || players[0].GetPlayerId() != bobID {
		t.Fatalf("expected Bob alone in a new session, got %v", players)
	}
}

func TestGenerateJoinTokenOverProtocol(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()

	alice, aliceR, _ := authenticate(t, addr, "Alice")
	bob, bobR, _ := authenticate(t, addr, "Bob")

	sessionID := createSession(t, alice, aliceR, 3)

	sendMessage(t, bob, joinRequest(3, "stub", sessionID))
	expectState(t, bob, bobR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
	expectState(t, alice, aliceR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)

	sendMessage(t, alice, generateJoinTokenRequest(4, sessionID))

	aliceState := expectState(
		t, alice, aliceR, 4, pb.SessionStatus_SESSION_STATUS_WAITING,
	)
	bobState := expectState(
		t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING,
	)

	token := aliceState.GetSessionJoinToken()
	if token == "" {
		t.Fatal("expected a generated join token")
	}
	if bobState.GetSessionJoinToken() != token {
		t.Fatalf("Bob received token %q, want %q",
			bobState.GetSessionJoinToken(), token)
	}
}

func TestGenerateJoinTokenRequiresOwnerOverProtocol(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()

	alice, aliceR, _ := authenticate(t, addr, "Alice")
	bob, bobR, _ := authenticate(t, addr, "Bob")

	sessionID := createSession(t, alice, aliceR, 3)

	sendMessage(t, bob, joinRequest(3, "stub", sessionID))
	expectState(t, bob, bobR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
	expectState(t, alice, aliceR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)

	sendMessage(t, bob, generateJoinTokenRequest(4, sessionID))
	expectError(t, bob, bobR, 4, pb.ErrorCode_ERROR_CODE_ILLEGAL_ACTION)

	expectNoMessage(t, alice, aliceR)
}

func TestGenerateJoinTokenRequiresSessionOverProtocol(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()

	alice, aliceR, _ := authenticate(t, addr, "Alice")

	sendMessage(t, alice, generateJoinTokenRequest(3, "session-missing"))
	expectError(t, alice, aliceR, 3, pb.ErrorCode_ERROR_CODE_NOT_IN_SESSION)
}

func TestFormattedStateRequestOverProtocol(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()

	alice, aliceR, _ := authenticate(t, addr, "Alice")
	sessionID := createSession(t, alice, aliceR, 3)

	seq := uint64(4)
	sendMessage(t, alice, formattedStateRequest(seq, sessionID))
	resp := expectMessage(t, alice, aliceR)
	if resp.GetFormattedStateUpdate() == nil || resp.InReplyTo != seq {
		t.Fatalf("expected FormattedStateUpdate in reply to %d, got %v", seq, resp)
	}
}

func TestWebSocketOriginPolicy(t *testing.T) {
	cfg := testConfig()
	cfg.AllowedOrigins = []string{"https://*.games.example"}
	addr, stop := startWebSocketTestServer(t, cfg)
	defer stop()

	tests := []struct {
		origin  string
		allowed bool
	}{
		{"", true},
		{"http://localhost:5173", true},
		{"http://localhost:9999", true},
		{"https://play.games.example", true},
		{"https://evil.example", false},
		{"http://play.games.example", false},
	}
	for _, tt := range tests {
		header := http.Header{}
		if tt.origin != "" {
			header.Set("Origin", tt.origin)
		}
		conn, resp, err := websocket.DefaultDialer.Dial(addr, header)
		if tt.allowed {
			if err != nil {
				t.Errorf("origin %q was refused: %v", tt.origin, err)
				continue
			}
			conn.Close()
			continue
		}
		if err == nil {
			conn.Close()
			t.Errorf("origin %q was accepted", tt.origin)
			continue
		}
		if resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Errorf("origin %q: response = %v, err = %v; want HTTP 403", tt.origin, resp, err)
		}
	}
}

func TestWebSocketRefusesConnectionsOverTheLimit(t *testing.T) {
	cfg := testConfig()
	cfg.MaxConnections = 1
	cfg.ReadTimeout = 5 * time.Second // the held connection must outlive the test
	cfg.FirstMessageTimeout = 5 * time.Second
	addr, stop := startWebSocketTestServer(t, cfg)
	defer stop()

	first, _, err := websocket.DefaultDialer.Dial(addr, nil)
	if err != nil {
		t.Fatal(err)
	}

	_, resp, err := websocket.DefaultDialer.Dial(addr, nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("second connection: response = %v, err = %v; want HTTP 503", resp, err)
	}

	first.Close()
	waitFor(t, "the connection slot to be released", func() bool {
		conn, _, err := websocket.DefaultDialer.Dial(addr, nil)
		if err != nil {
			return false
		}
		conn.Close()
		return true
	})
}
