package cardgames

import (
	"errors"
	"math/rand"
	"testing"
)

// A small Euchre-like game: 24 tokens, 4 suits of 6 ranks, partners, declared trump, tricks.
func suitOf(id TokenID) int { return int(id) / 6 }
func rankOf(id TokenID) int { return int(id) % 6 }

var (
	trump = NewKey[int]("trump")
	trick = Trick()
	won   = Won()
)

func strength(s *State, id, led TokenID) int {
	t, _ := Get(s, trump)
	switch {
	case suitOf(id) == t:
		return 200 + rankOf(id)
	case suitOf(id) == suitOf(led):
		return 100 + rankOf(id)
	}
	return 0
}

// chooseTrump is a custom phase written by the ruleset author. The player after the dealer names a suit.
func chooseTrump() Phase {
	return Phase{
		Name: "choose trump", Kind: "declare",
		Turn: RoundRobin{},
		Actions: ActionFunc(func(s *State, p PlayerOrder) []Action {
			out := make([]Action, 4)
			for suit := range out {
				out[suit] = Action{Kind: ActDeclare, Actor: p, Arg: suit}
			}
			return out
		}),
		Effect: EffectFunc(func(s *State, a Action) error { Set(s, trump, a.Arg); return nil }),
		Done:   EndFunc(func(s *State) bool { _, ok := Get(s, trump); return ok }),
	}
}

func miniEuchre(setup []SetupStep) Engine {
	return Engine{
		Zones: []ZoneSpec{hands, stock, trick, won},
		Setup: setup,
		Phases: []Phase{
			chooseTrump(),
			TrickTaking(TrickZones{hands, trick, won}, TrickConfig{Follow: MustFollow(Static(suitOf)), Strength: strength}),
		},
	}
}

func newMatch() *State {
	return &State{Players: 4, Teams: []TeamOrder{0, 1, 0, 1}, Order: ClockwiseOrder{}, TokenCount: 24, Seed: 7}
}

// fixedHands is a custom setup step that puts known tokens in each hand.
func fixedHands(h map[PlayerOrder][]TokenID) SetupStep {
	return StepFunc(func(s *State) error {
		for p, ids := range h {
			for _, id := range ids {
				if err := s.Zones.Of(hands, p).Put(id, AtTop); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func mustApply(t *testing.T, e Engine, s *State, a Action) Status {
	t.Helper()
	st, err := e.Apply(s, a)
	if err != nil {
		t.Fatalf("%+v: %v", a, err)
	}
	return st
}

func TestRandomFullDeal(t *testing.T) {
	e := miniEuchre([]SetupStep{Fill(stock), Shuffle(stock), RotateDealer(), DealEach(stock, hands, All)})
	rng := rand.New(rand.NewSource(1))
	for game := 0; game < 50; game++ {
		s := newMatch()
		s.Seed = int64(game)
		if st, err := e.StartMatch(s); err != nil || st != InDeal {
			t.Fatalf("start: status=%v err=%v", st, err)
		}
		for steps := 0; ; steps++ {
			if steps > 100 {
				t.Fatal("deal never ended")
			}
			p := s.Active[0]
			legal := e.Legal(s, p)
			if len(legal) == 0 {
				t.Fatalf("player %d is active with no legal action", p)
			}
			if mustApply(t, e, s, legal[rng.Intn(len(legal))]) != InDeal {
				break
			}
		}
		total := 0
		for _, w := range s.Zones.All(won) {
			total += w.Len()
			if w.Len()%4 != 0 {
				t.Errorf("won zone holds %d tokens, want whole tricks", w.Len())
			}
		}
		if total != 24 || s.Active != nil {
			t.Fatalf("won %d tokens, active=%v", total, s.Active)
		}
	}
}

func TestTrumpBeatsLedSuitAndWinnerCollects(t *testing.T) {
	e := miniEuchre([]SetupStep{fixedHands(map[PlayerOrder][]TokenID{1: {5}, 2: {4}, 3: {6}, 0: {3}})})
	s := newMatch() // dealer 0, so player 1 declares and leads
	e.StartMatch(s)
	mustApply(t, e, s, Action{Kind: ActDeclare, Actor: 1, Arg: 1}) // suit 1 is trump
	if s.Phase != 1 || s.Active[0] != 1 {
		t.Fatalf("phase %d active %v", s.Phase, s.Active)
	}
	mustApply(t, e, s, Action{Kind: ActPlay, Actor: 1, Token: 5}) // led suit 0
	mustApply(t, e, s, Action{Kind: ActPlay, Actor: 2, Token: 4})
	mustApply(t, e, s, Action{Kind: ActPlay, Actor: 3, Token: 6}) // trump
	if mustApply(t, e, s, Action{Kind: ActPlay, Actor: 0, Token: 3}) == InDeal {
		t.Fatal("the deal should be over")
	}
	if got := s.Zones.Of(won, 3).Len(); got != 4 { // player 3 and 1 are partners
		t.Errorf("winning team holds %d tokens", got)
	}
	if got := s.Zones.Of(won, 0).Len(); got != 0 {
		t.Errorf("losing team holds %d tokens", got)
	}
}

func TestMustFollowSuitAndIllegalActions(t *testing.T) {
	e := miniEuchre([]SetupStep{fixedHands(map[PlayerOrder][]TokenID{1: {5, 13}, 2: {4, 12}, 3: {6, 14}, 0: {3, 15}})})
	s := newMatch()
	e.StartMatch(s)
	mustApply(t, e, s, Action{Kind: ActDeclare, Actor: 1, Arg: 1})
	mustApply(t, e, s, Action{Kind: ActPlay, Actor: 1, Token: 5}) // leads suit 0

	if legal := e.Legal(s, 2); len(legal) != 1 || legal[0].Token != 4 {
		t.Errorf("player 2 holds a suit-0 token and must play it: %+v", legal)
	}
	if _, err := e.Apply(s.Clone(), Action{Kind: ActPlay, Actor: 2, Token: 12}); !errors.Is(err, ErrIllegal) {
		t.Errorf("off-suit play: %v", err)
	}
	if legal := e.Legal(s, 3); len(legal) != 0 {
		t.Errorf("player 3 is not active, but has legal actions: %+v", legal)
	}
	if _, err := e.Apply(s.Clone(), Action{Kind: ActPlay, Actor: 3, Token: 6}); !errors.Is(err, ErrIllegal) {
		t.Errorf("out of turn: %v", err)
	}
	if _, err := e.Apply(s.Clone(), Action{Kind: ActPlay, Actor: 2, Token: 99}); !errors.Is(err, ErrIllegal) {
		t.Errorf("token not in hand: %v", err)
	}
}

func TestApplyOnCloneLeavesOriginalAlone(t *testing.T) {
	e := miniEuchre([]SetupStep{fixedHands(map[PlayerOrder][]TokenID{1: {5}, 2: {4}, 3: {6}, 0: {3}})})
	s := newMatch()
	e.StartMatch(s)
	mustApply(t, e, s, Action{Kind: ActDeclare, Actor: 1, Arg: 1})

	c := s.Clone()
	mustApply(t, e, c, Action{Kind: ActPlay, Actor: 1, Token: 5})
	if plays, _ := Get(s, trickPlays); len(plays) != 0 {
		t.Error("the original's trick record changed")
	}
	if s.Zones.Of(hands, 1).Len() != 1 || s.Active[0] != 1 {
		t.Error("the original's hands or turn changed")
	}
}
