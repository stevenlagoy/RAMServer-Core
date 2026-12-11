package cardgames

type TokenSpec[V any] interface {
	Name() string
	Value() V
}

/* Specification for a deck of cards or a collection of play tokens. */
type DeckSpec[V any, T TokenSpec[V]] interface {
	Tokens() []T
	Size() int // Number of cards in a complete deck
}

type TokenID int

type Token struct {
	Name string
	Data any // Token itself
}

type Deck struct{ Tokens []Token }

func Attr[T any](d Deck, id TokenID) (T, bool) {
	v, ok := d.Tokens[id].Data.(T)
	return v, ok
}

// Reusable Elements of Cards ---------------------------------------------------------------------

/* Multiple suits may share a suit color. */
type CardSuitColor struct {
	Name    string
	HexCode string
}

/* Cards are often grouped by their suit. */
type CardSuit struct {
	Name   string
	Color  CardSuitColor
	Symbol string
}

/* Cards often have a named or numbered rank, which determines their value. */
type CardRank struct {
	Name       string
	PluralName string
	Symbol     string
	Value      int
}

var (
	TwoRank   CardRank = CardRank{"two", "twos", "2", 2}
	ThreeRank CardRank = CardRank{"three", "threes", "3", 3}
	FourRank  CardRank = CardRank{"four", "fours", "4", 4}
	FiveRank  CardRank = CardRank{"five", "fives", "5", 5}
	SixRank   CardRank = CardRank{"six", "sixes", "6", 6}
	SevenRank CardRank = CardRank{"seven", "sevens", "7", 7}
	EightRank CardRank = CardRank{"eight", "eights", "8", 8}
	NineRank  CardRank = CardRank{"nine", "nines", "9", 9}
	TenRank   CardRank = CardRank{"ten", "tens", "10", 10}
)

/* Cards have a name, value, and symbol. They may have ranks, suits, colors, and other features. */
type Card interface {
	TokenSpec[int]
	Symbol() string
}
