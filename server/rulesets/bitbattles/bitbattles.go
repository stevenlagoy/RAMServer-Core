package bitbattles

import (
	"github.com/stevenlagoy/ramserver-core/server/game"
)

const Name = "bit_battles"

type Game struct{}

func (g Game) Roles() []game.RoleSpec {
	return []game.RoleSpec{
		{Name: game.RolePlayer, Min: 2, Max: 2},
		{Name: game.RoleSpectator, Min: 0, Max: 0},
	}
}

func (g *Game) NewState(order []string, roles map[string]game.Role) game.GameState {
	players := make([]Player, 0, len(order))
}

func (g *Game) ReadData(order []string, roles map[string]game.Role) error {
	players := make([]Player, 0, len(order))
}

func (g Game) NewStateWithSeed(rosterOrder []string, roles map[string]game.Role, seed int64) game.GameState {
	//TODO implement me
	panic("implement me")
}

func (g Game) LegalActions(state game.GameState, memberID string) []game.ActionSpec {
	//TODO implement me
	panic("implement me")
}

func (g Game) Validate(state game.GameState, action game.Action) error {
	//TODO implement me
	panic("implement me")
}

func (g Game) Apply(state game.GameState, action game.Action) game.GameState {
	//TODO implement me
	panic("implement me")
}

func (g Game) ActiveTurn(state game.GameState) []string {
	//TODO implement me
	panic("implement me")
}

func (g Game) Outcome(state game.GameState) (result game.MatchResult, complete bool) {
	//TODO implement me
	panic("implement me")
}

func (g Game) ReadyToStart(roster map[string]game.Role, ready map[string]bool) bool {
	//TODO implement me
	panic("implement me")
}

func (g Game) ViewFor(state game.GameState, memberID string) []byte {
	//TODO implement me
	panic("implement me")
}

var _ game.Game = (*Game)(nil)
