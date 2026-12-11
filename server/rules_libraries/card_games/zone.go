package cardgames

type Scope int

const (
	Singleton Scope = iota
	PerPlayer
	PerTeam
)

type Ownership string

var (
	TeamOwned   Ownership = "team"
	PlayerOwned Ownership = "player"
	Shared      Ownership = "shared"
)

type Visibility string

var (
	Hidden      Visibility = "hidden"                       // No player knows anything about this zone
	OwnerHidden Visibility = "hidden only to owner(s)"      // Everyone knows the size, and only the owner doesn't know the contents of this zone
	Private     Visibility = "private"                      // Owners alone know the size and contents of this zone
	Public      Visibility = "public"                       // Everyone knows the contents and size of this zone
	SemiPrivate Visibility = "semi-private, size is public" // Owners know the contents, and everyone else knows only the size of this zone
	TopPrivate  Visibility = "private, top only"            // Owners alone know the size and the top card of this zone
	TopPublic   Visibility = "public, top only"             // Everyone knows the size and top card of this zone
)

type Access string

var (
	TopOnly Access = "top only"
	Any     Access = "any"
	None    Access = "none"
)

/* Specification for a zone, a named place tokens can be. Holds no mutable stateful values. */
type ZoneSpec struct {
	Name       string
	Ownership  Ownership
	Visibility Visibility
	Access     Access
}

/* One named place tokens can be in a match. May hold tokens and other stateful values. */
type Zone struct {
	Type            ZoneSpec
	Tokens          []*TokenSpec
	ConnectedOrders []int // If owned by a player or team, the order of those entities
}

/* Number of tokens in this zone. */
func (z Zone) Size() int {
	return len(z.Tokens)
}

/* Number of tokens in this zone as visible to a viewer with the given order. */
func (z Zone) VisibleSize(viewerOrder int) int {
	switch z.Type.Visibility {
	case Hidden:
		return -1
	case Private: // Visible to owner(s) only
		for _, order := range z.ConnectedOrders {
			if order == viewerOrder {
				return z.Size()
			}
		}
		return -1
	default: // Everyone sees size
		return z.Size()
	}
}

/* Hand held and kept private by one player, from which they can play any token. */
func PlayerHand(connectedPlayers ...int) Zone {
	return Zone{
		Type:            ZoneSpec{"player hand", PlayerOwned, Private, Any},
		Tokens:          []*TokenSpec{},
		ConnectedOrders: connectedPlayers,
	}
}

func NPlayerHands(n int) []Zone {
	zones := make([]Zone, 0, n)
	for i := range n {
		zones = append(zones, PlayerHand(i))
	}
	return zones
}

/* Tokens taken out of play by winning them (books, tricks, etc). */
func WonZone(connectedTeams ...int) Zone {
	return Zone{
		Type:            ZoneSpec{"won", TeamOwned, Public, None},
		Tokens:          []*TokenSpec{},
		ConnectedOrders: connectedTeams,
	}
}

func NWonZones(n int) []Zone {
	zones := make([]Zone, 0, n)
	for i := range n {
		zones = append(zones, WonZone(i))
	}
	return zones
}

var (
	DiscardZoneSpec = ZoneSpec{"discard", Shared, Hidden, None}
	StockZoneSpec   = ZoneSpec{"stock", Shared, Hidden, TopOnly}
	TableauZoneSpec = ZoneSpec{"tableau", Shared, TopPublic, TopOnly}
	TrickZoneSpec   = ZoneSpec{"trick", Shared, Public, None}
	KittyZoneSpec   = ZoneSpec{"kitty", Shared, Hidden, None}
)
