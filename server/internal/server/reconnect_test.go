package server

import (
	"bufio"
	"errors"
	"io"
	"net"
	"syscall"
	"testing"
	"time"

	pb "github.com/stevenlagoy/ramserver-core/server/gen/ramserver/v1"
	"github.com/stevenlagoy/ramserver-core/server/internal/transport"
)

// reconnect opens a new connection and sends ConnectRequest, then an AuthRequest resuming playerID with
// token, returning the connection and the server's reply to the AuthRequest
func reconnect(t *testing.T, addr, playerID, token string) (net.Conn, *bufio.Reader, *pb.ServerMessage) {
	t.Helper()
	conn, r := connectOnly(t, addr)
	sendMessage(t, conn, &pb.ClientMessage{
		Sequence: 2,
		Payload:  &pb.ClientMessage_AuthRequest{AuthRequest: &pb.AuthRequest{PlayerId: playerID, ReconnectToken: token}},
	})
	return conn, r, expectMessage(t, conn, r)
}

// expectConnected fails unless playerID is in state's roster with connected set to want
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

// expectClosed fails unless the server closes conn within a second
func expectClosed(t *testing.T, conn net.Conn, r *bufio.Reader) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(time.Second))
	for {
		_, err := readNonHeartbeatFrame(t, conn, r)
		if err == nil {
			continue // messages queued before the close
		}
		if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.ECONNRESET) {
			t.Fatalf("expected the server to close the connection, got %v", err)
		}
		return
	}
}

// startPair creates a stub session for a new player Alice, has Bob join it, and reads both join updates.
// Returns Alice's credentials and connections for both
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

// A dropped connection marks the player disconnected for the others, and their seat stays taken
func TestDisconnectKeepsSeat(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	sessionID, aliceID, _, alice, bob, bobR, _ := startPair(t, addr)

	alice.Close()
	state := expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)
	if len(state.GetPlayers()) != 2 {
		t.Fatalf("expected Alice to keep her seat, got %v", state.GetPlayers())
	}
	expectConnected(t, state, aliceID, false)

	// The stub seats two players, so the session is still full: listed as not joinable, and skipped by matchmaking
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

// Resuming within the grace period returns the player to their seat, and they can carry on as before
func TestResumeIntoSession(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
	sessionID, aliceID, aliceToken, alice, bob, bobR, _ := startPair(t, addr)
	alice.Close()
	expectConnected(t, expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING), aliceID, false)

	alice, aliceR, resp := reconnect(t, addr, aliceID, aliceToken)
	auth := resp.GetAuthResponse()
	if auth == nil || resp.GetInReplyTo() != 2 || auth.GetPlayerId() != aliceID || auth.GetSessionId() != sessionID {
		t.Fatalf("expected an AuthResponse resuming %s into %s, got %v", aliceID, sessionID, resp)
	}
	// Right after the AuthResponse, the current state, unsolicited
	state := expectState(t, alice, aliceR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)
	if state.GetSessionId() != sessionID || state.GetPlayers()[0].GetDisplayName() != "Alice" {
		t.Fatalf("expected the session's state with Alice still named Alice, got %v", state)
	}
	expectConnected(t, state, aliceID, true)
	expectConnected(t, expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING), aliceID, true)

	// She's a full member again: she can ready up and leave
	sendMessage(t, alice, readyRequest(3, sessionID, true))
	expectState(t, alice, aliceR, 3, pb.SessionStatus_SESSION_STATUS_WAITING)
	expectState(t, bob, bobR, 0, pb.SessionStatus_SESSION_STATUS_WAITING)
	sendMessage(t, alice, leaveRequest(4, sessionID))
	if resp := expectMessage(t, alice, aliceR); resp.GetLeaveSessionResponse() == nil {
		t.Fatalf("expected LeaveSessionResponse, got %v", resp)
	}
}

// Resuming needs both a known player_id and its own reconnect_token
func TestResumeRejectsWrongCredentials(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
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
			// Still unauthenticated, so session messages are refused
			sendMessage(t, conn, joinRequest(3, "stub", ""))
			expectError(t, conn, r, 3, pb.ErrorCode_ERROR_CODE_INVALID_STATE)
		})
	}
}

// Resuming while the old connection is still open closes the old one: the newest connection wins, and
// the old one closing doesn't mark the player disconnected
func TestResumeClosesOlderConnection(t *testing.T) {
	addr, stopServer := startTestServer(t, testConfig())
	defer stopServer()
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

// A player who doesn't resume in time is removed, and a running match ends with MATCH_END_REASON_DISCONNECT,
// won by the players still there. Resuming afterwards restores the identity but not the seat
func TestUnresumedPlayerIsRemovedAfterGrace(t *testing.T) {
	cfg := testConfig()
	cfg.ReconnectGrace = 100 * time.Millisecond
	addr, stopServer := startTestServer(t, cfg)
	defer stopServer()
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

// When the only member doesn't resume in time, the session is removed
func TestSessionRemovedWhenLastPlayerDoesNotResume(t *testing.T) {
	cfg := testConfig()
	cfg.ReconnectGrace = 50 * time.Millisecond
	addr, stopServer := startTestServer(t, cfg)
	defer stopServer()
	alice, aliceR, _ := authenticate(t, addr, "Alice")
	sessionID := createSession(t, alice, aliceR, 3)
	alice.Close()

	// The session is listed while Alice's seat is held, then disappears once her grace period ends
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
