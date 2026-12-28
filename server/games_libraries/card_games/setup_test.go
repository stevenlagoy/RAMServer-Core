package cardgames

import (
	"slices"
	"testing"
)

var (
	hands  = Hand()
	stock  = Stock()
	turnUp = Discard().Named("turn-up")
	kitty  = Kitty()
)

var euchreZones = []ZoneSpec{hands, stock, turnUp, kitty}
var euchreSetup = []SetupStep{
	Fill(stock), Shuffle(stock), RotateDealer(),
	DealEach(stock, hands, Fixed(5)),
	Transfer(stock, turnUp, Fixed(1)),
	Transfer(stock, kitty, All),
}

func euchreState(deal int) *State {
	return &State{Players: 4, Teams: []TeamOrder{0, 1, 0, 1}, Order: ClockwiseOrder{},
		TokenCount: 24, Seed: 99, Deal: deal}
}

func handIDs(s *State) [][]TokenID {
	var out [][]TokenID
	for _, z := range s.Zones.All(hands) {
		out = append(out, z.IDs())
	}
	return out
}

func TestEuchreDeal(t *testing.T) {
	s := euchreState(0)
	if err := s.StartDeal(euchreZones, euchreSetup); err != nil {
		t.Fatal(err)
	}
	seen := map[TokenID]bool{}
	for p, h := range handIDs(s) {
		if len(h) != 5 {
			t.Errorf("player %d has %d tokens", p, len(h))
		}
		for _, id := range h {
			seen[id] = true
		}
	}
	for _, z := range []*Zone{s.Zones.Of(turnUp, 0), s.Zones.Of(kitty, 0)} {
		for _, id := range z.IDs() {
			seen[id] = true
		}
	}
	if len(seen) != 24 || s.Zones.Of(stock, 0).Len() != 0 {
		t.Errorf("tokens accounted for: %d, stock left: %d", len(seen), s.Zones.Of(stock, 0).Len())
	}
	if s.Zones.Of(turnUp, 0).Len() != 1 || s.Zones.Of(kitty, 0).Len() != 3 {
		t.Error("turn-up and kitty sizes are wrong")
	}
}

func TestReplayAndNextDeal(t *testing.T) {
	a, b := euchreState(0), euchreState(0)
	a.StartDeal(euchreZones, euchreSetup)
	b.StartDeal(euchreZones, euchreSetup)
	if !slices.EqualFunc(handIDs(a), handIDs(b), slices.Equal[[]TokenID]) {
		t.Error("same seed and deal must give the same hands")
	}
	next := euchreState(1)
	next.Dealer = a.Dealer
	next.StartDeal(euchreZones, euchreSetup)
	if next.Dealer != 1 {
		t.Errorf("dealer after rotation = %d", next.Dealer)
	}
	if slices.EqualFunc(handIDs(a), handIDs(next), slices.Equal[[]TokenID]) {
		t.Error("a new deal must shuffle differently")
	}
	if a.Zones.Of(stock, 0) == next.Zones.Of(stock, 0) {
		t.Error("zones must be rebuilt for each deal")
	}
}

func TestGoFishHandSizeByPlayers(t *testing.T) {
	won := Won().WithScope(PerPlayer)
	steps := []SetupStep{Fill(stock), Shuffle(stock),
		DealEach(stock, hands, ByPlayerCount(map[int]int{2: 7, 3: 7, 4: 5, 5: 5}))}
	for players, want := range map[int]int{2: 7, 4: 5} {
		teams := make([]TeamOrder, players)
		for i := range teams {
			teams[i] = TeamOrder(i)
		}
		s := &State{Players: players, Teams: teams, Order: ClockwiseOrder{}, TokenCount: 52, Seed: 1}
		if err := s.StartDeal([]ZoneSpec{hands, stock, won}, steps); err != nil {
			t.Fatal(err)
		}
		if got := s.Zones.Of(hands, 0).Len(); got != want {
			t.Errorf("%d players: %d each, want %d", players, got, want)
		}
	}
	s := &State{Players: 6, Teams: []TeamOrder{0, 1, 2, 3, 4, 5}, Order: ClockwiseOrder{}, TokenCount: 52}
	if err := s.StartDeal([]ZoneSpec{hands, stock}, steps); err == nil {
		t.Error("6 players has no defined hand size, want an error")
	}
}

func TestWarDealsEverything(t *testing.T) {
	s := &State{Players: 2, Teams: []TeamOrder{0, 1}, Order: ClockwiseOrder{}, TokenCount: 52, Seed: 5}
	steps := []SetupStep{Fill(stock), Shuffle(stock), DealEach(stock, hands, All)}
	if err := s.StartDeal([]ZoneSpec{hands, stock}, steps); err != nil {
		t.Fatal(err)
	}
	if s.Zones.Of(hands, 0).Len() != 26 || s.Zones.Of(hands, 1).Len() != 26 {
		t.Error("War should split the deck evenly")
	}
}

func TestNotEnoughTokens(t *testing.T) {
	s := euchreState(0)
	s.TokenCount = 10
	if err := s.StartDeal(euchreZones, euchreSetup); err == nil {
		t.Error("dealing 20 tokens from 10 should fail")
	}
}
