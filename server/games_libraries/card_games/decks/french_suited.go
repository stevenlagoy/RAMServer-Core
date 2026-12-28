package decks

import (
	"strings"

	. "github.com/stevenlagoy/ramserver-core/server/games_libraries/card_games"
)

// Ranks and Suits --------------------------------------------------------------------------------

var (
	RedSuitColor   = CardSuitColor{Name: "red", HexCode: "#ff0000"}
	BlackSuitColor = CardSuitColor{Name: "black", HexCode: "#000000"}
)
var FrenchSuitColors = [...]CardSuitColor{RedSuitColor, BlackSuitColor}

type FrenchSuit CardSuit

var (
	SpadesSuit   = FrenchSuit{Name: "spades", Color: BlackSuitColor, Symbol: "♤"}
	HeartsSuit   = FrenchSuit{Name: "hearts", Color: RedSuitColor, Symbol: "♥"}
	DiamondsSuit = FrenchSuit{Name: "diamonds", Color: RedSuitColor, Symbol: "♦"}
	ClubsSuit    = FrenchSuit{Name: "clubs", Color: BlackSuitColor, Symbol: "♧"}
)
var FrenchSuits = [...]FrenchSuit{SpadesSuit, HeartsSuit, DiamondsSuit, ClubsSuit}

type FrenchRank CardRank

var (
	AceRank   = FrenchRank{Name: "ace", PluralName: "aces", Symbol: "A", Number: 1}
	JackRank  = FrenchRank{Name: "jack", PluralName: "jacks", Symbol: "J", Number: 11}
	QueenRank = FrenchRank{Name: "queen", PluralName: "queens", Symbol: "Q", Number: 12}
	KingRank  = FrenchRank{Name: "king", PluralName: "kings", Symbol: "K", Number: 13}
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

// French Suited Cards ----------------------------------------------------------------------------

type FrenchSuitedCard struct {
	Rank FrenchRank
	Suit FrenchSuit
}

func (c FrenchSuitedCard) Name() string {
	return c.Rank.Name + " of " + c.Suit.Name
}

func (c FrenchSuitedCard) Symbol() string {
	return c.Rank.Symbol + c.Suit.Symbol
}

func (c FrenchSuitedCard) Code() string {
	return c.Rank.Symbol + strings.ToUpper(c.Suit.Name[:1])
}

var _ Card = FrenchSuitedCard{}

// Jokers -----------------------------------------------------------------------------------------

type Joker struct {
	Color CardSuitColor
}

func (c Joker) Name() string {
	return c.Color.Name + " joker"
}

func (c Joker) Code() string {
	return "JK" + strings.ToUpper(c.Color.Name[:1])
}

func (c Joker) Symbol() string {
	if c.Color == BlackSuitColor {
		return "Jk☆"
	}

	return "Jk★"
}

var _ Card = Joker{}

// Decks ------------------------------------------------------------------------------------------
/* Ace through King in each of four suits, in the order of FrenchSuits then FrenchRanks. */
func FullFrench() Deck { return FrenchFrom(2) }

/*
	Every suit, with the ace and every rank from lowest up: FrenchFrom(9) is Euchre's 24 cards,

FrenchFrom(7) is Piquet's 32, and FrenchFrom(2) is the full 52.
*/
func FrenchFrom(lowest int) Deck {
	cards := make([]FrenchSuitedCard, 0, len(FrenchSuits)*len(FrenchRanks))
	for _, suit := range FrenchSuits {
		for _, rank := range FrenchRanks {
			if rank.Number == 1 || rank.Number >= lowest {
				cards = append(cards, FrenchSuitedCard{Rank: rank, Suit: suit})
			}
		}
	}
	return NewDeck(cards...)
}

/* Nine through Ace in each suit: 24 cards. */
func StrippedFrench() Deck { return FrenchFrom(9) }

/* A red and a black joker. */
func Jokers() Deck {
	return NewDeck(Joker{Color: RedSuitColor}, Joker{Color: BlackSuitColor})
}

/* The full 52 cards plus both jokers: 54 cards. */
func FullFrenchPlusJokers() Deck { return Concat(FullFrench(), Jokers()) }

// Reading tokens for rules -----------------------------------------------------------------------

// SuitOf maps a token to its suit. Jokers have none and get the zero FrenchSuit, which equals no real
// suit. Pass it to MustFollow.
func SuitOf(d Deck) func(TokenID) FrenchSuit {
	return func(id TokenID) FrenchSuit {
		c, _ := Attr[FrenchSuitedCard](d, id)
		return c.Suit
	}
}

// RankOf maps a token to its rank number: ace 1 through king 13, or ace 14 when aceHigh is set. Jokers
// are 0. Which rank beats which is the game's choice, made by picking this function.
func RankOf(d Deck, aceHigh bool) func(TokenID) int {
	return func(id TokenID) int {
		c, ok := Attr[FrenchSuitedCard](d, id)
		if !ok {
			return 0
		}
		if aceHigh && c.Rank.Number == 1 {
			return 14
		}
		return c.Rank.Number
	}
}
