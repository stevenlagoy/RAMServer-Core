package cardgames

import (
	"fmt"
	"slices"
	"strings"

	"github.com/stevenlagoy/ramserver-core/server/game"
)

type Game struct {
	profile Profile
	engine  Engine
	codec   codec
}

var (
	_ game.Game             = (*Game)(nil)
	_ game.Annotator        = (*Game)(nil)
	_ game.OutOfTurnActions = (*Game)(nil)
	_ game.LeaveHandler     = (*Game)(nil)
)

// Build validates the profile and returns a server-ready game.
func Build(p Profile) (*Game, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	cd, err := newCodec(p.Deck, p.Kinds)
	if err != nil {
		return nil, fmt.Errorf("profile %q: %w", p.Name, err)
	}
	return &Game{profile: p, engine: p.Engine(), codec: cd}, nil
}

// MustBuild is Build for startup and panics when a profile is invalid.
func MustBuild(p Profile) *Game {
	g, err := Build(p)
	if err != nil {
		panic(err)
	}
	return g
}

// matchState is the game.GameState of one match
type matchState struct {
	s       *State
	players []string // member ID of each seat
}

func (m *matchState) clone() *matchState {
	return &matchState{s: m.s.Clone(), players: m.players}
}

func (m *matchState) seatOf(id string) (PlayerOrder, bool) {
	i := slices.Index(m.players, id)
	return PlayerOrder(i), i >= 0
}

func (g *Game) state(st game.GameState) *matchState { return st.(*matchState) }

// settle starts the next deal for as long as deals end without ending the match
func (g *Game) settle(s *State, st Status, err error) (Status, error) {
	for n := 0; err == nil && st == DealOver; n++ {
		if n > 1000 {
			return st, fmt.Errorf("deals keep ending immediately")
		}
		st, err = g.engine.NextDeal(s)
	}
	return st, err
}

func (g *Game) Roles() []game.RoleSpec {
	return append(slices.Clone(g.profile.Participants.RoleSpecs()), game.RoleSpec{Name: game.RoleSpectator})
}

func (g *Game) ReadyToStart(roster map[string]game.Role, ready map[string]bool) bool {
	players := 0
	for id, role := range roster {
		if role != game.RolePlayer {
			continue
		}
		if !ready[id] {
			return false
		}
		players++
	}
	return g.profile.Participants.Allows(players)
}

func (g *Game) NewStateWithSeed(
	rosterOrder []string, roles map[string]game.Role, seed int64,
) game.GameState {
	var ids []string
	for _, id := range rosterOrder {
		if roles[id] == game.RolePlayer {
			ids = append(ids, id)
		}
	}
	s, err := NewState(g.profile.Participants, len(ids), g.profile.Deck.Size(), seed)
	if err == nil {
		var st Status
		st, err = g.engine.StartMatch(s)
		if err == nil {
			_, err = g.settle(s, st, nil)
		}
	}
	if err != nil { // ReadyToStart prevents this, end the match immediately
		teams := make([]TeamOrder, len(ids))
		for i := range teams {
			teams[i] = TeamOrder(i)
		}
		s = &State{Players: len(ids), Teams: teams}
		s.forceEnd(nil, "NOT_ENOUGH_PLAYERS")
	}
	return &matchState{s: s, players: ids}
}

func (g *Game) describe(s *State, a Action) string {
	if s.Phase < len(g.profile.Phases) {
		if d := g.profile.Phases[s.Phase].Describe; d != nil {
			if t := d(g.profile.Deck, a); t != "" {
				return t
			}
		}
	}
	for _, r := range g.profile.AnyTime {
		if r.Describe != nil {
			if t := r.Describe(g.profile.Deck, a); t != "" {
				return t
			}
		}
	}
	return g.codec.describeDefault(a)
}

func (g *Game) LegalActions(st game.GameState, memberID string) []game.ActionSpec {
	ms := g.state(st)
	seat, ok := ms.seatOf(memberID)
	if !ok {
		return nil
	}
	var out []game.ActionSpec
	for _, a := range g.engine.Legal(ms.s, seat) {
		out = append(out, game.ActionSpec{Payload: []byte(g.codec.Encode(a)), Description: g.describe(ms.s, a)})
	}
	return out
}

func (g *Game) decode(ms *matchState, seat PlayerOrder, payload []byte) (Action, error) {
	text := string(payload)
	a, err := g.codec.Decode(seat, text)
	if err == nil {
		return a, nil
	}
	var found []Action
	for _, cand := range g.engine.Legal(ms.s, seat) {
		if strings.EqualFold(strings.TrimSpace(g.describe(ms.s, cand)), strings.TrimSpace(text)) {
			found = append(found, cand)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return Action{}, err
	}
	return Action{}, malformed("%q matches more than one action; use the short form", text)
}

func (g *Game) Validate(st game.GameState, action game.Action) error {
	ms := g.state(st)
	seat, ok := ms.seatOf(action.ActorID)
	if !ok {
		return fmt.Errorf("%w: only players can act", game.ErrIllegalAction)
	}
	if ms.s.Ended {
		return fmt.Errorf("%w: the match is over", game.ErrIllegalAction)
	}
	a, err := g.decode(ms, seat, action.Payload)
	if err != nil {
		return err
	}
	if !slices.Contains(g.engine.Legal(ms.s, seat), a) {
		return fmt.Errorf("%w: %q is not allowed now", game.ErrIllegalAction, g.codec.Encode(a))
	}
	return nil
}

func (g *Game) Apply(st game.GameState, action game.Action) game.GameState {
	ms := g.state(st)
	seat, ok := ms.seatOf(action.ActorID)
	if !ok {
		return st
	}
	a, err := g.decode(ms, seat, action.Payload)
	if err != nil {
		return st
	}
	next := ms.clone()
	status, err := g.engine.Apply(next.s, a)
	if err == nil {
		_, err = g.settle(next.s, status, nil)
	}
	if err != nil {
		return st // the action failed, the match is unchanged
	}
	return next
}

// AllowsOutOfTurn lets the server skip turn checking for certain actions, such as resigning. Validate
// is still used to determine legality.
func (g *Game) AllowsOutOfTurn(st game.GameState, action game.Action) bool {
	ms := g.state(st)
	seat, ok := ms.seatOf(action.ActorID)
	if !ok || slices.Contains(ms.s.Active, seat) {
		return false
	}
	a, err := g.decode(ms, seat, action.Payload)
	return err == nil && slices.Contains(g.engine.Legal(ms.s, seat), a)
}

func (g *Game) ActiveTurn(st game.GameState) []string {
	ms := g.state(st)
	out := []string{}
	for _, p := range ms.s.Active {
		out = append(out, ms.players[p])
	}
	return out
}

func (g *Game) Outcome(st game.GameState) (game.MatchResult, bool) {
	ms := g.state(st)
	if !ms.s.Ended {
		return nil, false
	}
	winning := map[TeamOrder]bool{}
	for _, t := range ms.s.EndWinners {
		winning[t] = true
	}
	res := game.Result{Scores: map[string]float32{}, Reason: game.TerminationReason(ms.s.EndReason)}
	for seat, id := range ms.players {
		team := ms.s.Teams[seat]
		if int(team) < len(ms.s.Scores) {
			res.Scores[id] = float32(ms.s.Scores[team])
		}
		if winning[team] && !ms.s.isGone(PlayerOrder(seat)) {
			res.WinnerIDs = append(res.WinnerIDs, id)
		}
	}
	return res, true
}

func (g *Game) ViewFor(st game.GameState, memberID string) []byte {
	ms := g.state(st)
	seat, ok := ms.seatOf(memberID)
	if !ok {
		seat = Spectator
	}
	b, err := g.viewJSON(ms, seat)
	if err != nil {
		return []byte(fmt.Sprintf(`{"error":%q}`, err.Error()))
	}
	return b
}

// OnMemberLeave applies a leave policy when a player leaves and fails to reconnect.
func (g *Game) OnMemberLeave(st game.GameState, memberID string) game.GameState {
	ms := g.state(st)
	seat, ok := ms.seatOf(memberID)
	if !ok {
		return st // spectator
	}
	next := ms.clone()
	status, err := g.engine.Leave(next.s, seat)
	if err == nil {
		_, err = g.settle(next.s, status, nil)
	}
	if err != nil {
		return st
	}
	return next
}

// Annotations add context to a state update and do not require decoding the view. They are only used
// to recommunicate state information, and should not include anything not present in an encoded state update.
func (g *Game) Annotations(st game.GameState, memberID string) map[string]string {
	ms := g.state(st)
	s := ms.s
	out := map[string]string{"deal": fmt.Sprintf("%d", s.Deal)}
	if !s.Ended && s.Phase < len(g.profile.Phases) {
		out["phase"] = g.profile.Phases[s.Phase].Name
	}
	var active []string
	for _, p := range s.Active {
		active = append(active, fmt.Sprint(int(p)))
	}
	if len(active) > 0 {
		out["active"] = strings.Join(active, ",")
	}
	if s.HasLast {
		out["last_action"] = fmt.Sprintf("seat %d: %s", s.Last.Actor, g.codec.Encode(s.Last))
	}
	return out
}
