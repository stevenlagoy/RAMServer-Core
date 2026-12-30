package cardgames

import (
	"errors"
	"fmt"
)

// Profile is everything which a card-game ruleset declares, including rule values and functions.
type Profile struct {
	Name         string // game_id
	Participants ParticipantRules
	Deck         Deck
	Zones        []ZoneSpec
	Setup        []SetupStep // run at the start of a deal
	Phases       []Phase     // run in order within a deal
	DealEnd      Cond        // ends a deal early from any phase
	Scoring      ScoringRule // optional
	MatchEnd     MatchEndRule
	AnyTime      []AnyTimeRule           // actions allowed out of turn
	OnLeave      LeavePolicy             // determines what happens when a player leaves; nil means ForfeitToOthers
	PublicVars   []PublicVar             // state visible to every viewer
	Kinds        map[ActionKind]KindSpec // custom kinds of actions
}

// Engine is the runner for a profile
func (p Profile) Engine() Engine {
	return Engine{
		Zones: p.Zones, Setup: p.Setup, Phases: p.Phases,
		DealEnd: p.DealEnd, Scoring: p.Scoring, MatchEnd: p.MatchEnd,
		AnyTime: p.AnyTime, OnLeave: p.OnLeave, MinPlayers: p.Participants.Min(),
	}
}

func (p Profile) Validate() error {
	switch {
	case p.Name == "":
		return errors.New("profile: Name is required")
	case len(p.Participants.PlayerCount) == 0:
		return fmt.Errorf("profile %q: no player counts are allowed", p.Name)
	case p.Deck.Size() == 0:
		return fmt.Errorf("profile %q: the deck is empty", p.Name)
	case len(p.Phases) == 0:
		return fmt.Errorf("profile %q: at least one phase is required", p.Name)
	}
	for i, ph := range p.Phases {
		if ph.Turn == nil || ph.Actions == nil || ph.Effect == nil || ph.Done == nil {
			return fmt.Errorf("profile %q: invalid phase %d (%q) needs Turn, Actions, Effect, and Done rules", p.Name, i, ph.Name)
		}
	}
	for _, n := range p.Participants.PlayerCount {
		if err := PlayRandom(p, n, 1); err != nil {
			return fmt.Errorf("profile %q with %d players: %w", p.Name, n, err)
		}
	}
	return nil
}

func safely(f func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("a rule panicked: %v", r)
		}
	}()
	return f()
}
