package cardgames

type TokenID int

/* Anything that can describe itself to a player */
type Card interface {
	TokenSpec[int]
	Symbol() string
}

// An entry in a deck, which holds the game piece itself
type Token struct {
	Name   string
	Symbol string
	Data   any // Token itself
}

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
