package cardgames

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"maps"
	"slices"
)

type State struct {
	Zones      ZoneSet
	Players    int            // Number of players
	Teams      []TeamOrder    // Indexed by player
	Order      Order          // Seating direction
	TokenCount int            // Number of tokens in the deck
	Seed       int64          // Match seed
	Deal       int            // Number of deals completed
	Dealer     PlayerOrder    // Order of the current dealer
	draws      uint64         // Seeds handed out so far in this deal
	Phase      int            // Index of the current phase
	Active     []PlayerOrder  // Currently active players
	Vars       map[string]any // Use Key[T] to read and write
	Scores     []int          // Running score of each team, indexed by TeamOrder
	LastDeal   []int          // Points earned by each team in the most recent completed deal
}

func (s *State) teamCount() int { return int(slices.Max(s.Teams)) + 1 }

func (s *State) next(p PlayerOrder) PlayerOrder {
	return PlayerOrder(s.Order.NextTurn(int(p), s.Players))
}

// Give each random step its own seed
func (s *State) nextSeed() uint64 {
	var buf [24]byte
	binary.BigEndian.PutUint64(buf[0:], uint64(s.Seed))
	binary.BigEndian.PutUint64(buf[8:], uint64(s.Deal))
	binary.BigEndian.PutUint64(buf[16:], s.draws)
	s.draws++
	h := fnv.New64a()
	h.Write(buf[:])
	return h.Sum64()
}

func (s *State) Clone() *State {
	c := *s
	c.Zones = s.Zones.Clone()
	c.Active = slices.Clone(s.Active)
	c.Vars = maps.Clone(s.Vars)
	c.Scores = slices.Clone(s.Scores)
	c.LastDeal = slices.Clone(s.LastDeal)
	return &c
}

// Throw away previous zones and build empty ones before running setup steps
func (s *State) StartDeal(zones []ZoneSpec, steps []SetupStep) error {
	zs, err := NewZoneSet(zones, s.Teams)
	if err != nil {
		return err
	}
	s.Zones, s.draws = zs, 0
	for i, step := range steps {
		if err := step.Apply(s); err != nil {
			return fmt.Errorf("setup step %d: %w", i, err)
		}
	}
	return nil
}

// Create the State for a new match. First dealer is determined from the match seed
func NewState(r ParticipantRules, players, tokenCount int, seed int64) (*State, error) {
	teams, err := r.TeamsFor(players)
	if err != nil {
		return nil, err
	}
	return &State{
		Players:    players,
		Teams:      teams,
		Order:      r.Rotation(),
		TokenCount: tokenCount,
		Seed:       seed,
		Dealer:     PlayerOrder(uint64(seed) % uint64(players)),
	}, nil
}
