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
	Follow   ActionFilter // Optional: restrict legal plays
	Strength Strength
}

func TrickTaking(z TrickZones, cfg TrickConfig) Phase {
	if cfg.Strength == nil {
		panic("TrickTaking: Strength is required")
	}
	var filters []ActionFilter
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
		Done:    HandsEmpty(z.Hands),
	}
}

func MustFollow[S comparable](suitOf func(TokenID) S) ActionFilter {
	return func(s *State, p PlayerOrder, c []Action) []Action {
		plays, _ := Get(s, trickPlays)
		if len(plays) == 0 {
			return c
		}
		led := suitOf(plays[0].Token)
		var following []Action
		for _, a := range c {
			if suitOf(a.Token) == led {
				following = append(following, a)
			}
		}
		if len(following) == 0 {
			return c
		}
		return following
	}
}

func Static[S comparable](suitOf func(TokenID) S) func(TokenID) S {
	return suitOf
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
