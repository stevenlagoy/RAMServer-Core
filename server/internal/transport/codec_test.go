package transport

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/stevenlagoy/ramserver-core/server/rulesets/StubGame"
	"google.golang.org/protobuf/proto"

	"github.com/stevenlagoy/ramserver-core/server/game"
	pb "github.com/stevenlagoy/ramserver-core/server/gen/ramserver/v1"
)

func decodeServerMessage(t *testing.T, frame []byte) *pb.ServerMessage {
	t.Helper()
	var msg pb.ServerMessage
	if err := proto.Unmarshal(frame, &msg); err != nil {
		t.Fatalf("frame is not a ServerMessage: %v", err)
	}
	return &msg
}

func TestEncodersNeverProduceEmptyFrame(t *testing.T) {
	frames := map[string][]byte{
		"EncodeError":                EncodeError(0, errors.New("bad move")),
		"EncodeStateUpdate":          EncodeStateUpdate(0, StateUpdate{}),
		"EncodeMatchResult":          EncodeMatchResult(MatchResult{}),
		"EncodeLeaveSessionResponse": EncodeLeaveSessionResponse(0, ""),
	}
	for name, got := range frames {
		if len(got) == 0 {
			t.Errorf("%s returned an empty frame, which readers treat as a heartbeat", name)
		}
	}
}

func TestDecodeClientMessage(t *testing.T) {
	frame, err := proto.Marshal(&pb.ClientMessage{
		Sequence: 7,
		Payload: &pb.ClientMessage_ActionRequest{ActionRequest: &pb.ActionRequest{
			SessionId:            "s1",
			EncodedAction:        []byte("e2e4"),
			ExpectedStateVersion: 3,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := DecodeClientMessage(frame)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Kind != KindAction || msg.Sequence != 7 || msg.SessionID != "s1" || msg.ExpectedStateVersion != 3 {
		t.Fatalf("unexpected decode: %+v", msg)
	}
	if msg.Action.ID != 7 || msg.Action.ActorID != "" || !bytes.Equal(msg.Action.Payload, []byte("e2e4")) {
		t.Fatalf("unexpected action: %+v", msg.Action)
	}
}

func TestDecodeClientMessageMalformed(t *testing.T) {
	assertMalformed := func(t *testing.T, err error) {
		t.Helper()
		var perr *ProtocolError
		if !errors.As(err, &perr) || perr.Code != CodeMalformedMessage {
			t.Fatalf("expected CodeMalformedMessage, got %v", err)
		}
	}

	_, err := DecodeClientMessage([]byte("move")) // truncated fixed32 field
	assertMalformed(t, err)

	frame, _ := proto.Marshal(&pb.ClientMessage{Sequence: 9}) // no payload
	msg, err := DecodeClientMessage(frame)
	assertMalformed(t, err)
	if msg.Sequence != 9 {
		t.Fatalf("expected sequence to survive a missing payload, got %d", msg.Sequence)
	}
}

func TestEncodeErrorUsesProtocolCode(t *testing.T) {
	perr := NewError(CodeOutOfTurn, "wait your turn")
	perr.SessionID = "s1"
	resp := decodeServerMessage(t, EncodeError(4, perr))
	if resp.GetInReplyTo() != 4 {
		t.Fatalf("in_reply_to = %d, want 4", resp.GetInReplyTo())
	}
	e := resp.GetErrorResponse()
	if e.GetCode() != CodeOutOfTurn || e.GetMessage() != "wait your turn" || e.GetSessionId() != "s1" {
		t.Fatalf("unexpected error response: %v", e)
	}

	plain := decodeServerMessage(t, EncodeError(0, errors.New("boom"))).GetErrorResponse()
	if plain.GetCode() != CodeInternal {
		t.Fatalf("plain error code = %v, want CodeInternal", plain.GetCode())
	}
}

func TestEncodeFallsBackOnInvalidUTF8(t *testing.T) {
	resp := decodeServerMessage(t, EncodeStateUpdate(5, StateUpdate{SessionID: "\xff"}))
	if resp.GetInReplyTo() != 5 || resp.GetErrorResponse().GetCode() != CodeInternal {
		t.Fatalf("expected internal error reply to 5, got %v", resp)
	}
}

func TestCompatibleVersion(t *testing.T) {
	for v, want := range map[string]bool{"1.0": true, "1.7": true, "2.0": false, "1": false, "": false} {
		if got := CompatibleVersion(v); got != want {
			t.Errorf("CompatibleVersion(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestDecodeJoinSessionRequest(t *testing.T) {
	frame, err := proto.Marshal(&pb.ClientMessage{
		Sequence: 2,
		Payload: &pb.ClientMessage_JoinSessionRequest{JoinSessionRequest: &pb.JoinSessionRequest{
			GameId:    "chess",
			SessionId: "s1",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := DecodeClientMessage(frame)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Kind != KindJoinSession || msg.GameID != "chess" || msg.SessionID != "s1" {
		t.Fatalf("unexpected decode: %+v", msg)
	}
}

func TestEncodeStateUpdate(t *testing.T) {
	frame := EncodeStateUpdate(3, StateUpdate{
		SessionID: "s1",
		GameID:    "chess",
		Status:    StatusInProgress,
		Players: []SessionPlayer{
			{PlayerID: "p1", DisplayName: "Alice", Connected: true},
			{PlayerID: "p2", DisplayName: "Bob"},
		},
		StateVersion:   7,
		EncodedView:    []byte("board"),
		ActivePlayerID: "p1",
		PlayerOrder:    []string{"p1"},
	})
	resp := decodeServerMessage(t, frame)
	state := resp.GetStateUpdate()
	if resp.GetInReplyTo() != 3 || state.GetSessionId() != "s1" || state.GetGameId() != "chess" ||
		state.GetStatus() != StatusInProgress || state.GetStateVersion() != 7 || !bytes.Equal(state.GetEncodedView(), []byte("board")) ||
		state.GetActivePlayerId() != "p1" || !slices.Equal(state.GetPlayerOrder(), []string{"p1"}) {
		t.Fatalf("unexpected state update: %v", resp)
	}
	players := state.GetPlayers()
	if len(players) != 2 {
		t.Fatalf("expected 2 players, got %v", players)
	}
	if p := players[0]; p.GetPlayerId() != "p1" || p.GetDisplayName() != "Alice" || !p.GetConnected() {
		t.Fatalf("unexpected first player: %v", p)
	}
	if p := players[1]; p.GetPlayerId() != "p2" || p.GetDisplayName() != "Bob" || p.GetConnected() {
		t.Fatalf("unexpected second player: %v", p)
	}
}

// encodeAndDecode marshals msg as a client would and decodes it with DecodeClientMessage
func encodeAndDecode(t *testing.T, msg *pb.ClientMessage) ClientMessage {
	t.Helper()
	frame, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeClientMessage(frame)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestDecodeConnectRequest(t *testing.T) {
	msg := encodeAndDecode(t, &pb.ClientMessage{
		Sequence: 1,
		Payload: &pb.ClientMessage_ConnectRequest{ConnectRequest: &pb.ConnectRequest{
			ProtocolVersion: "1.0",
			ClientName:      "ramserver-java-client",
		}},
	})
	if msg.Kind != KindConnect || msg.Sequence != 1 || msg.ProtocolVersion != "1.0" || msg.ClientName != "ramserver-java-client" {
		t.Fatalf("unexpected decode: %+v", msg)
	}
}

func TestDecodeAuthRequest(t *testing.T) {
	msg := encodeAndDecode(t, &pb.ClientMessage{
		Sequence: 2,
		Payload: &pb.ClientMessage_AuthRequest{AuthRequest: &pb.AuthRequest{
			DisplayName:    "Alice",
			PlayerId:       "p1",
			ReconnectToken: "secret",
		}},
	})
	if msg.Kind != KindAuth || msg.Sequence != 2 || msg.DisplayName != "Alice" || msg.PlayerID != "p1" || msg.ReconnectToken != "secret" {
		t.Fatalf("unexpected decode: %+v", msg)
	}
}

func TestDecodeLeaveSessionRequest(t *testing.T) {
	msg := encodeAndDecode(t, &pb.ClientMessage{
		Sequence: 4,
		Payload:  &pb.ClientMessage_LeaveSessionRequest{LeaveSessionRequest: &pb.LeaveSessionRequest{SessionId: "s1"}},
	})
	if msg.Kind != KindLeaveSession || msg.Sequence != 4 || msg.SessionID != "s1" {
		t.Fatalf("unexpected decode: %+v", msg)
	}
}

func TestEncodeConnectResponse(t *testing.T) {
	resp := decodeServerMessage(t, EncodeConnectResponse(1, "127.0.0.1:5000"))
	if resp.GetInReplyTo() != 1 {
		t.Fatalf("in_reply_to = %d, want 1", resp.GetInReplyTo())
	}
	c := resp.GetConnectResponse()
	if c.GetConnectionId() != "127.0.0.1:5000" || c.GetServerProtocolVersion() != ProtocolVersion {
		t.Fatalf("unexpected connect response: %v", c)
	}
}

func TestEncodeAuthResponse(t *testing.T) {
	resp := decodeServerMessage(t, EncodeAuthResponse(2, "p1", "secret", "s1"))
	if resp.GetInReplyTo() != 2 {
		t.Fatalf("in_reply_to = %d, want 2", resp.GetInReplyTo())
	}
	a := resp.GetAuthResponse()
	if a.GetPlayerId() != "p1" || a.GetReconnectToken() != "secret" || a.GetSessionId() != "s1" {
		t.Fatalf("unexpected auth response: %v", a)
	}
}

func TestEncodeLeaveSessionResponse(t *testing.T) {
	resp := decodeServerMessage(t, EncodeLeaveSessionResponse(4, "s1"))
	if resp.GetInReplyTo() != 4 || resp.GetLeaveSessionResponse().GetSessionId() != "s1" {
		t.Fatalf("unexpected leave response: %v", resp)
	}
}

func TestEncodeMatchResult(t *testing.T) {
	resp := decodeServerMessage(t, EncodeMatchResult(MatchResult{
		SessionID:       "s1",
		WinnerPlayerIDs: []string{"p1"},
		Summaries: []PlayerActionSummary{
			{PlayerID: "p1", ActionsAccepted: 5, ActionsRejected: 1},
			{PlayerID: "p2", ActionsAccepted: 4},
		},
		Reason:     EndForfeit,
		RandomSeed: 918273,
	}))
	if resp.GetInReplyTo() != 0 {
		t.Fatalf("MatchResult must be unsolicited, got in_reply_to %d", resp.GetInReplyTo())
	}
	m := resp.GetMatchResult()
	if m.GetSessionId() != "s1" || !slices.Equal(m.GetWinnerPlayerIds(), []string{"p1"}) || m.GetDraw() || m.GetReason() != EndForfeit {
		t.Fatalf("unexpected match result: %v", m)
	}
	if m.GetRandomSeed() != 918273 {
		t.Fatalf("random_seed = %d, want 918273", m.GetRandomSeed())
	}
	sums := m.GetSummaries()
	if len(sums) != 2 {
		t.Fatalf("expected 2 summaries, got %v", sums)
	}
	if s := sums[0]; s.GetPlayerId() != "p1" || s.GetActionsAccepted() != 5 || s.GetActionsRejected() != 1 {
		t.Fatalf("unexpected first summary: %v", s)
	}
	if s := sums[1]; s.GetPlayerId() != "p2" || s.GetActionsAccepted() != 4 || s.GetActionsRejected() != 0 {
		t.Fatalf("unexpected second summary: %v", s)
	}

	draw := decodeServerMessage(t, EncodeMatchResult(MatchResult{SessionID: "s1", Draw: true, Reason: EndCompleted})).GetMatchResult()
	if !draw.GetDraw() || len(draw.GetWinnerPlayerIds()) != 0 || draw.GetReason() != EndCompleted {
		t.Fatalf("unexpected draw result: %v", draw)
	}
}

func TestDecodeCreateSessionFields(t *testing.T) {
	msg := encodeAndDecode(t, &pb.ClientMessage{
		Sequence: 2,
		Payload: &pb.ClientMessage_JoinSessionRequest{JoinSessionRequest: &pb.JoinSessionRequest{
			GameId: "chess", CreateNew: true, PrivateSession: true,
		}},
	})
	if msg.Kind != KindJoinSession || msg.GameID != "chess" || msg.SessionID != "" || !msg.CreateNew || !msg.PrivateSession {
		t.Fatalf("unexpected decode: %+v", msg)
	}
}

func TestDecodeSetReadyRequest(t *testing.T) {
	msg := encodeAndDecode(t, &pb.ClientMessage{
		Sequence: 5,
		Payload:  &pb.ClientMessage_SetReadyRequest{SetReadyRequest: &pb.SetReadyRequest{SessionId: "s1", Ready: true}},
	})
	if msg.Kind != KindSetReady || msg.Sequence != 5 || msg.SessionID != "s1" || !msg.Ready {
		t.Fatalf("unexpected decode: %+v", msg)
	}
}

func TestDecodeListSessionsRequest(t *testing.T) {
	msg := encodeAndDecode(t, &pb.ClientMessage{
		Sequence: 9,
		Payload:  &pb.ClientMessage_ListSessionsRequest{ListSessionsRequest: &pb.ListSessionsRequest{GameId: "chess"}},
	})
	if msg.Kind != KindListSessions || msg.Sequence != 9 || msg.GameID != "chess" {
		t.Fatalf("unexpected decode: %+v", msg)
	}
}

func TestDecodeLegalActionsRequest(t *testing.T) {
	msg := encodeAndDecode(t, &pb.ClientMessage{
		Sequence: 6,
		Payload:  &pb.ClientMessage_LegalActionsRequest{LegalActionsRequest: &pb.LegalActionsRequest{SessionId: "s1"}},
	})
	if msg.Kind != KindLegalActions || msg.Sequence != 6 || msg.SessionID != "s1" {
		t.Fatalf("unexpected decode: %+v", msg)
	}
}

func TestDecodeMatchHistoryRequest(t *testing.T) {
	msg := encodeAndDecode(t, &pb.ClientMessage{
		Sequence: 10,
		Payload:  &pb.ClientMessage_MatchHistoryRequest{MatchHistoryRequest: &pb.MatchHistoryRequest{SessionId: "s1"}},
	})
	if msg.Kind != KindMatchHistory || msg.Sequence != 10 || msg.SessionID != "s1" {
		t.Fatalf("unexpected decode: %+v", msg)
	}
}

func TestEncodeStateUpdateLobbyFields(t *testing.T) {
	state := decodeServerMessage(t, EncodeStateUpdate(0, StateUpdate{
		SessionID: "s1",
		Players: []SessionPlayer{
			{PlayerID: "p1", DisplayName: "Alice", Connected: true, Ready: true, Role: "player"},
			{PlayerID: "p2", DisplayName: "Bob", Role: "spectator"},
		},
		OwnerPlayerID: "p1",
		Annotations:   map[string]string{"check": "white", "checkers": "b4,d3"},
	})).GetStateUpdate()
	if state.GetOwnerPlayerId() != "p1" || state.GetAnnotations()["check"] != "white" || state.GetAnnotations()["checkers"] != "b4,d3" {
		t.Fatalf("unexpected owner or annotations: %v", state)
	}
	players := state.GetPlayers()
	if len(players) != 2 || !players[0].GetReady() || players[0].GetRole() != "player" || players[1].GetReady() || players[1].GetRole() != "spectator" {
		t.Fatalf("unexpected roster: %v", players)
	}
}

func TestEncodeMatchResultTerminationReasonAndTurns(t *testing.T) {
	m := decodeServerMessage(t, EncodeMatchResult(MatchResult{
		SessionID: "s1", WinnerPlayerIDs: []string{"p1"}, Reason: EndCompleted, TerminationReason: "RESIGNATION", Turns: 31,
	})).GetMatchResult()
	if m.GetTerminationReason() != "RESIGNATION" || m.GetTurns() != 31 {
		t.Fatalf("unexpected match result: %v", m)
	}
}

func TestEncodeListSessionsResponse(t *testing.T) {
	resp := decodeServerMessage(t, EncodeListSessionsResponse(8, []SessionInfo{{
		SessionID:     "s1",
		GameID:        "chess",
		Status:        StatusWaiting,
		Players:       []SessionPlayer{{PlayerID: "p1", DisplayName: "Alice", Connected: true, Role: "player"}},
		OwnerPlayerID: "p1",
		Joinable:      true,
	}}))
	if resp.GetInReplyTo() != 8 {
		t.Fatalf("in_reply_to = %d, want 8", resp.GetInReplyTo())
	}
	sessions := resp.GetListSessionsResponse().GetSessions()
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %v", sessions)
	}
	if s := sessions[0]; s.GetSessionId() != "s1" || s.GetGameId() != "chess" || s.GetStatus() != StatusWaiting ||
		s.GetOwnerPlayerId() != "p1" || !s.GetJoinable() || len(s.GetPlayers()) != 1 || s.GetPlayers()[0].GetRole() != "player" {
		t.Fatalf("unexpected session info: %v", s)
	}
}

func TestEncodeMatchHistoryResponse(t *testing.T) {
	resp := decodeServerMessage(t, EncodeMatchHistoryResponse(11, "s1", []MatchResult{
		{SessionID: "s1", WinnerPlayerIDs: []string{"p1"}, Reason: EndCompleted, TerminationReason: "CHECKMATE", Turns: 40},
		{SessionID: "s1", Draw: true, Reason: EndCompleted, TerminationReason: "STALEMATE", Turns: 70},
	}))
	history := resp.GetMatchHistoryResponse()
	if resp.GetInReplyTo() != 11 || history.GetSessionId() != "s1" || len(history.GetMatches()) != 2 {
		t.Fatalf("unexpected history response: %v", resp)
	}
	if m := history.GetMatches()[1]; !m.GetDraw() || m.GetTerminationReason() != "STALEMATE" || m.GetTurns() != 70 {
		t.Fatalf("unexpected second match: %v", m)
	}
}

func TestEncodeLegalActionsResponse(t *testing.T) {
	resp := decodeServerMessage(t, EncodeLegalActionsResponse(6, "p1", []game.ActionSpec{
		{Payload: []byte("e2e4"), Description: "pawn to e4"},
		{Payload: []byte("g1f3")},
	}))
	if resp.GetInReplyTo() != 6 {
		t.Fatalf("in_reply_to = %d, want 6", resp.GetInReplyTo())
	}
	l := resp.GetLegalActionsResponse()
	if l.GetPlayerId() != "p1" || len(l.GetLegalActions()) != 2 {
		t.Fatalf("unexpected legal actions response: %v", l)
	}
	if a := l.GetLegalActions()[0]; string(a.GetPayload()) != "e2e4" || a.GetDescription() != "pawn to e4" {
		t.Fatalf("unexpected first action: %v", a)
	}
	if a := l.GetLegalActions()[1]; string(a.GetPayload()) != "g1f3" || a.GetDescription() != "" {
		t.Fatalf("unexpected second action: %v", a)
	}

	empty := decodeServerMessage(t, EncodeLegalActionsResponse(7, "p1", nil)).GetLegalActionsResponse()
	if empty == nil || len(empty.GetLegalActions()) != 0 {
		t.Fatalf("expected an empty LegalActionsResponse, got %v", empty)
	}
}

func TestEncodeRegisteredGameCatalogResponse(t *testing.T) {
	registry := game.NewRegistry()
	registry.Register("stub", func() game.Game { return &StubGame.StubGame{} })
	resp := decodeServerMessage(t, EncodeRegisteredGameCatalogResponse(6, registry))
	if resp.GetInReplyTo() != 6 {
		t.Fatalf("in_reply_to = %d, want 6", resp.GetInReplyTo())
	}
	c := resp.GetRegisteredGameCatalogResponse()
	if c == nil || c.Games == nil || len(c.Games) == 0 {
		t.Fatalf("games is empty: %v", c)
	}
	for _, g := range c.Games {
		if g == nil {
			t.Fatalf("game is nil: %v", g)
		}
	}
}

func TestEncodeGameRegisteredResponse(t *testing.T) {
	registry := game.NewRegistry()
	gameID := "stub"
	registry.Register(gameID, func() game.Game { return &StubGame.StubGame{} })
	r, _ := GetGameRegistration(gameID, registry)
	resp := decodeServerMessage(t, EncodeGameRegisteredResponse(6, gameID, r))
	if resp.GetInReplyTo() != 6 {
		t.Fatalf("in_reply_to = %d, want 6", resp.GetInReplyTo())
	}
	c := resp.GetGameRegisteredResponse()
	if c == nil || c.GameId != gameID || c.Game == nil || !c.Registered {
		t.Fatalf("registered game is nil and was not found: %v", c)
	}
	r, _ = GetGameRegistration("not registered", registry)
	resp = decodeServerMessage(t, EncodeGameRegisteredResponse(8, "not registered", r))
	if resp.GetInReplyTo() != 8 {
		t.Fatalf("in_reply_to = %d, want 8", resp.GetInReplyTo())
	}
	c = resp.GetGameRegisteredResponse()
	if c == nil || c.GameId != "not registered" || c.Game != nil || c.Registered {
		t.Fatalf("unregistered game is not nil or was found erroneously: %v", c)
	}
}
