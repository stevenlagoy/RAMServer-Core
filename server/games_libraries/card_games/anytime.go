package cardgames

// AnyTimeRule is an action which a player may perform when it is not their turn. This could include
// resigning, jumping in, or instant actions, when those are allowed by the game rules. The rule's Actions
// decide who may take it and when. After it runs, the engine checks whether the current phase or deal
// has ended but does not advance the turn, so a rule that changes whose turn it is must set State.Active itself.
type AnyTimeRule struct {
	Name     string
	Actions  ActionRule
	Effect   EffectRule
	Describe func(d Deck, a Action) string // optional
}

// Resign allows any player in the match to concede at any time. The match ends and every team except
// the resigning player's own team wins. A ruleset with different rules or resignation behavior should
// create its own AnyTimeRule for resignation.
func Resign() AnyTimeRule {
	return AnyTimeRule{
		Name: "resign",
		Actions: ActionFunc(func(s *State, p PlayerOrder) []Action {
			return []Action{{Kind: ActResign, Actor: p}}
		}),
		Effect: EffectFunc(func(s *State, a Action) error {
			s.forceEnd(s.teamsExcept(s.Teams[a.Actor]), "RESIGNATION")
			return nil
		}),
	}
}
