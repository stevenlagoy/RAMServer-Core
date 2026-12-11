package cardgames

/* Portion of a game using a fixed set of tokens, allowing one mechanic using one turn rule. */
type Phase struct {
	Name    string
	Kind    string         // Taxonomy label for logs
	Turn    TurnRule       // Who acts now and next
	Actions ActionRule     // Enumerate legal actions
	Effect  EffectRule     // State change per action
	Resolve ResolutionRule // After a trick completes
	Done    PhaseEnd       // When to advance to next stage
}

type TurnRule interface {
	Start(s *State)
	Advance(s *State, last Action)
}

type ActionRule interface {
	Legal(s *State, player int) []Action
}

type ActionFunc func(s *State, player int) []Action

type EffectRule interface {
	Apply(s *State, a Action)
}

type ResolutionRule interface {
	Resolve(s *State)
}

type PhaseEnd interface {
	Done(s *State)
}

func TrickTaking(z TrickZones, cfg TrickConfig) Phase {
	return Phase{
		Name:    "trick-taking",
		Kind:    "trick-taking",
		Turn:    leadThenClockwise(cfg.Lead),
		Actions: Chain(HandOf(z.Hands), cfg.Follow),
		Effect:  PlayTo(z.Trick),
		Resolve: WhenAllPlayed(z.Trick, cfg.Winner, z.Won),
		Done:    HandsEmpty(z.Hands),
	}
}

/* */
type Mechanic interface{}

type Filter func(s *State, player Order, c []Action) []Action

type FollowRule Filter

func FollowSuit(deck Deck) Filter {
	return func(s *State, player Order, c []Action) []Action {
		// use Attr[FrenchSuitedCard](deck, id)
		return []Action{}
	}
}

func PlayAnything(deck Deck) Filter {
	return func(_ *State, _ Order, c []Action) []Action {
		return c
	}
}

type LeadRule Filter

func WinnerLeads() Filter {
	return func(s *State, player Order, c []Action) []Action {
		return []Action{}
	}
}

func LoserLeads() Filter {
	return func(s *State, player Order, c []Action) []Action {
		return []Action{}
	}
}

func MostRecentLeads() Filter {
	return func(s *State, player Order, c []Action) []Action {
		return []Action{}
	}
}

type TrickWinnerRule string

var (
	HighestValueWins TrickWinnerRule = "highest value wins"
	LowestValueWins  TrickWinnerRule = "lowest value wins"
)

type Contract string

var (
	BidContract Contract = "bid"
	NoContract  Contract = "none"
)

type TrickTakingMechanic struct {
	TrumpSource     any
	FollowRule      FollowRule
	LeadRule        LeadRule
	TrickWinnerRule TrickWinnerRule
	Contract        Contract
}

type MatchCriterion string

var (
	RanksMatch MatchCriterion = "ranks match"
	SuitsMatch MatchCriterion = "suits match"
)

type StuckBehavior interface {
	DoStuckBehavior()
}

type SearchFromZone struct {
	Zone Zone
}

func (s SearchFromZone) DoStuckBehavior() {}

type Shout struct {
	Trigger func(any) bool
	Phrase  string
}

type Shedding struct {
	MatchCriteria []MatchCriterion
	StuckBehavior StuckBehavior
	SpecialTokens any
	Shouts        []Shout
}

type CombinationType string

var (
	SingleCombination CombinationType = "single"
	PairCombination   CombinationType = "pair"
	RunCombination    CombinationType = "run"
)

type Beating struct {
	CombinationTypes CombinationType
	PassAllowed      bool
}

type Adding struct {
	RunningTotal int
	Limit        int
}

type War struct {
	SimultaneousReveal bool
	HigherWins         bool
}

type MeldType string

var (
	Set MeldType = "set"
	Run MeldType = "run"
)

type DrawDiscard struct {
	DrawSource         Zone
	DiscardRequirement func(any) bool
	MeldTypes          []MeldType
	Layoff             any
	GoingOutCondition  func(any) bool
}

type PassDirection string

var (
	FixedClockwise        PassDirection = "fixed clockwise"
	FixedCounterClockwise PassDirection = "fixed counter-clockwise"
	Rotating              PassDirection = "rotating"
)

type Passing struct {
	Direction    PassDirection
	Count        int
	Simultaneous bool
}

type RequestForm string

var (
	RequestRankFromPlayer RequestForm = "rank from player"
	RequestSuitFromPlayer RequestForm = "suit from player"
	RequestCardFromPlayer RequestForm = "card from player"
	RequestRankFromTable  RequestForm = "rank from table"
	RequestSuitFromTable  RequestForm = "suit from table"
	RequestCardFromTable  RequestForm = "card from table"
)

type FailureFallback interface {
	Fallback() (regainTurn bool) // Returns true when the player should regain their turn after completing the fallback
}

type FailureDrawFromZone struct {
	Zone Zone
}

func (f FailureDrawFromZone) Fallback() (regainTurn bool) {

}

var _ FailureFallback = FailureDrawFromZone{}

type FailureSearchFromZone struct {
	Zone   Zone
	Target TokenID
}

func (f FailureSearchFromZone) Fallback() (regainTurn bool) {

}

var _ FailureFallback = FailureSearchFromZone{}

type Request struct {
	RequestForm       RequestForm
	ContinueOnSuccess bool
	FailureFallback   FailureFallback
}

type Fishing struct {
	CaptureByMatch bool
	CaptureBySum   bool
	TableZone      Zone
	SweepBonus     any
}

type Building struct {
	BuildRules       func(any, any) bool
	Foundations      any
	RecycleCondition func(any) bool
}

type Vying struct {
	BettingStructure any
	RevealSchedule   any
	FoldAllowed      bool
}

type Showdown struct {
	HandRankings any
	TieBreaker   any
}

/* */
type TurnRule interface{}

/* */
type LegalityRule interface{}

/* */
type ResolutionRule interface{}
