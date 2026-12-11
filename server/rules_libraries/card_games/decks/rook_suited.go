package decks

import . "github.com/stevenlagoy/ramserver-core/server/rules_libraries/card_games"

// Ranks and Suits --------------------------------------------------------------------------------

var (
	YellowSuitColor CardSuitColor = CardSuitColor{Name: "yellow", HexCode: "#ffff00"}
	GreenSuitColor  CardSuitColor = CardSuitColor{Name: "green", HexCode: "#00ff00"}
)

type RookSuit CardSuit

var (
	RedSuit    RookSuit = RookSuit{Name: "red", Color: RedSuitColor, Symbol: "r"}
	YellowSuit RookSuit = RookSuit{Name: "yellow", Color: YellowSuitColor, Symbol: "y"}
	GreenSuit  RookSuit = RookSuit{Name: "green", Color: GreenSuitColor, Symbol: "g"}
	BlackSuit  RookSuit = RookSuit{Name: "black", Color: BlackSuitColor, Symbol: "b"}
)
var RookSuits = [...]RookSuit{RedSuit, YellowSuit, GreenSuit, BlackSuit}

type RookRank CardRank

var (
	ElevenRank   RookRank = RookRank{"eleven", "elevens", "11", 11}
	TwelveRank   RookRank = RookRank{"twelve", "twelves", "12", 12}
	ThirteenRank RookRank = RookRank{"thirteen", "thirteens", "13", 13}
	FourteenRank RookRank = RookRank{"fourteen", "fourteens", "14", 14}
)
var RookRanks = [...]RookRank{
	RookRank(OneRank),
	RookRank(TwoRank),
	RookRank(ThreeRank),
	RookRank(FourRank),
	RookRank(FiveRank),
	RookRank(SixRank),
	RookRank(SevenRank),
	RookRank(EightRank),
	RookRank(NineRank),
	RookRank(TenRank),
	RookRank(ElevenRank),
	RookRank(TwelveRank),
	RookRank(ThirteenRank),
	RookRank(FourteenRank),
}
var RookRankFromValue = map[int]RookRank{
	1:  RookRank(OneRank),
	2:  RookRank(TwoRank),
	3:  RookRank(ThreeRank),
	4:  RookRank(FourRank),
	5:  RookRank(FiveRank),
	6:  RookRank(SixRank),
	7:  RookRank(SevenRank),
	8:  RookRank(EightRank),
	9:  RookRank(NineRank),
	10: RookRank(TenRank),
	11: RookRank(ElevenRank),
	12: RookRank(TwelveRank),
	13: RookRank(ThirteenRank),
	14: RookRank(FourteenRank),
}

// Rook Suited Cards ------------------------------------------------------------------------------

type RookCard Card

type RookSuitedCard struct {
	Rank RookRank
	Suit RookSuit
}

func (c RookSuitedCard) Name() string {
	return c.Suit.Name + " " + c.Rank.Name
}

func (c RookSuitedCard) Value() int {
	return c.Rank.Value
}

func (c RookSuitedCard) Symbol() string {
	return c.Rank.Symbol + c.Suit.Symbol
}

var _ RookCard = RookSuitedCard{}

// Rooks ------------------------------------------------------------------------------------------

type Rook struct{}

func (c Rook) Name() string {
	return "rook"
}

func (c Rook) Value() int {
	return 0
}

func (c Rook) Symbol() string {
	return "Rk"
}

var _ RookCard = Rook{}

// Rook Deck --------------------------------------------------------------------------------------

type RookDeck struct {
	Cards [57]RookCard
}

func (d RookDeck) Tokens() []RookCard {
	return d.Cards[:]
}

func (d RookDeck) Size() int {
	return len(d.Cards)
}

var _ DeckSpec[int, RookCard] = RookDeck{}

func NewRookDeck() RookDeck {
	var deck RookDeck
	i := 0
	for _, suit := range RookSuits {
		for _, rank := range RookRanks {
			deck.Cards[i] = RookSuitedCard{
				Rank: rank,
				Suit: suit,
			}
			i++
		}
	}
	deck.Cards[i] = Rook{}
	i++
	return deck
}
