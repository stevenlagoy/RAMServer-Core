package cardgames

// Phase is one stretch of a deal with its own turn structure and rules.
type Phase struct {
	Name       string
	Kind       string
	Turn       TurnRule                      // Who acts now and next
	Actions    ActionRule                    // What an actor may do
	Effect     EffectRule                    // What an action changes
	Resolve    ResolutionRule                // Optional: settle a batch of actions (like a trick)
	Done       PhaseEnd                      // When to move to the next phase
	Describe   func(d Deck, a Action) string // Optional: text for an action. When "", the default will be used.
	PublicVars []PublicVar                   // Optional: state visible to every viewer while this phase runs
}

type TurnRule interface {
	Start(s *State)                // set s.Active when the phase begins
	Advance(s *State, last Action) // set s.Active after each action
}

type ActionRule interface {
	Legal(s *State, p PlayerOrder) []Action
}

type EffectRule interface {
	Apply(s *State, a Action) error
}

type ResolutionRule interface {
	Resolve(s *State) error
}

type PhaseEnd interface {
	Done(s *State) bool
}

type ActionFunc func(s *State, p PlayerOrder) []Action

func (f ActionFunc) Legal(s *State, p PlayerOrder) []Action { return f(s, p) }

type EffectFunc func(s *State, a Action) error

func (f EffectFunc) Apply(s *State, a Action) error { return f(s, a) }

type ResolveFunc func(s *State) error

func (f ResolveFunc) Resolve(s *State) error { return f(s) }

type EndFunc func(s *State) bool

func (f EndFunc) Done(s *State) bool { return f(s) }

// Filter narrows a list of candidate actions. Returns a new slice
type Filter func(s *State, p PlayerOrder, candidates []Action) []Action

// Chain builds an ActionRule from a base rule narrowed by each filter in order.
func Chain(base ActionRule, filters ...Filter) ActionRule {
	return ActionFunc(func(s *State, p PlayerOrder) []Action {
		c := base.Legal(s, p)
		for _, f := range filters {
			c = f(s, p, c)
		}
		return c
	})
}

// HandOf offers every token in the player's hand as a play
func HandOf(hands ZoneSpec) ActionRule {
	return ActionFunc(func(s *State, p PlayerOrder) []Action {
		ids := s.Zones.Of(hands, p).IDs()
		out := make([]Action, len(ids))
		for i, id := range ids {
			out[i] = Action{Kind: ActPlay, Actor: p, Token: id}
		}
		return out
	})
}

// RoundRobin starts with the player after the dealer and passes the turn around the table.
type RoundRobin struct{}

func (RoundRobin) Start(s *State) {
	s.Active = []PlayerOrder{s.next(s.Dealer)}
}

func (RoundRobin) Advance(s *State, last Action) {
	s.Active = []PlayerOrder{s.next(last.Actor)}
}
