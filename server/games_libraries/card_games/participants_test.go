package cardgames

import (
	"slices"
	"testing"

	"github.com/stevenlagoy/ramserver-core/server/game"
)

func TestPairsSeatPartnersAcrossTheTable(t *testing.T) {
	if got := NPairs(2).Teams; !slices.Equal(got, []TeamOrder{0, 1, 0, 1}) {
		t.Errorf("2 pairs: %v", got)
	}
	if got := NPairs(3).Teams; !slices.Equal(got, []TeamOrder{0, 1, 2, 0, 1, 2}) {
		t.Errorf("3 pairs: %v", got)
	}
}

func TestPlayerCounts(t *testing.T) {
	if got := NtoMSteppedPlayer(2, 8, 2).PlayerCount; !slices.Equal(got, []int{2, 4, 6, 8}) {
		t.Errorf("stepped range: %v", got)
	}
	r := NtoMPlayer(3, 6)
	if r.Min() != 3 || r.Max() != 6 || !r.Allows(5) || r.Allows(2) {
		t.Error("range 3 to 6 misreported")
	}
	if got := r.RoleSpecs(); len(got) != 1 || got[0] != (game.RoleSpec{Name: game.RolePlayer, Min: 3, Max: 6}) {
		t.Errorf("role specs: %+v", got)
	}
}

func TestTeamsFor(t *testing.T) {
	if got, err := NtoMPlayer(3, 6).TeamsFor(5); err != nil || !slices.Equal(got, []TeamOrder{0, 1, 2, 3, 4}) {
		t.Errorf("free-for-all: %v %v", got, err)
	}
	if got, err := NPairs(2).TeamsFor(4); err != nil || !slices.Equal(got, []TeamOrder{0, 1, 0, 1}) {
		t.Errorf("pairs: %v %v", got, err)
	}
	if _, err := NPairs(2).TeamsFor(6); err == nil {
		t.Error("6 players is not allowed for 2 pairs")
	}
	bad := ParticipantRules{PlayerCount: []int{4}, Teams: []TeamOrder{0, 1}}
	if _, err := bad.TeamsFor(4); err == nil {
		t.Error("a team list of the wrong length must be rejected")
	}
	got, _ := NPairs(2).TeamsFor(4)
	got[0] = 9
	if NPairs(2).Teams[0] == 9 {
		t.Error("TeamsFor must return a copy")
	}
}

func TestOrderDefaultsAndValueSemantics(t *testing.T) {
	base := TwoPlayer
	_ = base.CounterClockwise()
	if base.TurnOrder != nil {
		t.Error("CounterClockwise changed the receiver")
	}
	s, err := NewState(base, 2, 52, 11) // no explicit order: must default to clockwise
	if err != nil {
		t.Fatal(err)
	}
	if s.next(0) != 1 || s.next(1) != 0 {
		t.Error("default order should be clockwise")
	}
	ccw, _ := NewState(NPlayer(4).CounterClockwise(), 4, 24, 0)
	if ccw.next(0) != 3 {
		t.Error("counter-clockwise from seat 0 goes to the last seat")
	}
}

func TestNewStateValidates(t *testing.T) {
	if _, err := NewState(NPairs(2), 3, 24, 1); err == nil {
		t.Error("3 players must be rejected for pairs")
	}
	s, err := NewState(NPairs(2), 4, 24, 5)
	if err != nil || !slices.Equal(s.Teams, []TeamOrder{0, 1, 0, 1}) || s.Dealer != PlayerOrder(5%4) {
		t.Errorf("state: %+v err=%v", s, err)
	}
	// and it drives a real deal
	e := miniEuchre([]SetupStep{Fill(stock), Shuffle(stock), RotateDealer(), DealEach(stock, hands, All)})
	if st, err := e.StartMatch(s); err != nil || st != InDeal {
		t.Errorf("start: %v %v", st, err)
	}
}
