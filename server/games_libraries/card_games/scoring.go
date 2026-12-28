package cardgames

// Turn a complete deal into points for teams
type ScoringRule interface {
	Score(s *State) []int
}

type ScoreFunc func(s *State) []int

func (f ScoreFunc) Score(s *State) []int { return f(s) }

func teamTokens(s *State, zone ZoneSpec) [][]TokenID {
	out := make([][]TokenID, s.teamCount())
	for _, z := range s.Zones.All(zone) {
		if len(z.Owners) == 0 {
			continue
		}
		t := s.Teams[z.Owners[0]]
		out[t] = append(out[t], z.IDs()...)
	}
	return out
}

func ScoreByZone(zone ZoneSpec, value func(TokenID) int) ScoringRule {
	return ScoreFunc(func(s *State) []int {
		out := make([]int, s.teamCount())
		for t, ids := range teamTokens(s, zone) {
			for _, id := range ids {
				out[t] += value(id)
			}
		}
		return out
	})
}

// Award points to the team holding strictly the most tokens in a zone. Ties award none
func Majority(zone ZoneSpec, award int) ScoringRule {
	return ScoreFunc(func(s *State) []int {
		out := make([]int, s.teamCount())
		best, winner, tied := 0, -1, false
		for t, ids := range teamTokens(s, zone) {
			switch n := len(ids); {
			case n > best:
				best, winner, tied = n, t, false
			case n == best:
				tied = true
			}
		}
		if winner >= 0 && !tied {
			out[winner] = award
		}
		return out
	})
}

// Award points to each team that has a player with an empty hand
func EmptiedHand(hands ZoneSpec, award int) ScoringRule {
	return ScoreFunc(func(s *State) []int {
		out := make([]int, s.teamCount())
		for _, z := range s.Zones.All(hands) {
			if z.Len() == 0 && len(z.Owners) > 0 {
				out[s.Teams[z.Owners[0]]] = award
			}
		}
		return out
	})
}

// Add the results of several rules
func SumOf(rules ...ScoringRule) ScoringRule {
	return ScoreFunc(func(s *State) []int {
		out := make([]int, s.teamCount())
		for _, r := range rules {
			for t, v := range r.Score(s) {
				out[t] += v
			}
		}
		return out
	})
}
