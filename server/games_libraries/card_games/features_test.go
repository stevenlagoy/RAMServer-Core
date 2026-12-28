package cardgames

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stevenlagoy/ramserver-core/server/game"
)

func TestDeckCodes(t *testing.T) {
	d := NewDeck(card{"a"}, card{"b"})
	if d.Code(0) != "a" || d.Code(5) != "" {
		t.Error("codes fall back to the symbol; unknown IDs have none")
	}
	if id, ok := d.ByCode("B"); !ok || id != 1 {
		t.Error("ByCode ignores case")
	}
	twice := Multiply(d, 2)
	if twice.Code(2) != "a#2" || twice.CheckCodes() != nil {
		t.Errorf("copies need distinct codes: %q", twice.Code(2))
	}
	if err := Concat(d, d).CheckCodes(); err == nil {
		t.Error("two identical decks share codes")
	}
	if err := NewDeck(card{"has space"}).CheckCodes(); err == nil {
		t.Error("codes may not contain spaces")
	}
}

func TestCodecWritesAndReadsActions(t *testing.T) {
	deck := NewDeck(card{"KS"}, card{"10H"})
	cd, err := newCodec(deck, map[ActionKind]KindSpec{ActCustom: {Name: "ask", Token: true, Arg: true}})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []Action{
		{Kind: ActPlay, Actor: 2, Token: 1}, {Kind: ActDeclare, Actor: 2, Arg: 3},
		{Kind: ActDeal, Actor: 2}, {Kind: ActResign, Actor: 2}, {Kind: ActCustom, Actor: 2, Token: 0, Arg: 1},
	} {
		text := cd.Encode(a)
		if back, err := cd.Decode(2, text); err != nil || back != a {
			t.Errorf("%q: %+v %v", text, back, err)
		}
	}
	if got := cd.Encode(Action{Kind: ActPlay, Token: 1}); got != "play 10H" {
		t.Errorf("canonical text: %q", got)
	}
	if a, err := cd.Decode(0, "  PLAY   ks "); err != nil || a.Token != 0 {
		t.Errorf("case and spacing are forgiven: %+v %v", a, err)
	}
	for _, bad := range []string{"", "juggle", "play", "play XX", "play KS extra", "declare x", "resign now"} {
		if _, err := cd.Decode(0, bad); !errors.Is(err, game.ErrMalformedAction) {
			t.Errorf("%q should be malformed, got %v", bad, err)
		}
	}
	if _, err := newCodec(deck, map[ActionKind]KindSpec{5: {Name: "x"}}); err == nil {
		t.Error("custom kinds below ActCustom are reserved")
	}
	if _, err := newCodec(deck, map[ActionKind]KindSpec{ActCustom: {Name: "play"}}); err == nil {
		t.Error("a custom kind may not reuse a built-in name")
	}
	if got := cd.describeDefault(Action{Kind: ActPlay, Token: 0}); got != "Play card" && !strings.HasPrefix(got, "Play ") {
		t.Errorf("default description: %q", got)
	}
}

// A three-player game with no teams: each turn a player discards a card. The first empty hand ends the deal.
func shedGame(leave LeavePolicy) (Engine, *State) {
	discard := Discard()
	e := Engine{
		Zones: []ZoneSpec{hands, stock, discard},
		Setup: []SetupStep{Fill(stock), Shuffle(stock), DealEach(stock, hands, Fixed(3))},
		Phases: []Phase{{
			Name: "shed", Turn: RoundRobin{}, Actions: HandOf(hands),
			Effect: EffectFunc(func(s *State, a Action) error {
				return Move(s.Zones.Of(hands, a.Actor), Specific(a.Token), s.Zones.Of(discard, 0), AtTop)
			}),
			Done: AnyHandEmpty(hands),
		}},
		AnyTime: []AnyTimeRule{Resign()}, OnLeave: leave, MinPlayers: 2,
		MatchEnd: SingleDeal(), Scoring: EmptiedHand(hands, 1),
	}
	s, _ := NewState(NPlayer(3), 3, 12, 0) // seed 0: seat 0 deals, so seat 1 acts first
	return e, s
}

func TestContinueWithoutSendsCardsBackAndSkipsTheSeat(t *testing.T) {
	e, s := shedGame(ContinueWithout(stock))
	if _, err := e.StartMatch(s); err != nil || s.Active[0] != 1 {
		t.Fatalf("start: %v active %v", err, s.Active)
	}
	before := s.Zones.Of(stock, 0).Len()
	if st, err := e.Leave(s, 1); err != nil || st != InDeal {
		t.Fatalf("leave: %v %v", st, err)
	}
	if got := s.Zones.Of(stock, 0).Len(); got != before+3 {
		t.Errorf("the leaver's three cards go back to the pool: %d -> %d", before, got)
	}
	if !s.isGone(1) || s.Active[0] != 2 {
		t.Fatalf("seat 1 is out and seat 2 acts next: gone=%v active=%v", s.Gone, s.Active)
	}
	if got := e.Legal(s, 1); len(got) != 0 {
		t.Errorf("a player who left has no actions: %+v", got)
	}
	play := e.PhaseLegal(s, 2)[0]
	if _, err := e.Apply(s, play); err != nil {
		t.Fatal(err)
	}
	if s.Active[0] != 0 {
		t.Errorf("the turn skips the empty seat: active %v", s.Active)
	}
	// a second departure leaves fewer players than the game needs, so the last one wins
	if st, err := e.Leave(s, 0); err != nil || st != MatchOver {
		t.Fatalf("second leave: %v %v", st, err)
	}
	if w := e.Winners(s); !slices.Equal(w, []TeamOrder{2}) || s.EndReason != "FORFEIT" {
		t.Errorf("winners %v reason %q", w, s.EndReason)
	}
}

func TestDefaultLeaveForfeitsToEveryoneElse(t *testing.T) {
	e, s := shedGame(nil)
	e.StartMatch(s)
	if st, err := e.Leave(s, 2); err != nil || st != MatchOver {
		t.Fatalf("%v %v", st, err)
	}
	if w := e.Winners(s); !slices.Equal(w, []TeamOrder{0, 1}) || s.EndReason != "FORFEIT" {
		t.Errorf("winners %v reason %q", w, s.EndReason)
	}
	if _, err := e.Apply(s, Action{Kind: ActResign, Actor: 0}); !errors.Is(err, ErrMatchOver) {
		t.Errorf("nothing happens after the match: %v", err)
	}
}

func TestResignIsLegalOutOfTurnAndEndsTheMatch(t *testing.T) {
	e, s := shedGame(nil)
	e.StartMatch(s)
	resign := Action{Kind: ActResign, Actor: 2} // seat 1 is active, seat 2 is not
	if !slices.Contains(e.Legal(s, 2), resign) || slices.Contains(e.PhaseLegal(s, 2), resign) {
		t.Fatal("resign is available out of turn, and is not part of the phase")
	}
	if st, err := e.Apply(s, resign); err != nil || st != MatchOver {
		t.Fatalf("%v %v", st, err)
	}
	if w := e.Winners(s); !slices.Equal(w, []TeamOrder{0, 1}) || s.EndReason != "RESIGNATION" {
		t.Errorf("winners %v reason %q", w, s.EndReason)
	}
	if !slices.Equal(s.Scores, []int{0, 0, 0}) {
		t.Errorf("the unfinished deal is not scored: %v", s.Scores)
	}
}

func TestDealPhaseNeedsTheDealer(t *testing.T) {
	e, s := shedGame(nil)
	e.Setup = []SetupStep{Fill(stock)}
	e.Phases = append([]Phase{DealPhase(Shuffle(stock), DealEach(stock, hands, Fixed(3)))}, e.Phases...)
	e.StartMatch(s)
	if !slices.Equal(s.Active, []PlayerOrder{0}) || s.Zones.Of(hands, 1).Len() != 0 {
		t.Fatalf("only the dealer may act and nothing is dealt yet: %v", s.Active)
	}
	if got := e.PhaseLegal(s, 1); len(got) != 0 {
		t.Errorf("a non-dealer cannot deal: %+v", got)
	}
	if _, err := e.Apply(s, Action{Kind: ActDeal, Actor: 0}); err != nil {
		t.Fatal(err)
	}
	if s.Zones.Of(hands, 1).Len() != 3 || s.Phase != 1 || s.Active[0] != 1 {
		t.Errorf("after the deal: hand %d phase %d active %v", s.Zones.Of(hands, 1).Len(), s.Phase, s.Active)
	}
}
