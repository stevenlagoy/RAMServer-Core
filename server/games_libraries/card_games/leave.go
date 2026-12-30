package cardgames

import "slices"

// LeavePolicy is used to determine what happens when a player leaves in the middle of the match and does
// not reconnect. In general, either the player is removed and the game continues, or the match ends immediately.
type LeavePolicy interface {
	Leave(e Engine, s *State, p PlayerOrder) error
}

type leaveFunc func(e Engine, s *State, p PlayerOrder) error

func (f leaveFunc) Leave(e Engine, s *State, p PlayerOrder) error { return f(e, s, p) }

// ForfeitToOthers ends the match immediately, and every team except the leaving player's wins.
func ForfeitToOthers() LeavePolicy {
	return leaveFunc(func(e Engine, s *State, p PlayerOrder) error {
		s.markGone(p)
		s.forceEnd(s.teamsExcept(s.Teams[p]), "FORFEIT")
		return nil
	})
}

// EndByScore ends the match immediately, and whoever is the current winner according to the game rules
// is the winner of the match.
func EndByScore() LeavePolicy {
	return leaveFunc(func(e Engine, s *State, p PlayerOrder) error {
		s.markGone(p)
		s.forceEnd(e.ruleWinners(s), "PLAYER_LEFT")
		return nil
	})
}

// ContinueWithout removes the player from the game and moves everything in their associated zones into
// returnTo. Tokens in team zones stay in those zones. If fewer than Engine.MinPlayers remain, the remaining
// players win.
func ContinueWithout(returnTo ZoneSpec) LeavePolicy {
	return leaveFunc(func(e Engine, s *State, p PlayerOrder) error {
		dst := s.Zones.Of(returnTo, 0)
		for _, spec := range e.Zones {
			if spec.Scope != PerPlayer {
				continue
			}
			src := s.Zones.Of(spec, p)
			for src.Len() > 0 {
				if err := Move(src, AtTop, dst, AtTop); err != nil {
					return err
				}
			}
		}
		s.markGone(p)
		if s.seated() < max(e.MinPlayers, 1) {
			var winners []TeamOrder
			for team := range s.teamCount() {
				for q, t := range s.Teams {
					if int(t) == team && !s.isGone(PlayerOrder(q)) {
						winners = append(winners, TeamOrder(team))
						break
					}
				}
			}
			s.forceEnd(winners, "FORFEIT")
			return nil
		}
		if slices.Contains(s.Active, p) {
			s.Active = slices.DeleteFunc(slices.Clone(s.Active), func(q PlayerOrder) bool {
				return q == p
			})
			if len(s.Active) == 0 && s.Phase < len(e.Phases) {
				e.Phases[s.Phase].Turn.Advance(s, Action{Actor: p})
			}
		}
		return nil
	})
}
