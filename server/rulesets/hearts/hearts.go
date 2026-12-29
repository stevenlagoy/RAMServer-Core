package hearts

import (
	"github.com/stevenlagoy/ramserver-core/server/game"
	cg "github.com/stevenlagoy/ramserver-core/server/games_libraries/card_games"
	"github.com/stevenlagoy/ramserver-core/server/games_libraries/card_games/decks"
)

const Name = "hearts"

var (
	hands = cg.Hand()
	stock = cg.Stock()
	trick = cg.Trick()
	taken = cg.Won()
)

func Profile() cg.Profile {
	deck := decks.FullFrench()
	suit, rank := decks.SuitOf(deck), decks.RankOf(deck, true)

	return cg.Profile{
		Name:         Name,
		Participants: cg.NPlayer(4),
		Deck:         deck,
		Zones:        []cg.ZoneSpec{hands, stock, trick, taken},
		Setup: []cg.SetupStep{
			cg.Fill(stock), cg.Shuffle(stock), cg.RotateDealer(),
			cg.DealEach(stock, hands, cg.All),
		},
		Phases: []cg.Phase{
			cg.TrickTaking(
				cg.TrickZones{Hands: hands, Trick: trick, Won: taken},
				cg.TrickConfig{
					Follow: cg.MustFollow(cg.Static(suit)),
					Strength: func(s *cg.State, id, led cg.TokenID) int {
						if suit(id) != suit(led) {
							return 0
						}
						return rank(id)
					},
				},
			),
		},
		Scoring:  cg.ScoreByZone(taken, penalty(deck)),
		MatchEnd: cg.ScoreLimit(100, cg.LowestWins),
		AnyTime:  []cg.AnyTimeRule{cg.Resign()},
	}
}

func penalty(deck cg.Deck) func(cg.TokenID) int {
	return func(id cg.TokenID) int {
		c, _ := cg.Attr[decks.FrenchSuitedCard](deck, id)
		switch {
		case c.Suit == decks.HeartsSuit:
			return 1
		case c.Suit == decks.SpadesSuit && c.Rank == decks.QueenRank:
			return 13
		}
		return 0
	}
}

// What the server registers.
func New() game.Game { return cg.MustBuild(Profile()) }
