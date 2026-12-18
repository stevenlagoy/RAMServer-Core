package cardgames
package cardgames

import (
	"fmt"
	"math/rand"
)

const maxSmokeActions = 20000

// PlayRandom plays one whole match with random legal actions
func PlayRandom(p Profile, players int, seed int64) error {
	return safely(func() error {
		s, err := NewState(p.Participants, players, p.Deck.Size(), seed)
		if err != nil {
			return err
		}
		e, rng := p.Engine(), rand.New(rand.NewSource(seed))
		st, err := e.StartMatch(s)
		for actions := 0; st != MatchOver; {
			if err != nil {
				return err
			}
			if st == DealOver {
				st, err = e.NextDeal(s)
				continue
			}
			if actions++; actions > maxSmokeActions {
				return fmt.Errorf("the match did not finish within %d actions", maxSmokeActions)
			}
			if len(s.Active) == 0 {
				return fmt.Errorf("deal %d: nobody is active but the deal is not over", s.Deal)
			}
			who := s.Active[rng.Intn(len(s.Active))]
			legal := e.Legal(s, who)
			if len(legal) == 0 {
				return fmt.Errorf("deal %d, phase %q: player %d is active with no legal action", s.Deal, p.Phases[s.Phase].Name, who)
			}
			next := s.Clone()
			if st, err = e.Apply(next, legal[rng.Intn(len(legal))]); err == nil {
				s = next
			}
		}
		if len(e.Winners(s)) == 0 {
			return fmt.Errorf("the match ended with no winner (scores %v)", s.Scores)
		}
		return nil
	})
}
