package decks

import (
	"math/rand"
	"testing"

	cg "github.com/stevenlagoy/ramserver-core/server/games_libraries/card_games"
)

func TestDeckSizesAndOrder(t *testing.T) {
	sizes := map[string]int{
		"full":     FullFrench().Size(),
		"jokers":   FullFrenchPlusJokers().Size(),
		"euchre":   StrippedFrench().Size(),
		"piquet":   FrenchFrom(7).Size(),
		"pinochle": cg.Multiply(StrippedFrench(), 2).Size(),
	}
	want := map[string]int{"full": 52, "jokers": 54, "euchre": 24, "piquet": 32, "pinochle": 48}
	for k, v := range want {
		if sizes[k] != v {
			t.Errorf("%s deck has %d cards, want %d", k, sizes[k], v)
		}
	}
	d := FullFrench()
	if d.Name(0) != "ace of spades" || (d.Symbol(0) != "A♠" && d.Symbol(0) != "A♤") || (d.Symbol(51) != "K♣" && d.Symbol(51) != "K♧") {
		t.Errorf("first and last cards: %q %q %q", d.Name(0), d.Symbol(0), d.Symbol(51))
	}
	j := FullFrenchPlusJokers()
	if j.Name(52) != "red joker" || j.Symbol(53) != "Jk☆" {
		t.Errorf("jokers: %q %q", j.Name(52), j.Symbol(53))
	}
}

func TestEuchreDeckContents(t *testing.T) {
	d := StrippedFrench()
	rank := RankOf(d, false)
	for id := range d.Size() {
		if n := rank(cg.TokenID(id)); n != 1 && n < 9 {
			t.Fatalf("rank %d should not be in the stripped deck", n)
		}
	}
	// ace high versus ace low is the game's choice, made by picking the function
	ace := cg.TokenID(0)
	if RankOf(d, false)(ace) != 1 || RankOf(d, true)(ace) != 14 {
		t.Error("ace should be 1 low and 14 high")
	}
	if d.Name(ace) != "ace of spades" {
		t.Errorf("first token: %q", d.Name(ace))
	}
}

func TestAccessorsHandleJokersAndBadIDs(t *testing.T) {
	d := FullFrenchPlusJokers()
	joker := cg.TokenID(52)
	if SuitOf(d)(joker) == SpadesSuit || RankOf(d, true)(joker) != 0 {
		t.Error("a joker has no suit and rank 0")
	}
	if _, ok := cg.Attr[FrenchSuitedCard](d, joker); ok {
		t.Error("a joker is not a suited card")
	}
	if _, ok := cg.Attr[FrenchSuitedCard](d, -1); ok {
		t.Error("negative ID must not panic")
	}
	if _, ok := cg.Attr[FrenchSuitedCard](d, 999); ok {
		t.Error("out-of-range ID must not panic")
	}
	if d.Name(999) != "" {
		t.Error("unknown ID has no name")
	}
}

// The real French deck drives a full Euchre-style deal through the engine, with no generics outside construction.
func TestFrenchDeckPlaysThroughTheEngine(t *testing.T) {
	deck := StrippedFrench()
	suit, rank := SuitOf(deck), RankOf(deck, true)
	trump := HeartsSuit
	strength := func(s *cg.State, id, led cg.TokenID) int {
		switch {
		case suit(id) == trump:
			return 200 + rank(id)
		case suit(id) == suit(led):
			return 100 + rank(id)
		}
		return 0
	}
	hands, stock, kitty, trick, won := cg.Hand(), cg.Stock(), cg.Kitty(), cg.Trick(), cg.Won()
	e := cg.Engine{
		Zones: []cg.ZoneSpec{hands, stock, kitty, trick, won},
		Setup: []cg.SetupStep{
			cg.Fill(stock), cg.Shuffle(stock), cg.RotateDealer(),
			cg.DealEach(stock, hands, cg.Fixed(5)), cg.Transfer(stock, kitty, cg.All),
		},
		Phases: []cg.Phase{cg.TrickTaking(
			cg.TrickZones{Hands: hands, Trick: trick, Won: won},
			cg.TrickConfig{Follow: cg.MustFollow(cg.Static(suit)), Strength: strength},
		)},
		Scoring:  cg.Majority(won, 1),
		MatchEnd: cg.FirstToScore(3),
	}
	rng := rand.New(rand.NewSource(8))
	for game := 0; game < 40; game++ {
		s, err := cg.NewState(cg.NPairs(2), 4, deck.Size(), int64(game))
		if err != nil {
			t.Fatal(err)
		}
		st, err := e.StartMatch(s)
		for deals := 0; st != cg.MatchOver; {
			if err != nil {
				t.Fatal(err)
			}
			if st == cg.DealOver {
				if deals++; deals > 100 {
					t.Fatal("match never ended")
				}
				if got := s.Zones.Of(kitty, 0).Len(); got != 4 {
					t.Fatalf("kitty holds %d", got)
				}
				st, err = e.NextDeal(s)
				continue
			}
			legal := e.Legal(s, s.Active[0])
			if len(legal) == 0 {
				t.Fatal("active player has no legal action")
			}
			st, err = e.Apply(s, legal[rng.Intn(len(legal))])
		}
		if w := e.Winners(s); len(w) == 0 || s.Scores[w[0]] != 3 {
			t.Fatalf("winners %v, scores %v", w, s.Scores)
		}
	}
}
