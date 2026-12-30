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
	Gone       []bool         // Seats whose player is out of play; nil means everyone is in the game
	Ended      bool           // The match is over
	EndWinners []TeamOrder    // Winners, once Ended
	EndReason  string         // How the match ended
	Last       Action         // The most recent applied action
	HasLast    bool
}

func (s *State) teamCount() int { return int(slices.Max(s.Teams)) + 1 }

func (s *State) next(p PlayerOrder) PlayerOrder {
	for range s.Players {
		p = PlayerOrder(s.Order.NextTurn(int(p), s.Players))
		if !s.isGone(p) {
			return p
		}
	}
	return p
}

func (s *State) isGone(p PlayerOrder) bool {
	return int(p) >= 0 && int(p) < len(s.Gone) && s.Gone[p]
}

// seated is the number of players still in play.
func (s *State) seated() int {
	n := s.Players
	for p := range s.Gone {
		if s.Gone[p] {
			n--
		}
	}
	return n
}

func (s *State) markGone(p PlayerOrder) {
	if s.Gone == nil {
		s.Gone = make([]bool, s.Players)
	}
	s.Gone[p] = true
}

// forceEnd ends the match outside the normal rules: a resignation, or a player leaving.
func (s *State) forceEnd(winners []TeamOrder, reason string) {
	s.Ended, s.EndWinners, s.EndReason, s.Active = true, winners, reason, nil
}

// teamsExcept lists the teams other than t that still have a player in play.
func (s *State) teamsExcept(t TeamOrder) []TeamOrder {
	var out []TeamOrder
	for team := range s.teamCount() {
		if TeamOrder(team) == t {
			continue
		}
		for p, pt := range s.Teams {
			if int(pt) == team && !s.isGone(PlayerOrder(p)) {
				out = append(out, TeamOrder(team))
				break
			}
		}
	}
	return out
}

// nextSeed gives each random step its own seed, depending only on the match seed, the deal number, and
// how many seeds this deal has used.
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
	c.Gone = slices.Clone(s.Gone)
	c.EndWinners = slices.Clone(s.EndWinners)
	return &c
}

// StartDeal throws away previous zones and builds empty ones before running setup steps. The engine increments
// Deal before calling StartDeal for every deal other than the first one.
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

// NewState creates the State for a new match. The first dealer is determined from the match seed.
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

// liveZones lists the instances of a zone that belong to a player currently in the game.
func (s *State) liveZones(spec ZoneSpec) []*Zone {
	var out []*Zone
	for _, z := range s.Zones.All(spec) {
		if len(z.Owners) > 0 && !slices.ContainsFunc(z.Owners, func(p PlayerOrder) bool { return !s.isGone(p) }) {
			continue
		}
		out = append(out, z)
	}
	return out
}
