package euchre

import (
	"slices"
	"testing"

	cg "github.com/stevenlagoy/ramserver-core/server/games_libraries/card_games"
	"github.com/stevenlagoy/ramserver-core/server/games_libraries/card_games/decks"
)

func TestProfileIsValid(t *testing.T) {
	if err := Profile().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRandomMatches(t *testing.T) {
	for seed := int64(0); seed < 50; seed++ {
		if err := cg.PlayRandom(Profile(), 4, seed); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
	}
}

func card(deck cg.Deck, rank decks.FrenchRank, suit decks.FrenchSuit) cg.TokenID {
	for id := range deck.Size() {
		if c, _ := cg.Attr[decks.FrenchSuitedCard](deck, cg.TokenID(id)); c.Rank == rank && c.Suit == suit {
			return cg.TokenID(id)
		}
	}
	panic("no such card")
}

// A ruleset test replaces one part of the profile. Here the setup deals known hands.
func TestLeftBowerCountsAsTrumpAndWinsTheTrick(t *testing.T) {
	deck := decks.StrippedFrench()
	kingH := card(deck, decks.KingRank, decks.HeartsSuit)
	jackD := card(deck, decks.JackRank, decks.DiamondsSuit) // left bower when hearts are trump
	aceH := card(deck, decks.AceRank, decks.HeartsSuit)
	nineS := card(deck, decks.FrenchRank(cg.NineRank), decks.SpadesSuit)
	nineC := card(deck, decks.FrenchRank(cg.NineRank), decks.ClubsSuit)
	tenS := card(deck, decks.FrenchRank(cg.TenRank), decks.SpadesSuit)
	tenC := card(deck, decks.FrenchRank(cg.TenRank), decks.ClubsSuit)
	nineD := card(deck, decks.FrenchRank(cg.NineRank), decks.DiamondsSuit)

	hold := map[cg.PlayerOrder][]cg.TokenID{1: {kingH, nineC}, 2: {jackD, nineS}, 3: {aceH, tenC}, 0: {tenS, nineD}}
	p := Profile()
	p.Setup = []cg.SetupStep{cg.StepFunc(func(s *cg.State) error {
		for who, ids := range hold {
			for _, id := range ids {
				if err := s.Zones.Of(hands, who).Put(id, cg.AtTop); err != nil {
					return err
				}
			}
		}
		return nil
	})}
	p.Phases = p.Phases[1:] // the test supplies the hands, so there is nothing to deal
	e := p.Engine()
	s, _ := cg.NewState(p.Participants, 4, deck.Size(), 0) // seed 0 makes player 0 the dealer
	if st, err := e.StartMatch(s); err != nil || st != cg.InDeal {
		t.Fatalf("start: %v %v", st, err)
	}
	apply := func(a cg.Action) {
		t.Helper()
		if _, err := e.Apply(s, a); err != nil {
			t.Fatalf("%+v: %v", a, err)
		}
	}
	hearts := slices.Index(decks.FrenchSuits[:], decks.HeartsSuit)
	apply(cg.Action{Kind: cg.ActDeclare, Actor: 1, Arg: hearts})
	apply(cg.Action{Kind: cg.ActPlay, Actor: 1, Token: kingH}) // leads trump

	if legal := e.PhaseLegal(s, 2); len(legal) != 1 || legal[0].Token != jackD {
		t.Fatalf("the left bower is a heart, so it must follow: %+v", legal)
	}
	apply(cg.Action{Kind: cg.ActPlay, Actor: 2, Token: jackD})
	if legal := e.PhaseLegal(s, 3); len(legal) != 1 || legal[0].Token != aceH {
		t.Fatalf("player 3 holds a heart and must play it: %+v", legal)
	}
	apply(cg.Action{Kind: cg.ActPlay, Actor: 3, Token: aceH})
	if legal := e.PhaseLegal(s, 0); len(legal) != 2 {
		t.Fatalf("player 0 has no hearts and may play anything: %+v", legal)
	}
	apply(cg.Action{Kind: cg.ActPlay, Actor: 0, Token: tenS})

	if got := s.Zones.Of(won, 2).Len(); got != 4 { // partners 0 and 2 are team 0
		t.Errorf("the left bower should win the trick for its team, won zone has %d", got)
	}
	if s.Active[0] != 2 {
		t.Errorf("the winner leads next, active = %v", s.Active)
	}
}

func TestScoring(t *testing.T) {
	for tricks, want := range map[int][]int{5: {0, 2}, 4: {0, 1}, 3: {0, 1}, 2: {2, 0}} {
		p := Profile()
		s, _ := cg.NewState(p.Participants, 4, p.Deck.Size(), 0)
		p.Engine().StartMatch(s)
		cg.Set(s, makerKey, 1) // player 1 is a maker, so team 1 are the makers
		fill := func(team cg.PlayerOrder, n int) {
			z := s.Zones.Of(won, team)
			for i := range n {
				z.Put(cg.TokenID(int(team)*100+i), cg.AtTop)
			}
		}
		fill(1, tricks*4)
		fill(0, (5-tricks)*4)
		if got := score(s); !slices.Equal(got, want) {
			t.Errorf("makers took %d tricks: got %v, want %v", tricks, got, want)
		}
	}
}
