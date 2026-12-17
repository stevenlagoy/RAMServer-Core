package cardgames

// What sort of action this is
type ActionKind uint8

const (
	ActPlay ActionKind = iota + 1
	ActDeclare
)

type Action struct {
	Kind   ActionKind // Play, Draw, Request, Pass, Declare
	Actor  PlayerOrder
	Token  TokenID
	Target int // Other player or nil
	Arg    int // Rank asked for, trump declared, etc
}

// Stretch of a deal with its own turn structure and rules
type Phase struct {
	Name    string
	Kind    string
	Turn    TurnRule       // Who acts now and next
	Actions ActionRule     // What an actor may do
	Effect  EffectRule     // What an action changes
	Resolve ResolutionRule // Optional: settle a batch of actions (like a trick)
	Done    PhaseEnd       // When to move to the next phase
}

type TurnRule interface {
	Start(s *State)
	Advance(s *State, last Action)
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

// Narrow a list of candidate actions. Returns a new slice
type ActionFilter func(s *State, p PlayerOrder, candidates []Action) []Action

func Chain(base ActionRule, filters ...ActionFilter) ActionRule {
	return ActionFunc(func(s *State, p PlayerOrder) []Action {
		c := base.Legal(s, p)
		for _, f := range filters {
			c = f(s, p, c)
		}
		return c
	})
}

// Offer every token in the player's hand as a play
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

// Start with the player after the dealer and take turns around the table
type RoundRobin struct{}

func (RoundRobin) Start(s *State) {
	s.Active = []PlayerOrder{s.next(s.Dealer)}
}

func (RoundRobin) Advance(s *State, last Action) {
	s.Active = []PlayerOrder{s.next(last.Actor)}
}

// Ends a phase when every hands is empty
func HandsEmpty(hands ZoneSpec) PhaseEnd {
	return EndFunc(func(s *State) bool {
		for _, h := range s.Zones.All(hands) {
			if h.Len() > 0 {
				return false
			}
		}
		return true
	})
}
