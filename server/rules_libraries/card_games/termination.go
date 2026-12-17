package cardgames

// Question about the current state
type Cond func(s *State) bool

func AnyOf(cs ...Cond) Cond {
	return func(s *State) bool {
		for _, c := range cs {
			if c(s) {
				return true
			}
		}
		return false
	}
}

func AllOf(cs ...Cond) Cond {
	return func(s *State) bool {
		for _, c := range cs {
			if !c(s) {
				return false
			}
		}
		return true
	}
}

func Not(c Cond) Cond { return func(s *State) bool { return !c(s) } }

// Condition for every instance of the zone being empty
func ZoneEmpty(zone ZoneSpec) Cond {
	return func(s *State) bool {
		for _, z := range s.Zones.All(zone) {
			if z.Len() > 0 {
				return false
			}
		}
		return true
	}
}

// Condition for when some player has shed everything from their hand
func AnyHandEmpty(hands ZoneSpec) Cond {
	return func(s *State) bool {
		for _, z := range s.Zones.All(hands) {
			if z.Len() == 0 {
				return true
			}
		}
		return false
	}
}

// Condition for when at most one player is holding tokens
func OneHandLeft(hands ZoneSpec) Cond {
	return func(s *State) bool {
		holding := 0
		for _, z := range s.Zones.All(hands) {
			if z.Len() > 0 {
				holding++
			}
		}
		return holding <= 1
	}
}

// Condition for a variable being set by an action
func Flag(k Key[bool]) Cond {
	return func(s *State) bool { v, _ := Get(s, k); return v }
}

type Direction uint8

const (
	HighestWins Direction = iota
	LowestWins
)

// Decides when a deal should stop and who won it
type MatchEndRule interface {
	Over(s *State) bool
	Winners(s *State) []TeamOrder
}

type scoreMatch struct {
	limit int // match ends when a team reaches this score; 0 to disable
	deals int // match ends after this many deals; 0 to disable
	dir   Direction
}

func (m scoreMatch) Over(s *State) bool {
	if m.deals > 0 && s.Deal+1 >= m.deals {
		return true
	}
	if m.limit > 0 {
		for _, sc := range s.Scores {
			if sc >= m.limit {
				return true
			}
		}
	}
	return false
}

func (m scoreMatch) Winners(s *State) []TeamOrder { return leaders(s.Scores, m.dir) }

var _ MatchEndRule = scoreMatch{}

// Ends the match when a team reaches n points, highest wins
func FirstToScore(n int) MatchEndRule { return scoreMatch{limit: n} }

// Ends the match when a team reaches n points, dir says whether highest or lowest wins
func ScoreLimit(n int, dir Direction) MatchEndRule { return scoreMatch{limit: n, dir: dir} }

// Ends the match after n ndeals
func FixedDeals(n int, dir Direction) MatchEndRule { return scoreMatch{deals: n, dir: dir} }

// Only one deal in the complete match, highest score wins
func SingleDeal() MatchEndRule { return FixedDeals(1, HighestWins) }

func leaders(scores []int, dir Direction) []TeamOrder {
	if len(scores) == 0 {
		return nil
	}
	best := scores[0]
	for _, v := range scores {
		if (dir == HighestWins && v > best) || (dir == LowestWins && v < best) {
			best = v
		}
	}
	var out []TeamOrder
	for t, v := range scores {
		if v == best {
			out = append(out, TeamOrder(t))
		}
	}
	return out
}
