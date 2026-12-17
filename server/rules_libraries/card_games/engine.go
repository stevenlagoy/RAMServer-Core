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
	Zones    []ZoneSpec
	Setup    []SetupStep
	Phases   []Phase
	DealEnd  Cond         // Optional: ends the deal from any phase. nil means "after the last phase"
	Scoring  ScoringRule  // Optional: nil scores nothing
	MatchEnd MatchEndRule // Optional: nil means a single deal
}

// Zero the scores and start the first deal
func (e Engine) StartMatch(s *State) (Status, error) {
	s.Scores = make([]int, s.teamCount())
	s.LastDeal = nil
	s.Deal = 0
	return e.startDeal(s)
}

// Start the next deal afer a DealOver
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

func (e Engine) after(s *State, phasesDone bool) (Status, error) {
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
		return MatchOver, nil
	}
	return DealOver, nil
}

func (e Engine) matchOver(s *State) bool { return e.MatchEnd == nil || e.MatchEnd.Over(s) }

// List the winning teams for a completed match
func (e Engine) Winners(s *State) []TeamOrder {
	if e.MatchEnd == nil {
		return leaders(s.Scores, HighestWins)
	}
	return e.MatchEnd.Winners(s)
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

// List what player p may do now. Source for LegalActions and Validate
func (e Engine) Legal(s *State, p PlayerOrder) []Action {
	if s.Phase >= len(e.Phases) || !slices.Contains(s.Active, p) {
		return nil
	}
	return e.Phases[s.Phase].Actions.Legal(s, p)
}

// Validate and apply a to s. Should pass a clone of the state and discard it on error
func (e Engine) Apply(s *State, a Action) (Status, error) {
	if !slices.Contains(e.Legal(s, a.Actor), a) {
		return InDeal, ErrIllegal
	}
	p := e.Phases[s.Phase]
	if err := p.Effect.Apply(s, a); err != nil {
		return InDeal, err
	}
	if p.Resolve != nil {
		if err := p.Resolve.Resolve(s); err != nil {
			return InDeal, err
		}
	}
	p.Turn.Advance(s, a)
	phasesDone := false
	if p.Done.Done(s) {
		phasesDone = e.enter(s, s.Phase+1)
	}
	return e.after(s, phasesDone)
}
