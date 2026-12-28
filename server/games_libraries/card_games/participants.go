package cardgames

import (
	"fmt"
	"slices"

	"github.com/stevenlagoy/ramserver-core/server/game"
)

/* Define the number of players, their roles and teams, turn order, and how roles rotate. */
type ParticipantRules struct {
	PlayerCount []int           // Possible numbers of players
	Teams       []TeamOrder     // Indexed by player order
	TurnOrder   Order           // nil means clockwise
	Roles       []game.RoleSpec // Optional override
}

/* Exactly N participants are allowed, free-for-all. */
func NPlayer(n int) ParticipantRules { return ParticipantRules{PlayerCount: []int{n}} }

/* Between N and M participants are allowed, free-for-all. */
func NtoMPlayer(n, m int) ParticipantRules { return ParticipantRules{PlayerCount: makeRange(n, m)} }

/* Between N and M and a multiple of step participants are allowed, free-for-all. */
func NtoMSteppedPlayer(n, m, step int) ParticipantRules {
	return ParticipantRules{PlayerCount: makeRangeStepped(n, m, step)}
}

/* Single-player games. */
var Solo = NPlayer(1)

/* Two-player free-for-all games. */
var TwoPlayer = NPlayer(2)

/* Games with n cooperative pairs. */
func NPairs(n int) ParticipantRules {
	teams := make([]TeamOrder, n*2)
	for seat := range teams {
		teams[seat] = TeamOrder(seat % n)
	}
	return ParticipantRules{PlayerCount: []int{n * 2}, Teams: teams}
}

// Report whether n players may play
func (r ParticipantRules) Allows(n int) bool { return slices.Contains(r.PlayerCount, n) }

// Minimum number of players needed to play
func (r ParticipantRules) Min() int {
	if len(r.PlayerCount) == 0 {
		return 0
	}
	return slices.Min(r.PlayerCount)
}

// Maximum number of players allowed to play
func (r ParticipantRules) Max() int {
	if len(r.PlayerCount) == 0 {
		return 0
	}
	return slices.Max(r.PlayerCount)
}

// Get the team of each of n seats and check that n players are allowed
func (r ParticipantRules) TeamsFor(n int) ([]TeamOrder, error) {
	if !r.Allows(n) {
		return nil, fmt.Errorf("participants: %d players is not allowed (allowed: %v)", n, r.PlayerCount)
	}
	if r.Teams == nil {
		teams := make([]TeamOrder, n)
		for p := range teams {
			teams[p] = TeamOrder(p)
		}
		return teams, nil
	}
	if len(r.Teams) != n {
		return nil, fmt.Errorf("participants: teams are defined for %d seats, not %d", len(r.Teams), n)
	}
	return slices.Clone(r.Teams), nil
}

func (r ParticipantRules) RoleSpecs() []game.RoleSpec {
	if r.Roles != nil {
		return r.Roles
	}
	return []game.RoleSpec{{Name: game.RolePlayer, Min: r.Min(), Max: r.Max()}}
}

func (r ParticipantRules) Rotation() Order {
	if r.TurnOrder == nil {
		return ClockwiseOrder{}
	}
	return r.TurnOrder
}

func (r ParticipantRules) Clockwise() ParticipantRules {
	r.TurnOrder = ClockwiseOrder{}
	return r
}

func (r ParticipantRules) CounterClockwise() ParticipantRules {
	r.TurnOrder = CounterClockwiseOrder{}
	return r
}

/* Method of building a sequence of orders. */
type Order interface { // Just called it this to avoid namespace collision with player orders, should rename
	NextTurn(currentOrder, totalPlayers int) (nextOrder int)
}

type ClockwiseOrder struct{}

func (o ClockwiseOrder) NextTurn(currentOrder, totalPlayers int) (nextOrder int) {
	return (currentOrder + 1) % totalPlayers
}

var _ Order = ClockwiseOrder{}

type CounterClockwiseOrder struct{}

func (o CounterClockwiseOrder) NextTurn(currentOrder, totalPlayers int) (nextOrder int) {
	next := currentOrder - 1
	if next < 0 {
		next = totalPlayers - 1
	}
	return next
}

var _ Order = CounterClockwiseOrder{}
