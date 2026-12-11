package decks

import . "github.com/stevenlagoy/ramserver-core/server/rules_libraries/card_games"

// Ranks and Suits and Themes ---------------------------------------------------------------------

type TarotRank CardRank

var (
	OneRank           TarotRank = TarotRank{"one", "ones", "1", 1}
	TarotJackRank     TarotRank = TarotRank{"jack", "jacks", "J", 11}
	TarotCavalierRank TarotRank = TarotRank{"cavalier", "cavaliers", "C", 12}
	TarotQueenRank    TarotRank = TarotRank{"queen", "queens", "Q", 13}
	TarotKingRank     TarotRank = TarotRank{"king", "kings", "K", 14}
)
var TarotRanks = [...]TarotRank{
	TarotRank(OneRank),
	TarotRank(TwoRank),
	TarotRank(ThreeRank),
	TarotRank(FourRank),
	TarotRank(FiveRank),
	TarotRank(SixRank),
	TarotRank(SevenRank),
	TarotRank(EightRank),
	TarotRank(NineRank),
	TarotRank(TenRank),
	TarotRank(TarotJackRank),
	TarotRank(TarotCavalierRank),
	TarotRank(TarotQueenRank),
	TarotRank(TarotKingRank),
}
var TarotRankFromValue = map[int]TarotRank{
	1:  TarotRank(OneRank),
	2:  TarotRank(TwoRank),
	3:  TarotRank(ThreeRank),
	4:  TarotRank(FourRank),
	5:  TarotRank(FiveRank),
	6:  TarotRank(SixRank),
	7:  TarotRank(SevenRank),
	8:  TarotRank(EightRank),
	9:  TarotRank(NineRank),
	10: TarotRank(TenRank),
	11: TarotRank(TarotJackRank),
	12: TarotRank(TarotCavalierRank),
	13: TarotRank(TarotQueenRank),
	14: TarotRank(TarotKingRank),
}

type TarotTheme string

var (
	AgesTheme     TarotTheme = "the four ages"
	TimesTheme    TarotTheme = "the four times of day"
	ElementsTheme TarotTheme = "the four elements"
	LeisuresTheme TarotTheme = "the four leisures"
	SeasonsTheme  TarotTheme = "the four seasons"
	GameTheme     TarotTheme = "the game"
	FollyTheme    TarotTheme = "folly"
)

// Tarot Cards ------------------------------------------------------------------------------------

type TarotCard Card

type TarotPipCard struct {
	Rank TarotRank
	Suit FrenchSuit
}

func (c TarotPipCard) Name() string {
	return c.Rank.Name + " of " + c.Suit.Name
}

func (c TarotPipCard) Value() int {
	return c.Rank.Value
}

func (c TarotPipCard) Symbol() string {
	return c.Rank.Symbol + c.Suit.Symbol
}

var _ TarotCard = TarotPipCard{}

type TarotTrumpCard struct {
	Theme  TarotTheme
	Number int
	symbol string
	name   string
}

func (c TarotTrumpCard) Name() string {
	return c.name
}

func (c TarotTrumpCard) Value() int {
	return c.Number
}

func (c TarotTrumpCard) Symbol() string {
	return c.symbol
}

var _ TarotCard = TarotTrumpCard{}

type TarotFoolCard struct {
	Number int
	symbol string
	name   string
}

func (c TarotFoolCard) Name() string {
	return c.name
}

func (c TarotFoolCard) Value() int {
	return c.Number
}

func (c TarotFoolCard) Symbol() string {
	return c.symbol
}

var _ TarotCard = TarotFoolCard{}

// Tarot Nouveau Deck -----------------------------------------------------------------------------

type TarotNouveauDeck struct {
	Cards [78]TarotCard
}

func (d TarotNouveauDeck) Tokens() []TarotCard {
	return d.Cards[:]
}

func (d TarotNouveauDeck) Size() int {
	return len(d.Cards)
}

var _ DeckSpec[int, TarotCard] = TarotNouveauDeck{}

func NewTarotNouveauDeck() TarotNouveauDeck {
	var deck TarotNouveauDeck
	i := 0
	// Pip cards and court
	for _, suit := range FrenchSuits {
		for _, rank := range TarotRanks {
			deck.Cards[i] = TarotPipCard{
				Rank: rank,
				Suit: suit,
			}
			i++
		}
	}
	// Trump cards and fool
	fool := TarotFoolCard{Number: 0, symbol: "🃠", name: "the fool"}
	var trumpCards [21]TarotTrumpCard = [21]TarotTrumpCard{
		{Theme: FollyTheme, Number: 1, symbol: "🃡", name: "individual folly"},
		{Theme: AgesTheme, Number: 2, symbol: "🃢", name: "childhood"},
		{Theme: AgesTheme, Number: 3, symbol: "🃣", name: "youth"},
		{Theme: AgesTheme, Number: 4, symbol: "🃤", name: "maturity"},
		{Theme: AgesTheme, Number: 5, symbol: "🃥", name: "old age"},
		{Theme: TimesTheme, Number: 6, symbol: "🃦", name: "morning"},
		{Theme: TimesTheme, Number: 7, symbol: "🃧", name: "afternoon"},
		{Theme: TimesTheme, Number: 8, symbol: "🃨", name: "evening"},
		{Theme: TimesTheme, Number: 9, symbol: "🃩", name: "night"},
		{Theme: ElementsTheme, Number: 10, symbol: "🃪", name: "earth & air"},
		{Theme: ElementsTheme, Number: 11, symbol: "🃫", name: "water & fire"},
		{Theme: LeisuresTheme, Number: 12, symbol: "🃬", name: "dance"},
		{Theme: LeisuresTheme, Number: 13, symbol: "🃭", name: "shopping"},
		{Theme: LeisuresTheme, Number: 14, symbol: "🃮", name: "open air"},
		{Theme: LeisuresTheme, Number: 15, symbol: "🃯", name: "visual arts"},
		{Theme: SeasonsTheme, Number: 16, symbol: "🃰", name: "spring"},
		{Theme: SeasonsTheme, Number: 17, symbol: "🃱", name: "summer"},
		{Theme: SeasonsTheme, Number: 18, symbol: "🃲", name: "autumn"},
		{Theme: SeasonsTheme, Number: 19, symbol: "🃳", name: "winter"},
		{Theme: GameTheme, Number: 20, symbol: "🃴", name: "the game"},
		{Theme: FollyTheme, Number: 21, symbol: "🃵", name: "collective folly"},
	}
	deck.Cards[i] = fool
	i++
	for _, card := range trumpCards {
		deck.Cards[i] = card
		i++
	}
	return deck
}
