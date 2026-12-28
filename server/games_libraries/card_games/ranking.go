package cardgames

type Ranking interface {
	Strength(s *State, id TokenID) int // higher beats lower
}
