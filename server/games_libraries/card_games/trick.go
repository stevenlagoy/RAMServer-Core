package cardgames

import (
	"slices"
)

// Zones a trick-taking phase uses
type TrickZones struct{ Hands, Trick, Won ZoneSpec }

// Who played which token in the current trick
type TrickPlay struct {
	Player PlayerOrder
	Token  TokenID
}

var (
	trickPlays  = NewKey[[]TrickPlay]("trick.plays")
	trickLeader = NewKey[PlayerOrder]("trick.leader")
)

// Ranks one token within a trick. Highest strength wins and earlier plays win ties.
type Strength func(s *State, id, led TokenID) int

type TrickConfig struct {
	Follow   Filter // Optional: restrict legal plays
	Strength Strength
}

// TrickTaking is a mechanic: a constructor which fills in every hook of a Phase.
func TrickTaking(z TrickZones, cfg TrickConfig) Phase {
	if cfg.Strength == nil {
		panic("TrickTaking: Strength is required") // a profile mistake, caught when the profile is built
	}
	var filters []Filter
	if cfg.Follow != nil {
		filters = append(filters, cfg.Follow)
	}
	return Phase{
		Name:    "trick-taking",
		Kind:    "trick-taking",
		Turn:    trickTurn{},
		Actions: Chain(HandOf(z.Hands), filters...),
		Effect:  playToTrick(z),
		Resolve: resolveTrick(z, cfg.Strength),
		Done:    ZoneEmpty(z.Hands),
		PublicVars: []PublicVar{
			{Name: "trick", Value: func(s *State, d Deck) (any, bool) {
				plays, _ := Get(s, trickPlays)
				out := make([]map[string]any, len(plays))
				for i, p := range plays {
					out[i] = map[string]any{"seat": int(p.Player), "card": d.Code(p.Token)}
				}
				return out, true
			}},
			{Name: "leader", Value: func(s *State, _ Deck) (any, bool) {
				l, ok := Get(s, trickLeader)
				return int(l), ok
			}},
		},
	}
}

func MustFollow[S comparable](suitOf func(s *State, id TokenID) S) Filter {
	return func(s *State, p PlayerOrder, c []Action) []Action {
		plays, _ := Get(s, trickPlays)
		if len(plays) == 0 {
			return c
		}
		led := suitOf(s, plays[0].Token)
		var following []Action
		for _, a := range c {
			if suitOf(s, a.Token) == led {
				following = append(following, a)
			}
		}
		if len(following) == 0 {
			return c
		}
		return following
	}
}

// Play after dealer leads first trick, and winners lead after that
type trickTurn struct{}

func (trickTurn) Start(s *State) {
	first := s.next(s.Dealer)
	Set(s, trickLeader, first)
	Set(s, trickPlays, []TrickPlay(nil))
	s.Active = []PlayerOrder{first}
}

func (trickTurn) Advance(s *State, last Action) {
	if plays, _ := Get(s, trickPlays); len(plays) == 0 { // a trick just finished
		leader, _ := Get(s, trickLeader)
		s.Active = []PlayerOrder{leader}
		return
	}
	s.Active = []PlayerOrder{s.next(last.Actor)}
}

func playToTrick(z TrickZones) EffectRule {
	return EffectFunc(func(s *State, a Action) error {
		err := Move(s.Zones.Of(z.Hands, a.Actor), Specific(a.Token), s.Zones.Of(z.Trick, 0), AtTop)
		if err != nil {
			return err
		}
		plays, _ := Get(s, trickPlays)
		Set(s, trickPlays, append(slices.Clip(plays), TrickPlay{a.Actor, a.Token})) // copy on write
		return nil
	})
}

func resolveTrick(z TrickZones, strength Strength) ResolutionRule {
	return ResolveFunc(func(s *State) error {
		plays, _ := Get(s, trickPlays)
		if len(plays) < s.Players {
			return nil
		}
		led := plays[0].Token
		winner, best := plays[0].Player, strength(s, led, led)
		for _, p := range plays[1:] {
			if v := strength(s, p.Token, led); v > best {
				winner, best = p.Player, v
			}
		}
		trick, won := s.Zones.Of(z.Trick, 0), s.Zones.Of(z.Won, winner)
		for _, p := range plays {
			if err := Move(trick, Specific(p.Token), won, AtTop); err != nil {
				return err
			}
		}
		Set(s, trickPlays, []TrickPlay(nil))
		Set(s, trickLeader, winner)
		return nil
	})
}

// Static adapts a suit function that ignores the state, such as decks.SuitOf.
func Static[S comparable](f func(TokenID) S) func(*State, TokenID) S {
	return func(_ *State, id TokenID) S { return f(id) }
}
