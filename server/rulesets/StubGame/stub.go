package StubGame

import (
	"encoding/binary"
	"slices"

	"github.com/stevenlagoy/ramserver-core/server/game"
)

// Result is the stub's MatchResult type. Returning it instead of a plain game.Result means every test
// using the stub checks that the core only relies on the MatchResult interface, as real games like chess
// return their own result types.
type Result struct{ game.Result }

// StubGame is a placeholder game to exercise the server
type StubGame struct {
	EndAfter      int // How many actions end the match; defaults to 4
	MaxNumPlayers int // How many players fit in a lobby; defaults to 2
}

// StubGame's state
type stubState struct {
	order    []string
	turn     int
	applied  int
	endAfter int
}

func (g *StubGame) Roles() []game.RoleSpec {
	maxPlayers := g.MaxPlayers()
	if maxPlayers == 0 {
		maxPlayers = 2
	}
	return []game.RoleSpec{{Name: game.RolePlayer, Min: 1, Max: int(maxPlayers)}}
}

func (g *StubGame) NewState(rosterOrder []string, roles map[string]game.Role) game.GameState {
	var order []string
	for _, id := range rosterOrder {
		if roles[id] == game.RolePlayer {
			order = append(order, id)
		}
	}
	endAfter := g.EndAfter
	if endAfter == 0 {
		endAfter = 4
	}
	return stubState{order: order, endAfter: endAfter}
}

func (g *StubGame) NewStateWithSeed(rosterOrder []string, roles map[string]game.Role, _ int64) game.GameState {
	return g.NewState(rosterOrder, roles)
}

func (g *StubGame) LegalActions(state game.GameState, memberID string) []game.ActionSpec {
	if slices.Contains(g.ActiveTurn(state), memberID) {
		return []game.ActionSpec{{Payload: []byte("NoOp"), Description: "advance the counter"}}
	}
	return nil
}

func (g *StubGame) Validate(_ game.GameState, _ game.Action) error {
	return nil // Accept anything
}

func (g *StubGame) Apply(state game.GameState, _ game.Action) game.GameState {
	s := state.(stubState)
	s.applied++
	if len(s.order) > 0 {
		s.turn = (s.turn + 1) % len(s.order)
	}
	return s
}

func (g *StubGame) ActiveTurn(state game.GameState) []string {
	s := state.(stubState)
	if len(s.order) == 0 {
		return nil
	}
	return []string{s.order[s.turn%len(s.order)]} // This is kinda gross sorry but the linter wants it this way
}

func (g *StubGame) Outcome(state game.GameState) (game.MatchResult, bool) {
	s := state.(stubState)
	if s.applied >= s.endAfter {
		return Result{}, true // a draw: no winners
	}
	return Result{}, false
}

func (g *StubGame) ReadyToStart(roster map[string]game.Role, ready map[string]bool) bool {
	for id := range roster {
		if !ready[id] {
			return false
		}
	}
	return len(roster) > 0
}

func (g *StubGame) ViewFor(state game.GameState, _ string) []byte {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, uint64(state.(stubState).applied))
	return buf
}

func (g *StubGame) Name() string { return "stub game" }

func (g *StubGame) MinPlayers() int32 {
	return 1
}

func (g *StubGame) MaxPlayers() int32 {
	return int32(g.MaxNumPlayers)
}

func (g *StubGame) MinExpectedDurationMinutes() uint64 {
	return 0
}

func (g *StubGame) MaxExpectedDurationMinutes() uint64 {
	return 1
}

func (g *StubGame) Description() string {
	return "StubGame is a placeholder game to exercise the server."
}

func (g *StubGame) AdditionalInformation() map[string]any {
	return make(map[string]any)
}

var _ game.Game = &StubGame{}
