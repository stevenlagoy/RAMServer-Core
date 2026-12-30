package cardgames

import (
	"math/rand"
	"slices"
	"testing"
)

func TestConditions(t *testing.T) {
	s := newMatch()
	zs, _ := NewZoneSet([]ZoneSpec{hands, stock, won}, s.Teams)
	s.Zones = zs
	for p := range 4 {
		zs.Of(hands, PlayerOrder(p)).Put(TokenID(p), AtTop)
	}
	knocked := NewKey[bool]("knocked")

	if AnyHandEmpty(hands)(s) {
		t.Error("every hand holds a token")
	}
	if !ZoneEmpty(stock)(s) || ZoneEmpty(hands)(s) {
		t.Error("stock is empty and hands are not")
	}
	if OneHandLeft(hands)(s) {
		t.Error("four players still hold tokens")
	}
	for p := range 3 {
		zs.Of(hands, PlayerOrder(p)).Take(AtTop)
	}
	if !AnyHandEmpty(hands)(s) || !OneHandLeft(hands)(s) || ZoneEmpty(hands)(s) {
		t.Error("three hands are empty, one still holds a token")
	}
	if Flag(knocked)(s) {
		t.Error("flag is not set yet")
	}
	Set(s, knocked, true)
	if !Flag(knocked)(s) {
		t.Error("flag was set")
	}
	if !AnyOf(Flag(knocked), ZoneEmpty(hands))(s) || AllOf(Flag(knocked), ZoneEmpty(hands))(s) || !Not(ZoneEmpty(hands))(s) {
		t.Error("combinators misbehave")
	}
}

func TestMatchEndWinners(t *testing.T) {
	s := &State{Scores: []int{120, 40, 90}, Deal: 3}
	hearts := ScoreLimit(100, LowestWins)
	if !hearts.Over(s) || !slices.Equal(hearts.Winners(s), []TeamOrder{1}) {
		t.Errorf("Hearts-style: over=%v winners=%v", hearts.Over(s), hearts.Winners(s))
	}
	first := FirstToScore(100)
	if !first.Over(s) || !slices.Equal(first.Winners(s), []TeamOrder{0}) {
		t.Errorf("first to 100: winners=%v", first.Winners(s))
	}
	if FirstToScore(200).Over(s) {
		t.Error("nobody reached 200")
	}
	if !FixedDeals(4, HighestWins).Over(s) || FixedDeals(5, HighestWins).Over(s) { // Deal is 0-based: deal 3 is the fourth
		t.Error("FixedDeals counts deals wrongly")
	}
	tie := &State{Scores: []int{5, 5, 2}}
	if got := leaders(tie.Scores, HighestWins); !slices.Equal(got, []TeamOrder{0, 1}) {
		t.Errorf("ties must list every leader: %v", got)
	}
}

func TestScoringRules(t *testing.T) {
	e := miniEuchre([]SetupStep{fixedHands(map[PlayerOrder][]TokenID{1: {5}, 2: {4}, 3: {6}, 0: {3}})})
	s := newMatch()
	e.StartMatch(s)
	mustApply(t, e, s, Action{Kind: ActDeclare, Actor: 1, Arg: 1})
	for _, a := range []Action{{Actor: 1, Token: 5}, {Actor: 2, Token: 4}, {Actor: 3, Token: 6}, {Actor: 0, Token: 3}} {
		a.Kind = ActPlay
		mustApply(t, e, s, a)
	}
	// Team 1 (players 1 and 3) took all four tokens: ranks 5, 4, 0, 3
	if got := ScoreByZone(won, func(id TokenID) int { return rankOf(id) }).Score(s); !slices.Equal(got, []int{0, 12}) {
		t.Errorf("ScoreByZone = %v", got)
	}
	if got := Majority(won, 2).Score(s); !slices.Equal(got, []int{0, 2}) {
		t.Errorf("Majority = %v", got)
	}
	if got := EmptiedHand(hands, 1).Score(s); !slices.Equal(got, []int{1, 1}) { // every hand is empty
		t.Errorf("EmptiedHand = %v", got)
	}
	both := SumOf(Majority(won, 2), ScoreByZone(won, func(TokenID) int { return 1 }))
	if got := both.Score(s); !slices.Equal(got, []int{0, 6}) {
		t.Errorf("SumOf = %v", got)
	}
}

// A deal can end from any phase: here, as soon as a team has won one trick.
func TestDealEndsEarlyThenNextDealKeepsScores(t *testing.T) {
	e := miniEuchre([]SetupStep{fixedHands(map[PlayerOrder][]TokenID{1: {5, 13}, 2: {4, 12}, 3: {6, 14}, 0: {3, 15}})})
	e.DealEnd = func(s *State) bool { return s.Zones.Of(won, 0).Len()+s.Zones.Of(won, 1).Len() >= 4 }
	e.Scoring = Majority(won, 1)
	e.MatchEnd = FirstToScore(2)

	s := newMatch()
	if st, err := e.StartMatch(s); err != nil || st != InDeal {
		t.Fatalf("start: %v %v", st, err)
	}
	mustApply(t, e, s, Action{Kind: ActDeclare, Actor: 1, Arg: 1})
	for i, a := range []Action{{Actor: 1, Token: 5}, {Actor: 2, Token: 4}, {Actor: 3, Token: 6}, {Actor: 0, Token: 3}} {
		a.Kind = ActPlay
		st := mustApply(t, e, s, a)
		if want := map[bool]Status{true: DealOver, false: InDeal}[i == 3]; st != want {
			t.Fatalf("play %d: status %v, want %v", i, st, want)
		}
	}
	if !slices.Equal(s.Scores, []int{0, 1}) || !slices.Equal(s.LastDeal, []int{0, 1}) || s.Active != nil {
		t.Fatalf("scores=%v last=%v active=%v", s.Scores, s.LastDeal, s.Active)
	}
	if s.Zones.Of(hands, 1).Len() != 1 {
		t.Error("the deal ended early, so cards remain in hand")
	}

	if st, err := e.NextDeal(s); err != nil || st != InDeal {
		t.Fatalf("next deal: %v %v", st, err)
	}
	if s.Deal != 1 || !slices.Equal(s.Scores, []int{0, 1}) || s.Phase != 0 {
		t.Errorf("deal=%d scores=%v phase=%d", s.Deal, s.Scores, s.Phase)
	}
	if s.Zones.Of(won, 1).Len() != 0 {
		t.Error("zones must be rebuilt for the new deal")
	}
}

func TestRandomMatchRunsToTheScoreLimit(t *testing.T) {
	e := miniEuchre([]SetupStep{Fill(stock), Shuffle(stock), RotateDealer(), DealEach(stock, hands, All)})
	e.Scoring = Majority(won, 1)
	e.MatchEnd = FirstToScore(3)
	rng := rand.New(rand.NewSource(3))
	for game := 0; game < 30; game++ {
		s := newMatch()
		s.Seed = int64(game)
		st, err := e.StartMatch(s)
		for deals := 0; st != MatchOver; {
			if err != nil {
				t.Fatal(err)
			}
			if st == DealOver {
				if deals++; deals > 200 {
					t.Fatal("match never ended")
				}
				st, err = e.NextDeal(s)
				continue
			}
			legal := e.Legal(s, s.Active[0])
			st, err = e.Apply(s, legal[rng.Intn(len(legal))])
		}
		winners := e.Winners(s)
		if len(winners) == 0 || s.Scores[winners[0]] != 3 {
			t.Fatalf("winners %v with scores %v", winners, s.Scores)
		}
		if _, err := e.NextDeal(s); err != ErrMatchOver {
			t.Fatalf("NextDeal after the match: %v", err)
		}
	}
}
