package cardgames

import "encoding/json"

// PublicVar is a piece of game state which every viewer may see, such as the trump suit, whether a suit
// is broken, or who is the current leader. When the data is not visible yet, Value returns false. These
// are elements of the state.
type PublicVar struct {
	Name  string
	Value func(s *State, d Deck) (any, bool)
}

// Expose shows the value of a Key under a name. The format function turns a stored value into a writable
// JSON type.
func Expose[T any](name string, k Key[T], format func(T) any) PublicVar {
	return PublicVar{Name: name, Value: func(s *State, _ Deck) (any, bool) {
		v, ok := Get(s, k)
		if !ok {
			return nil, false
		}
		return format(v), true
	}}
}

// viewJSON describes the state visible to any state viewer. Tokens are written using deck codes. This
// considers private data for zones by making lists empty when the data is private.
type viewJSON struct {
	Game     string         `json:"game"`
	You      int            `json:"you"` // viewer's seat
	Seats    []seatJSON     `json:"seats"`
	Deal     int            `json:"deal"`
	Dealer   int            `json:"dealer"`
	Phase    string         `json:"phase,omitempty"`
	Active   []int          `json:"active"`
	Scores   []int          `json:"scores"` // per team
	LastDeal []int          `json:"last_deal,omitempty"`
	Zones    []zoneJSON     `json:"zones"`
	Vars     map[string]any `json:"vars,omitempty"`
	Over     bool           `json:"over"`
	Winners  []int          `json:"winners,omitempty"` // teams
	Reason   string         `json:"reason,omitempty"`
}

type seatJSON struct {
	Seat int    `json:"seat"`
	ID   string `json:"id"`
	Team int    `json:"team"`
	Gone bool   `json:"gone,omitempty"`
}

type zoneJSON struct {
	Name   string    `json:"name"`
	Owners []int     `json:"owners"`
	Size   *int      `json:"size,omitempty"`
	Cards  *[]string `json:"cards,omitempty"`
	Top    bool      `json:"top,omitempty"`
}

func (g *Game) viewJSON(ms *matchState, viewer PlayerOrder) ([]byte, error) {
	s := ms.s
	v := viewJSON{
		Game: g.profile.Name, You: int(viewer), Deal: s.Deal, Dealer: int(s.Dealer), Active: []int{},
		Scores: s.Scores, LastDeal: s.LastDeal, Zones: []zoneJSON{}, Over: s.Ended, Reason: s.EndReason,
	}
	if v.Scores == nil {
		v.Scores = []int{}
	}
	for seat, id := range ms.players {
		v.Seats = append(v.Seats, seatJSON{
			Seat: seat, ID: id, Team: int(s.Teams[seat]), Gone: s.isGone(PlayerOrder(seat)),
		})
	}
	for _, p := range s.Active {
		v.Active = append(v.Active, int(p))
	}
	for _, t := range s.EndWinners {
		v.Winners = append(v.Winners, int(t))
	}
	vars := slices2(g.profile.PublicVars)
	if !s.Ended && s.Phase < len(g.profile.Phases) {
		v.Phase = g.profile.Phases[s.Phase].Name
		vars = append(vars, g.profile.Phases[s.Phase].PublicVars...)
	}
	for _, spec := range g.profile.Zones {
		for _, z := range s.Zones.All(spec) {
			zv := z.ViewFor(viewer)
			zj := zoneJSON{Name: spec.Name, Owners: []int{}, Top: spec.Visibility.TopOnly && zv.ContentsKnown}
			for _, o := range z.Owners {
				zj.Owners = append(zj.Owners, int(o))
			}
			if zv.SizeKnown {
				n := zv.Size
				zj.Size = &n
			}
			if zv.ContentsKnown {
				cards := make([]string, len(zv.Tokens))
				for i, id := range zv.Tokens {
					cards[i] = g.profile.Deck.Code(id)
				}
				zj.Cards = &cards
			}
			v.Zones = append(v.Zones, zj)
		}
	}
	for _, pv := range vars {
		if val, ok := pv.Value(s, g.profile.Deck); ok {
			if v.Vars == nil {
				v.Vars = map[string]any{}
			}
			v.Vars[pv.Name] = val
		}
	}
	return json.Marshal(v)
}

func slices2(in []PublicVar) []PublicVar { return append([]PublicVar(nil), in...) }
