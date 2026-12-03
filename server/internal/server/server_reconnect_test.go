package server

import (
	"bufio"
	"errors"
	"io"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	pb "github.com/stevenlagoy/ramserver-core/server/gen/ramserver/v1"
	"github.com/stevenlagoy/ramserver-core/server/internal/transport"
)

// reconnect opens a connection and resumes playerID, returning the AuthRequest's reply
func reconnect(t *testing.T, addr, playerID, token string) (net.Conn, *bufio.Reader, *pb.ServerMessage) {
	t.Helper()
	conn, r := connectOnly(t, addr)
	sendMessage(t, conn, &pb.ClientMessage{
		Sequence: 2,
		Payload:  &pb.ClientMessage_AuthRequest{AuthRequest: &pb.AuthRequest{PlayerId: playerID, ReconnectToken: token}},
	})
	return conn, r, expectMessage(t, conn, r)
}

// expectConnected checks playerID's connected flag in state
func expectConnected(t *testing.T, state *pb.StateUpdate, playerID string, want bool) {
	t.Helper()
	for _, p := range state.GetPlayers() {
		if p.GetPlayerId() == playerID {
			if p.GetConnected() != want {
				t.Fatalf("%s connected = %v, want %v in %v", playerID, p.GetConnected(), want, state)
			}
			return
		}
	}
	t.Fatalf("%s is not in the roster: %v", playerID, state)
}

// expectClosed checks the server closes conn within a second
func expectClosed(t *testing.T, conn net.Conn, r *bufio.Reader) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(time.Second))
	for {
		_, err := readNonHeartbeatFrame(t, conn, r)
		if err == nil {
			continue // messages queued before the close
		}
		var closeErr *websocket.CloseError
		if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.ECONNRESET) && !errors.As(err, &closeErr) {
			t.Fatalf("expected the server to close the connection, got %v", err)
		}
		return
	}
}

// startPair puts Alice and Bob in a stub session and returns Alice's credentials
func startPair(t *testing.T, addr string) (sessionID, aliceID, aliceToken string, alice net.Conn, bob net.Conn, bobR *bufio.Reader, bobID string) {
	t.Helper()
	alice, aliceR, aliceID, aliceToken := authenticateWithToken(t, addr, "Alice")
	bob, bobR, bobID = authenticate(t, addr, "Bob")
	sessionID = createSession(t, alice, aliceR, 3)
	sendMessage(t, bob, joinRequest(3, "stub", sessionID))
	expectState(t, bob, bobR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
	expectState(t, alice, aliceR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)
	return sessionID, aliceID, aliceToken, alice, bob, bobR, bobID
}

// A dropped player is shown disconnected and keeps their seat
func TestDisconnectKeepsSeat(t *testing.T) {
	forEachTransport(t, testConfig(), testDisconnectKeepsSeat)
}

func testDisconnectKeepsSeat(t *testing.T, addr string) {
	sessionID, aliceID, _, alice, bob, bobR, _ := startPair(t, addr)

	alice.Close()
	state := expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)
	if len(state.GetPlayers()) != 2 {
		t.Fatalf("expected Alice to keep her seat, got %v", state.GetPlayers())
	}
	expectConnected(t, state, aliceID, false)

	// The held seat keeps the session full
	carol, carolR, _ := authenticate(t, addr, "Carol")
	sendMessage(t, carol, listSessionsRequest(3, "stub"))
	sessions := expectMessage(t, carol, carolR).GetListSessionsResponse().GetSessions()
	if len(sessions) != 1 || sessions[0].GetJoinable() {
		t.Fatalf("expected the session listed as not joinable, got %v", sessions)
	}
	sendMessage(t, carol, joinRequest(4, "stub", ""))
	if joined := expectState(t, carol, carolR, 4, pb.SessionStatus_SESSION_STATUS_WAITING); joined.GetSessionId() == sessionID {
		t.Fatalf("matchmaking gave Carol the disconnected player's seat in %q", sessionID)
	}
}

// Resuming in time returns the player to their seat
func TestResumeIntoSession(t *testing.T) {
	forEachTransport(t, testConfig(), testResumeIntoSession)
}

func testResumeIntoSession(t *testing.T, addr string) {
	sessionID, aliceID, aliceToken, alice, bob, bobR, _ := startPair(t, addr)
	alice.Close()
	expectConnected(t, expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING), aliceID, false)

	alice, aliceR, resp := reconnect(t, addr, aliceID, aliceToken)
	auth := resp.GetAuthResponse()
	if auth == nil || resp.GetInReplyTo() != 2 || auth.GetPlayerId() != aliceID || auth.GetSessionId() != sessionID {
		t.Fatalf("expected an AuthResponse resuming %s into %s, got %v", aliceID, sessionID, resp)
	}
	// The current state follows the AuthResponse
	state := expectState(t, alice, aliceR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)
	if state.GetSessionId() != sessionID || state.GetPlayers()[0].GetDisplayName() != "Alice" {
		t.Fatalf("expected the session's state with Alice still named Alice, got %v", state)
	}
	expectConnected(t, state, aliceID, true)
	expectConnected(t, expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING), aliceID, true)

	// She can ready up and leave again
	sendMessage(t, alice, readyRequest(3, sessionID, true))
	expectState(t, alice, aliceR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
	expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)
	sendMessage(t, alice, leaveRequest(4, sessionID))
	if resp := expectMessage(t, alice, aliceR); resp.GetLeaveSessionResponse() == nil {
		t.Fatalf("expected LeaveSessionResponse, got %v", resp)
	}
}

// Resuming needs a known player_id and its matching token
func TestResumeRejectsWrongCredentials(t *testing.T) {
	forEachTransport(t, testConfig(), testResumeRejectsWrongCredentials)
}

func testResumeRejectsWrongCredentials(t *testing.T, addr string) {
	_, _, aliceID, aliceToken := authenticateWithToken(t, addr, "Alice")
	_, _, _, bobToken := authenticateWithToken(t, addr, "Bob")

	for name, creds := range map[string][2]string{
		"wrong token":       {aliceID, "not-the-token"},
		"another's token":   {aliceID, bobToken},
		"unknown player_id": {"no-such-player", aliceToken},
	} {
		t.Run(name, func(t *testing.T) {
			conn, r, resp := reconnect(t, addr, creds[0], creds[1])
			if resp.GetErrorResponse().GetCode() != transport.CodeAuthFailed || resp.GetInReplyTo() != 2 {
				t.Fatalf("expected ERROR_CODE_AUTH_FAILED in reply to 2, got %v", resp)
			}
			// Still unauthenticated
			sendMessage(t, conn, joinRequest(3, "stub", ""))
			expectError(t, conn, r, 3, pb.ErrorCode_ERROR_CODE_INVALID_STATE)
		})
	}
}

// Resuming closes the old connection without marking the player disconnected
func TestResumeClosesOlderConnection(t *testing.T) {
	forEachTransport(t, testConfig(), testResumeClosesOlderConnection)
}

func testResumeClosesOlderConnection(t *testing.T, addr string) {
	sessionID, aliceID, aliceToken, alice, bob, bobR, _ := startPair(t, addr)
	oldR := bufio.NewReader(alice)

	newAlice, newR, resp := reconnect(t, addr, aliceID, aliceToken)
	if resp.GetAuthResponse().GetSessionId() != sessionID {
		t.Fatalf("expected to resume into %s, got %v", sessionID, resp)
	}
	expectConnected(t, expectState(t, newAlice, newR, 0, pb.SessionStatus_SESSION_STATUS_WAITING), aliceID, true)
	expectClosed(t, alice, oldR)

	expectConnected(t, expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING), aliceID, true)
	expectNoMessage(t, bob, bobR) // no "disconnected" update from the old connection closing

	sendMessage(t, newAlice, readyRequest(3, sessionID, true))
	expectState(t, newAlice, newR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
}

// Not resuming in time removes the player and ends the match as a disconnect
func TestUnresumedPlayerIsRemovedAfterGrace(t *testing.T) {
	cfg := testConfig()
	cfg.ReconnectGrace = 100 * time.Millisecond
	forEachTransport(t, cfg, testUnresumedPlayerIsRemovedAfterGrace)
}

func testUnresumedPlayerIsRemovedAfterGrace(t *testing.T, addr string) {
	sessionID, aliceID, aliceToken, alice, bob, bobR, bobID := startPair(t, addr)
	aliceR := bufio.NewReader(alice)
	sendMessage(t, alice, readyRequest(4, sessionID, true))
	expectState(t, alice, aliceR, 4, pb.SessionStatus_SESSION_STATUS_WAITING)
	expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)
	sendMessage(t, bob, readyRequest(4, sessionID, true))
	expectState(t, bob, bobR, 4, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS)

	alice.Close()
	expectConnected(t, expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_IN_PROGRESS), aliceID, false)

	resp := expectMessage(t, bob, bobR) // after the grace period
	result := resp.GetMatchResult()
	if result == nil || result.GetReason() != pb.MatchEndReason_MATCH_END_REASON_DISCONNECT {
		t.Fatalf("expected a MatchResult with MATCH_END_REASON_DISCONNECT, got %v", resp)
	}
	if winners := result.GetWinnerPlayerIds(); len(winners) != 1 || winners[0] != bobID || result.GetDraw() {
		t.Fatalf("expected Bob to win, got %v", result)
	}
	expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING) // the match is over
	if players := expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING).GetPlayers(); len(players) != 1 || players[0].GetPlayerId() != bobID {
		t.Fatalf("expected Alice removed, got %v", players)
	}

	_, _, resp = reconnect(t, addr, aliceID, aliceToken)
	if auth := resp.GetAuthResponse(); auth == nil || auth.GetPlayerId() != aliceID || auth.GetSessionId() != "" {
		t.Fatalf("expected Alice's identity back with no session, got %v", resp)
	}
}

// A session whose only member expires is removed
func TestSessionRemovedWhenLastPlayerDoesNotResume(t *testing.T) {
	cfg := testConfig()
	cfg.ReconnectGrace = 50 * time.Millisecond
	forEachTransport(t, cfg, testSessionRemovedWhenLastPlayerDoesNotResume)
}

func testSessionRemovedWhenLastPlayerDoesNotResume(t *testing.T, addr string) {
	alice, aliceR, _ := authenticate(t, addr, "Alice")
	sessionID := createSession(t, alice, aliceR, 3)
	alice.Close()

	// Listed while her seat is held, gone after
	bob, bobR, _ := authenticate(t, addr, "Bob")
	deadline := time.Now().Add(time.Second)
	for seq := uint64(3); ; seq++ {
		sendMessage(t, bob, listSessionsRequest(seq, "stub"))
		sessions := expectMessage(t, bob, bobR).GetListSessionsResponse().GetSessions()
		if len(sessions) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("session %s was not removed after the grace period: %v", sessionID, sessions)
		}
		time.Sleep(20 * time.Millisecond)
	}
	sendMessage(t, bob, joinRequest(100, "stub", sessionID))
	expectError(t, bob, bobR, 100, pb.ErrorCode_ERROR_CODE_SESSION_NOT_FOUND)
}
