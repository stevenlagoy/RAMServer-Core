package cardgames

import (
	"strings"
	"testing"
)

func miniProfile() Profile {
	return Profile{
		Name:         "mini",
		Participants: NPairs(2),
		Deck:         NewDeck(tokens24()...),
		Zones:        []ZoneSpec{hands, stock, trick, won},
		Setup:        []SetupStep{Fill(stock), Shuffle(stock), RotateDealer(), DealEach(stock, hands, All)},
		Phases: []Phase{
			TrickTaking(TrickZones{hands, trick, won}, TrickConfig{
				Follow:   MustFollow(Static(suitOf)),
				Strength: func(s *State, id, led TokenID) int { return int(id) % 6 },
			}),
		},
		Scoring:  Majority(won, 1),
		MatchEnd: FirstToScore(2),
	}
}

type card struct{ n string }

func (c card) Name() string   { return c.n }
func (c card) Symbol() string { return c.n }

func tokens24() []card {
	out := make([]card, 24)
	for i := range out {
		out[i] = card{string(rune('a' + i))}
	}
	return out
}

func TestValidateAcceptsAGoodProfile(t *testing.T) {
	if err := miniProfile().Validate(); err != nil {
		t.Fatal(err)
	}
	for seed := int64(0); seed < 20; seed++ {
		if err := PlayRandom(miniProfile(), 4, seed); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
	}
}

func TestValidateCatchesMistakes(t *testing.T) {
	tests := map[string]struct {
		edit func(*Profile)
		want string
	}{
		"no name":              {func(p *Profile) { p.Name = "" }, "Name"},
		"no phases":            {func(p *Profile) { p.Phases = nil }, "phase"},
		"empty deck":           {func(p *Profile) { p.Deck = Deck{} }, "deck"},
		"phase missing a rule": {func(p *Profile) { p.Phases = []Phase{{Name: "broken"}} }, "broken"},
		"deal too big": {func(p *Profile) {
			p.Setup = []SetupStep{Fill(stock), DealEach(stock, hands, Fixed(7))}
		}, "ran out"},
		"undeclared zone": {func(p *Profile) { p.Zones = []ZoneSpec{hands, trick, won} }, "panicked"},
	}
	for name, tt := range tests {
		p := miniProfile()
		tt.edit(&p)
		if err := p.Validate(); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error %v, want it to mention %q", name, err, tt.want)
		}
	}
}

func TestPlayRandomReportsAStuckPlayer(t *testing.T) {
	p := miniProfile()
	p.Phases[0].Actions = ActionFunc(func(*State, PlayerOrder) []Action { return nil })
	if err := PlayRandom(p, 4, 1); err == nil || !strings.Contains(err.Error(), "no legal action") {
		t.Errorf("got %v", err)
	}
}
