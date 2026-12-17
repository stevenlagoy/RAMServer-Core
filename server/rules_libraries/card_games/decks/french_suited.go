package decks

import . "github.com/stevenlagoy/ramserver-core/server/rules_libraries/card_games"

// Ranks and Suits --------------------------------------------------------------------------------

var (
	RedSuitColor   CardSuitColor = CardSuitColor{Name: "red", HexCode: "#ff0000"}
	BlackSuitColor CardSuitColor = CardSuitColor{Name: "black", HexCode: "#000000"}
)
var FrenchSuitColors = [...]CardSuitColor{RedSuitColor, BlackSuitColor}

type FrenchSuit CardSuit

var (
	SpadesSuit   FrenchSuit = FrenchSuit{Name: "spades", Color: BlackSuitColor, Symbol: "♤"}
	HeartsSuit   FrenchSuit = FrenchSuit{Name: "hearts", Color: RedSuitColor, Symbol: "♥"}
	DiamondsSuit FrenchSuit = FrenchSuit{Name: "diamonds", Color: RedSuitColor, Symbol: "♦"}
	ClubsSuit    FrenchSuit = FrenchSuit{Name: "clubs", Color: BlackSuitColor, Symbol: "♧"}
)
var FrenchSuits = [...]FrenchSuit{SpadesSuit, HeartsSuit, DiamondsSuit, ClubsSuit}

type FrenchRank CardRank

var (
	AceRank   FrenchRank = FrenchRank{"ace", "aces", "A", 1}
	JackRank  FrenchRank = FrenchRank{"jack", "jacks", "J", 11}
	QueenRank FrenchRank = FrenchRank{"queen", "queens", "Q", 12}
	KingRank  FrenchRank = FrenchRank{"king", "kings", "K", 13}
)
var FrenchRanks = [...]FrenchRank{
	FrenchRank(AceRank),
	FrenchRank(TwoRank),
	FrenchRank(ThreeRank),
	FrenchRank(FourRank),
	FrenchRank(FiveRank),
	FrenchRank(SixRank),
	FrenchRank(SevenRank),
	FrenchRank(EightRank),
	FrenchRank(NineRank),
	FrenchRank(TenRank),
	FrenchRank(JackRank),
	FrenchRank(QueenRank),
	FrenchRank(KingRank),
}
var FrenchRankFromValue = map[int]FrenchRank{
	1:  FrenchRank(AceRank),
	2:  FrenchRank(TwoRank),
	3:  FrenchRank(ThreeRank),
	4:  FrenchRank(FourRank),
	5:  FrenchRank(FiveRank),
	6:  FrenchRank(SixRank),
	7:  FrenchRank(SevenRank),
	8:  FrenchRank(EightRank),
	9:  FrenchRank(NineRank),
	10: FrenchRank(TenRank),
	11: FrenchRank(JackRank),
	12: FrenchRank(QueenRank),
	13: FrenchRank(KingRank),
}

func SuitOf(d Deck) func(TokenID) FrenchSuit {
	return func(id TokenID) FrenchSuit {
		c, _ := Attr[FrenchSuitedCard](d, id)
		return c.Suit
	}
}

func RankOf(d Deck, aceHigh bool) func(TokenID) int {
	return func(id TokenID) int {
		c, ok := Attr[FrenchSuitedCard](d, id)
		if !ok {
			return 0
		}
		if aceHigh && c.Rank.Value == 1 {
			return 14
		}
		return c.Rank.Value
	}
}

// French Suited Cards ----------------------------------------------------------------------------

type FrenchCard Card

type FrenchSuitedCard struct {
	Rank FrenchRank
	Suit FrenchSuit
}

func (c FrenchSuitedCard) Name() string {
	return c.Rank.Name + " of " + c.Suit.Name
}

func (c FrenchSuitedCard) Value() int {
	return c.Rank.Value
}

func (c FrenchSuitedCard) Symbol() string {
	return c.Rank.Symbol + c.Suit.Symbol
}

var _ FrenchCard = FrenchSuitedCard{}

// Jokers -----------------------------------------------------------------------------------------

type Joker struct {
	Color CardSuitColor
}

func (c Joker) Name() string {
	return c.Color.Name + " joker"
}

func (c Joker) Value() int {
	return 0
}

func (c Joker) Symbol() string {
	if c.Color == BlackSuitColor {
		return "Jk☆"
	} else {
		return "Jk★"
	}
}

var _ FrenchCard = Joker{}

// Full French Deck -------------------------------------------------------------------------------

/* 52-card deck consisting of cards Ace (1) through King (13) in each of four suits: Spades, Hearts, Clubs, and Diamonds. */
type FullFrenchDeck struct {
	Cards [52]FrenchSuitedCard
}

func (d FullFrenchDeck) Tokens() []FrenchSuitedCard {
	return d.Cards[:]
}

func (d FullFrenchDeck) Size() int {
	return len(d.Cards)
}

var _ DeckSpec[int, FrenchSuitedCard] = FullFrenchDeck{}

func NewFullFrenchDeck() FullFrenchDeck {
	var deck FullFrenchDeck
	i := 0
	for _, suit := range FrenchSuits {
		for _, rank := range FrenchRanks {
			deck.Cards[i] = FrenchSuitedCard{
				Rank: rank,
				Suit: suit,
			}
			i++
		}
	}
	return deck
}

// Full French Plus Jokers Deck -------------------------------------------------------------------

/* 54-card deck consisting of a full French-suited deck plus red and black jokers. */
type FullFrenchPlusJokersDeck struct {
	Cards [54]FrenchCard
}

func (d FullFrenchPlusJokersDeck) Tokens() []FrenchCard {
	return d.Cards[:]
}

func (d FullFrenchPlusJokersDeck) Size() int {
	return len(d.Cards)
}

var _ DeckSpec[int, FrenchCard] = FullFrenchPlusJokersDeck{}

func NewFullFrenchPlusJokersDeck() FullFrenchPlusJokersDeck {
	var deck FullFrenchPlusJokersDeck
	i := 0
	for _, card := range NewFullFrenchDeck().Cards {
		deck.Cards[i] = card
		i++
	}
	deck.Cards[i] = Joker{Color: RedSuitColor}
	i++
	deck.Cards[i] = Joker{Color: BlackSuitColor}
	i++
	return deck
}

// Stripped French Deck ---------------------------------------------------------------------------

/* 24-card deck consisting of cards Nine (9) through Ace (14) in each of four suits: Spades, Hearts, Clubs, and Diamonds. */
type StrippedFrenchDeck struct {
	Cards [24]FrenchSuitedCard
}

func (d StrippedFrenchDeck) Tokens() []FrenchSuitedCard {
	return d.Cards[:]
}

func (d StrippedFrenchDeck) Size() int {
	return len(d.Cards)
}

var _ DeckSpec[int, FrenchSuitedCard] = StrippedFrenchDeck{}

func NewStrippedFrenchDeck() StrippedFrenchDeck {
	var deck StrippedFrenchDeck
	i := 0
	var HighRanks = [...]FrenchRank{
		FrenchRank(NineRank),
		FrenchRank(TenRank),
		FrenchRank(JackRank),
		FrenchRank(QueenRank),
		FrenchRank(KingRank),
		FrenchRank(AceRank),
	}
	for _, suit := range FrenchSuits {
		for _, rank := range HighRanks {
			deck.Cards[i] = FrenchSuitedCard{
				Rank: rank,
				Suit: suit,
			}
			i++
		}
	}
	return deck
}

// Builders --------------------------------------------------------------------------------------

/* Ace through King in each of four suits, in the order of FrenchSuits the FrenchRanks. */
func FullFrench() Deck { return FrenchFrom(1) }

// Deck of french-suited cards with values greater than or equal to the given lowest value. Aces are always included
func FrenchFrom(lowest int) Deck {
	cards := make([]FrenchSuitedCard, 0, len(FrenchSuits)*len(FrenchRanks))
	for _, suit := range FrenchSuits {
		for _, rank := range FrenchRanks {
			if rank.Value == 1 || rank.Value >= lowest {
				cards = append(cards, FrenchSuitedCard{Rank: rank, Suit: suit})
			}
		}
	}
	return NewDeck(cards...)
}

// Nine through Ace in each suit
func StrippedFrench() Deck { return FrenchFrom(9) }

// Red and black joker
func Jokers() Deck {
	return NewDeck(Joker{Color: RedSuitColor}, Joker{Color: BlackSuitColor})
}

func FullFrenchPlusJokers() Deck { return Concat(FullFrench(), Jokers()) }
