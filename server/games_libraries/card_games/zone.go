package cardgames

import (
	"errors"
	"fmt"
	"slices"
)

var (
	ErrAccess   = errors.New("zone: access rule forbids this move")
	ErrNotFound = errors.New("zone: no token at that position")
)

// One kind of position. Access rules are bitmasks of Ops
type Op uint8

const (
	OpTop Op = 1 << iota
	OpBottom
	OpPick // Specific token by ID
)

// Where to take or put a token
type Pos struct {
	Op Op
	ID TokenID
}

var (
	AtTop    = Pos{Op: OpTop}
	AtBottom = Pos{Op: OpBottom}
)

func Specific(id TokenID) Pos { return Pos{Op: OpPick, ID: id} }

// List positions tokens may be taken or put
type Access struct{ Take, Put Op }

func (a Access) within(c Access) bool { return a.Take&^c.Take == 0 && a.Put&^c.Put == 0 }

var (
	FreeAccess  = Access{Take: OpTop | OpBottom | OpPick, Put: OpTop | OpBottom}
	StackAccess = Access{Take: OpTop, Put: OpTop}
	SinkAccess  = Access{Put: OpTop}
)

// Set of viewers relative to a zone
type Audience uint8

const (
	Owners Audience = 1 << iota
	Others
	Nobody   Audience = 0
	Everyone          = Owners | Others
)

func (a Audience) Includes(viewer PlayerOrder, owners []PlayerOrder) bool {
	isOwner := slices.Contains(owners, viewer)
	return (a&Owners != 0 && isOwner) || (a&Others != 0 && !isOwner)
}

// Separates who knows size and contents
type Visibility struct {
	Size     Audience
	Contents Audience
	TopOnly  bool // Contents audience sees only top token
}

var (
	Hidden      = Visibility{Nobody, Nobody, false}     // No player knows anything about this zone
	OwnerHidden = Visibility{Everyone, Others, false}   // Everyone knows the size, and only the owner doesn't know the contents of this zone
	Private     = Visibility{Owners, Owners, false}     // Owners alone know the size and contents of this zone
	SemiPrivate = Visibility{Everyone, Owners, false}   // Owners know the contents, and everyone else knows only the size of this zone
	Public      = Visibility{Everyone, Everyone, false} // Everyone knows the contents and size of this zone
	TopPrivate  = Visibility{Owners, Owners, true}      // Owners alone know the size and the top card of this zone
	TopPublic   = Visibility{Everyone, Everyone, true}  // Everyone knows the size and top card of this zone
)

// Container inside a zone
type Store interface {
	Len() int
	IDs() []TokenID // Copy, bottom to top
	Take(p Pos) (TokenID, bool)
	Put(id TokenID, p Pos) bool
	Caps() Access // Positions this store can handle
	Clone() Store
}

// Ordered stack with 0 at the bottom
type Pile struct{ ids []TokenID }

func NewPile() Store { return &Pile{} }

func (p *Pile) Len() int       { return len(p.ids) }
func (p *Pile) IDs() []TokenID { return slices.Clone(p.ids) }
func (p *Pile) Clone() Store   { return &Pile{ids: slices.Clone(p.ids)} }
func (p *Pile) Caps() Access {
	return Access{Take: OpTop | OpBottom | OpPick, Put: OpTop | OpBottom}
}

func (p *Pile) Take(pos Pos) (TokenID, bool) {
	i := -1
	switch pos.Op {
	case OpTop:
		i = len(p.ids) - 1
	case OpBottom:
		i = 0
	case OpPick:
		i = slices.Index(p.ids, pos.ID)
	}
	if i < 0 || i >= len(p.ids) {
		return 0, false
	}
	id := p.ids[i]
	p.ids = slices.Delete(p.ids, i, i+1)
	return id, true
}

func (p *Pile) Put(id TokenID, pos Pos) bool {
	switch pos.Op {
	case OpTop:
		p.ids = append(p.ids, id)
	case OpBottom:
		p.ids = slices.Insert(p.ids, 0, id)
	default:
		return false
	}
	return true
}

var _ Store = (*Pile)(nil)

// How many instances of a zone exist in a match
type Scope int

const (
	Shared    Scope = iota // One, no owners
	PerPlayer              // One per player
	PerTeam                // One per team owned by members
)

type ZoneSpec struct {
	Name       string
	Scope      Scope
	Visibility Visibility
	Access     Access
	NewStore   func() Store
}

func (s ZoneSpec) Named(n string) ZoneSpec              { s.Name = n; return s }
func (s ZoneSpec) WithScope(sc Scope) ZoneSpec          { s.Scope = sc; return s }
func (s ZoneSpec) WithVisibility(v Visibility) ZoneSpec { s.Visibility = v; return s }
func (s ZoneSpec) WithAccess(a Access) ZoneSpec         { s.Access = a; return s }
func (s ZoneSpec) WithStore(f func() Store) ZoneSpec    { s.NewStore = f; return s }

// Presets, return copies

func Hand() ZoneSpec    { return ZoneSpec{"hand", PerPlayer, Private, FreeAccess, NewPile} }
func Stock() ZoneSpec   { return ZoneSpec{"stock", Shared, Hidden, StackAccess, NewPile} }
func Discard() ZoneSpec { return ZoneSpec{"discard", Shared, TopPublic, StackAccess, NewPile} }
func Trick() ZoneSpec   { return ZoneSpec{"trick", Shared, Public, FreeAccess, NewPile} }
func Kitty() ZoneSpec   { return ZoneSpec{"kitty", Shared, Hidden, StackAccess, NewPile} }
func Won() ZoneSpec     { return ZoneSpec{"won", PerTeam, Public, SinkAccess, NewPile} }

type Zone struct {
	Spec   ZoneSpec
	Owners []PlayerOrder
	store  Store
}

func (z *Zone) Len() int       { return z.store.Len() }
func (z *Zone) IDs() []TokenID { return z.store.IDs() }

func (z *Zone) Take(p Pos) (TokenID, error) {
	if p.Op&z.Spec.Access.Take == 0 {
		return 0, ErrAccess
	}
	id, ok := z.store.Take(p)
	if !ok {
		return 0, ErrNotFound
	}
	return id, nil
}

func (z *Zone) Put(id TokenID, p Pos) error {
	if p.Op&z.Spec.Access.Put == 0 {
		return ErrAccess
	}
	if !z.store.Put(id, p) {
		return ErrNotFound
	}
	return nil
}

func (z *Zone) Clone() *Zone {
	return &Zone{Spec: z.Spec, Owners: z.Owners, store: z.store.Clone()}
}

// Takes a token from one zone and puts it in another. Both access rules are checked
func Move(from *Zone, take Pos, to *Zone, put Pos) error {
	if take.Op&from.Spec.Access.Take == 0 || put.Op&to.Spec.Access.Put == 0 {
		return ErrAccess
	}
	id, ok := from.store.Take(take)
	if !ok {
		return ErrNotFound
	}
	to.store.Put(id, put) // Cannot fail since we checked before
	return nil
}

// What one viewer is allowed to know about a zone
type ZoneView struct {
	SizeKnown     bool
	Size          int
	ContentsKnown bool
	Tokens        []TokenID // Only top when Visibility.TopOnly
}

func (z *Zone) ViewFor(viewer PlayerOrder) ZoneView {
	v := z.Spec.Visibility
	var out ZoneView
	if v.Size.Includes(viewer, z.Owners) {
		out.SizeKnown, out.Size = true, z.Len()
	}
	if v.Contents.Includes(viewer, z.Owners) {
		out.ContentsKnown = true
		ids := z.IDs()
		if v.TopOnly && len(ids) > 0 {
			ids = ids[len(ids)-1:]
		}
		out.Tokens = ids
	}
	return out
}

type ZoneKey struct {
	Name     string
	Instance int // which copy of the zone, player or team index, or 0 if shared
}

type ZoneSet struct {
	zones  map[ZoneKey]*Zone
	teamOf []TeamOrder // indexed by player
}

// Owners of each zone created by a scope
func (s Scope) instances(teamOf []TeamOrder) [][]PlayerOrder {
	switch s {
	case PerPlayer:
		out := make([][]PlayerOrder, len(teamOf))
		for p := range teamOf {
			out[p] = []PlayerOrder{PlayerOrder(p)}
		}
		return out
	case PerTeam:
		out := make([][]PlayerOrder, slices.Max(teamOf)+1)
		for p, t := range teamOf {
			out[t] = append(out[t], PlayerOrder(p))
		}
		return out
	default:
		return [][]PlayerOrder{nil}
	}
}

func NewZoneSet(specs []ZoneSpec, teamOf []TeamOrder) (ZoneSet, error) {
	if len(teamOf) == 0 {
		return ZoneSet{}, errors.New("zone: a match needs at least one player")
	}
	zs := ZoneSet{zones: map[ZoneKey]*Zone{}, teamOf: teamOf}
	seen := map[string]bool{}
	for _, sp := range specs {
		if seen[sp.Name] {
			return ZoneSet{}, fmt.Errorf("zone: duplicate zone name %q", sp.Name)
		}
		seen[sp.Name] = true
		if !sp.Access.within(sp.NewStore().Caps()) {
			return ZoneSet{}, fmt.Errorf("zone %q: access rule asks for positions which the store cannot handle", sp.Name)
		}
		for i, owners := range sp.Scope.instances(teamOf) {
			zs.zones[ZoneKey{sp.Name, i}] = &Zone{Spec: sp, Owners: owners, store: sp.NewStore()}
		}
	}
	return zs, nil
}

func (zs ZoneSet) Of(spec ZoneSpec, player PlayerOrder) *Zone {
	idx := 0
	switch spec.Scope {
	case PerPlayer:
		idx = int(player)
	case PerTeam:
		idx = int(zs.teamOf[player])
	}
	return zs.zones[ZoneKey{spec.Name, idx}]
}

func (zs ZoneSet) All(spec ZoneSpec) []*Zone {
	var out []*Zone
	for i := 0; ; i++ {
		z, ok := zs.zones[ZoneKey{spec.Name, i}]
		if !ok {
			return out
		}
		out = append(out, z)
	}
}

func (zs ZoneSet) Clone() ZoneSet {
	out := ZoneSet{zones: make(map[ZoneKey]*Zone, len(zs.zones)), teamOf: zs.teamOf}
	for k, z := range zs.zones {
		out.zones[k] = z.Clone()
	}
	return out
}
