package cardgames

import "fmt"

// Prepare the start of one deal. No player decisions are involved, given one state always produces the same result
type SetupStep interface {
	Apply(s *State) error
}

// What are you doing, step func?
type StepFunc func(s *State) error

func (f StepFunc) Apply(s *State) error { return f(s) }

// How many tokens a step moves. Negative when all remain
type Count func(s *State) (int, error)

func Fixed(n int) Count { return func(*State) (int, error) { return n, nil } }

var All = Fixed(-1)

// Picks a number from the player count
func ByPlayerCount(byPlayers map[int]int) Count {
	return func(s *State) (int, error) {
		n, ok := byPlayers[s.Players]
		if !ok {
			return 0, fmt.Errorf("no count defined for %d players", s.Players)
		}
		return n, nil
	}
}

func Fill(into ZoneSpec) SetupStep {
	return StepFunc(func(s *State) error {
		z := s.Zones.Of(into, 0)
		for id := range s.TokenCount {
			if err := z.Put(TokenID(id), AtTop); err != nil {
				return err
			}
		}
		return nil
	})
}

// Randomizes every zone instance. Access rules apply and shuffles are done out-of-place
func Shuffle(zone ZoneSpec) SetupStep {
	return StepFunc(func(s *State) error {
		for _, z := range s.Zones.All(zone) {
			ids := make([]TokenID, 0, z.Len())
			for z.Len() > 0 {
				id, err := z.Take(AtTop)
				if err != nil {
					return err
				}
				ids = append(ids, id)
			}
			ShuffleSlice(ids, s.nextSeed())
			for _, id := range ids {
				if err := z.Put(id, AtTop); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// Passes deal to next player
func RotateDealer() StepFunc {
	return func(s *State) error {
		if s.Deal > 0 {
			s.Dealer = s.next(s.Dealer)
		}
		return nil
	}
}

// Deals one token at a time until every player has n tokens. Negative n means until the source is empty
func DealEach(from, to ZoneSpec, n Count) SetupStep {
	return StepFunc(func(s *State) error {
		if from.Scope != Shared || to.Scope != PerPlayer {
			return fmt.Errorf("DealEach: needs a shared source and a per-player target")
		}
		count, err := n(s)
		if err != nil {
			return fmt.Errorf("DealEach: %w", err)
		}
		src, p := s.Zones.Of(from, 0), s.next(s.Dealer)
		for dealt := 0; count < 0 || dealt < count*s.Players; dealt++ {
			if src.Len() == 0 {
				if count < 0 {
					return nil
				}
				return fmt.Errorf("DealEach: %q ran out of tokens after %d", from.Name, dealt)
			}
			if err := Move(src, AtTop, s.Zones.Of(to, p), AtTop); err != nil {
				return err
			}
			p = s.next(p)
		}
		return nil
	})
}

func Transfer(from, to ZoneSpec, n Count) SetupStep {
	return StepFunc(func(s *State) error {
		if from.Scope != Shared || to.Scope != Shared {
			return fmt.Errorf("Transfer: both zones must be shared")
		}
		count, err := n(s)
		if err != nil {
			return fmt.Errorf("Transfer: %w", err)
		}
		src, dst := s.Zones.Of(from, 0), s.Zones.Of(to, 0)
		for moved := 0; count < 0 || moved < count; moved++ {
			if src.Len() == 0 {
				if count < 0 {
					return nil
				}
				return fmt.Errorf("Transfer: %q ran out of tokens after %d", from.Name, moved)
			}
			if err := Move(src, AtTop, dst, AtTop); err != nil {
				return err
			}
		}
		return nil
	})
}
