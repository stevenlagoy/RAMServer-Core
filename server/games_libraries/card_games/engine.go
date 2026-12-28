package cardgames

import (
	"errors"
	"fmt"
	"slices"
)

var (
	ErrIllegal   = errors.New("cardgames: action is not legal now")
	ErrMatchOver = errors.New("cardgames: the match is over")
)

type Status uint8

const (
	InDeal    Status = iota // play continues
	DealOver                // deal was scored, call NextDeal to continue
	MatchOver               // the final deal was scored, see Winners
)

// Run a complete match of deals make of setup and phases, then scoring, until the match ends.
// Holds rules only, match data is held in State
type Engine struct {
	Zones      []ZoneSpec
	Setup      []SetupStep
	Phases     []Phase
	DealEnd    Cond         // Optional: ends the deal from any phase. nil means "after the last phase"
	Scoring    ScoringRule  // Optional: nil scores nothing
	MatchEnd   MatchEndRule // Optional: nil means a single deal
	AnyTime    []AnyTimeRule
	OnLeave    LeavePolicy // Optional: nil means ForfeitToOthers
	MinPlayers int         // fewest number of players with which a match can continue
}

// StartMatch zeroes the scores and start the first deal
func (e Engine) StartMatch(s *State) (Status, error) {
	s.Scores = make([]int, s.teamCount())
	s.LastDeal = nil
	s.Deal = 0
	return e.startDeal(s)
}

// NextDeal starts the next deal after a DealOver
func (e Engine) NextDeal(s *State) (Status, error) {
	if e.matchOver(s) {
		return MatchOver, ErrMatchOver
	}
	s.Deal++
	return e.startDeal(s)
}

func (e Engine) startDeal(s *State) (Status, error) {
	if err := s.StartDeal(e.Zones, e.Setup); err != nil {
		return InDeal, err
	}
	s.Vars = nil
	return e.after(s, e.enter(s, 0))
}

// after decides whether a deal has ended, calculates scores, and reports status
func (e Engine) after(s *State, phasesDone bool) (Status, error) {
	if s.Ended {
		s.Active = nil
		return MatchOver, nil
	}
	if !phasesDone && (e.DealEnd == nil || !e.DealEnd(s)) {
		return InDeal, nil
	}
	s.Active = nil
	delta := make([]int, s.teamCount())
	if e.Scoring != nil {
		delta = e.Scoring.Score(s)
		if len(delta) != len(s.Scores) {
			return InDeal, fmt.Errorf("scoring returned %d scores for %d teams", len(delta), len(s.Scores))
		}
	}
	s.LastDeal = delta
	for t, v := range delta {
		s.Scores[t] += v
	}
	if e.matchOver(s) {
		s.Ended, s.EndReason, s.EndWinners = true, "MATCH_COMPLETE", e.ruleWinners(s)
		return MatchOver, nil
	}
	return DealOver, nil
}

func (e Engine) matchOver(s *State) bool { return e.MatchEnd == nil || e.MatchEnd.Over(s) }

func (e Engine) ruleWinners(s *State) []TeamOrder {
	if e.MatchEnd == nil {
		return leaders(s.Scores, HighestWins)
	}
	return e.MatchEnd.Winners(s)
}

// Winners lists the winning teams once the match is over.
func (e Engine) Winners(s *State) []TeamOrder {
	if s.Ended {
		return s.EndWinners
	}
	return e.ruleWinners(s)
}

// Move to phase i and skip any complete phases
func (e Engine) enter(s *State, i int) (dealOver bool) {
	for ; i < len(e.Phases); i++ {
		s.Phase = i
		e.Phases[i].Turn.Start(s)
		if !e.Phases[i].Done.Done(s) {
			return false
		}
	}
	s.Active = nil
	return true
}

// PhaseLegal lists what p may do as part of the current phase
func (e Engine) PhaseLegal(s *State, p PlayerOrder) []Action {
	if s.Ended || s.isGone(p) || s.Phase >= len(e.Phases) || !slices.Contains(s.Active, p) {
		return nil
	}
	return e.Phases[s.Phase].Actions.Legal(s, p)
}

// Legal lists what player p may do now. This is the source for LegalActions and Validate.
func (e Engine) Legal(s *State, p PlayerOrder) []Action {
	if s.Ended || s.isGone(p) {
		return nil
	}
	out := e.PhaseLegal(s, p)
	for _, r := range e.AnyTime {
		out = append(out, r.Actions.Legal(s, p)...)
	}
	return out
}

// Apply validates a and applies a to s. Callers should pass a clone of the state and discard if an error
// is returned, since s may be partly changed in this case.
func (e Engine) Apply(s *State, a Action) (Status, error) {
	if s.Ended {
		return MatchOver, ErrMatchOver
	}
	if slices.Contains(e.PhaseLegal(s, a.Actor), a) {
		return e.applyPhase(s, a)
	}
	if !s.isGone(a.Actor) {
		for _, r := range e.AnyTime {
			if slices.Contains(r.Actions.Legal(s, a.Actor), a) {
				return e.applyAnyTime(s, r, a)
			}
		}
	}
	return InDeal, ErrIllegal
}

func (e Engine) applyPhase(s *State, a Action) (Status, error) {
	p := e.Phases[s.Phase]
	if err := p.Effect.Apply(s, a); err != nil {
		return InDeal, err
	}
	if p.Resolve != nil {
		if err := p.Resolve.Resolve(s); err != nil {
			return InDeal, err
		}
	}
	s.Last, s.HasLast = a, true
	p.Turn.Advance(s, a) // after Resolve, so a trick winner can lead
	phasesDone := false
	if p.Done.Done(s) {
		phasesDone = e.enter(s, s.Phase+1)
	}
	return e.after(s, phasesDone)
}

func (e Engine) applyAnyTime(s *State, r AnyTimeRule, a Action) (Status, error) {
	if err := r.Effect.Apply(s, a); err != nil {
		return InDeal, err
	}
	s.Last, s.HasLast = a, true
	phasesDone := false
	if !s.Ended && s.Phase < len(e.Phases) && e.Phases[s.Phase].Done.Done(s) {
		phasesDone = e.enter(s, s.Phase+1)
	}
	return e.after(s, phasesDone)
}

// Leave applies the leave policy for player p and reports the match status afterwards.
func (e Engine) Leave(s *State, p PlayerOrder) (Status, error) {
	if s.Ended {
		return MatchOver, nil
	}
	if s.isGone(p) {
		return InDeal, nil
	}
	policy := e.OnLeave
	if policy == nil {
		policy = ForfeitToOthers()
	}
	if err := policy.Leave(e, s, p); err != nil {
		return InDeal, err
	}
	phasesDone := false
	if !s.Ended && s.Phase < len(e.Phases) && e.Phases[s.Phase].Done.Done(s) {
		phasesDone = e.enter(s, s.Phase+1)
	}
	return e.after(s, phasesDone)
}
