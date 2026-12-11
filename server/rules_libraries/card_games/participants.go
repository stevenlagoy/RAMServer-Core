package cardgames

import "github.com/stevenlagoy/ramserver-core/server/game"

/* Define the number of players, their roles and teams, turn order, and how roles rotate. */
type ParticipantRules struct {
	PlayerCount []int // Possible numbers of players
	Roles       []game.RoleSpec
	Teams       map[int]int // Map of player indices to their team number
	TurnOrder   OrderBuilder
	RolesOrder  OrderBuilder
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
	teams := make(map[int]int, n)
	team := 0
	for i := range n {
		teams[i] = team
		team++
		team %= n
	}
	return ParticipantRules{
		PlayerCount: []int{n * 2},
		Roles:       []game.RoleSpec{{Name: "player", Min: n * 2, Max: n * 2}},
		Teams:       teams,
	}
}

/* Method of building a sequence of orders. */
type OrderBuilder interface { // Just called it this to avoid namespace collision with player orders, should rename
	NextTurn(currentOrder, totalPlayers int) (nextOrder int)
}

type ClockwiseOrder struct{}

func (o ClockwiseOrder) NextTurn(currentOrder, totalPlayers int) (nextOrder int) {
	return (currentOrder + 1) % totalPlayers
}

var _ OrderBuilder = ClockwiseOrder{}

func (r ParticipantRules) Clockwise() ParticipantRules {
	return ParticipantRules{
		PlayerCount: r.PlayerCount,
		Roles:       r.Roles,
		Teams:       r.Teams,
		TurnOrder:   ClockwiseOrder{},
		RolesOrder:  ClockwiseOrder{},
	}
}

type CounterClockwiseOrder struct{}

func (o CounterClockwiseOrder) NextTurn(currentOrder, totalPlayers int) (nextOrder int) {
	next := currentOrder - 1
	if next < 0 {
		next = totalPlayers - 1
	}
	return next
}

var _ OrderBuilder = CounterClockwiseOrder{}

func (r ParticipantRules) CounterClockwise() ParticipantRules {
	return ParticipantRules{
		PlayerCount: r.PlayerCount,
		Roles:       r.Roles,
		Teams:       r.Teams,
		TurnOrder:   CounterClockwiseOrder{},
		RolesOrder:  CounterClockwiseOrder{},
	}
}
