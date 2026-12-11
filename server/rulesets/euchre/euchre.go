package euchre

import (
	"slices"

	. "github.com/stevenlagoy/ramserver-core/server/rules_libraries/card_games"
)

var euchreProf = Profile[int, FrenchCardContext, FrenchSuitedCard]{
	Participants: NPairs(2).Clockwise(),
	Deck:         NewStrippedFrenchDeck(),
	Zones: slices.Concat(
		NPlayerHands(4),
		[]Zone{TrickZone, KittyZone},
		NWonZones(2),
	),
	Setup: []SetupStep{Shuffle(), DealNEvenly(5, playerhands, deck, kitty)},
	Phases: []Phase{
		{"making trump"},
		// Something else for discarding a card or taking teammate's cards
		{"taking tricks", TrickTaking{FollowRule: FollowSuit}},
	},
	Scoring:     PointScoring,
	Termination: AllTricksPlayed,
}

var goFishProf = Profile[int, FrenchCardContext, FrenchSuitedCard]{
	Participants: NtoMPlayer(3, 6).Clockwise(),
	Deck:         NewFullFrenchDeck(),
	Zones: slices.Concat(
		NPlayerHands(6),
		[]Zone{StockZone}, // Pool
		NWonZones(6),
	),
	Setup: []SetupStep{Shuffle(), DealNEvenly(7, playerhands, deck, stock)},
	Phases: []Phase{
		{"fish for cards", Request{
			RequestForm:           RequestRankFromPlayer,
			ContinueOnSuccess:     true,
			FailureSearchFromZone, // Turn is restored if a catch is made
		}},
	},
	Scoring:     PointScoring,
	Termination: AllPlayersOut,
}

var warProf = Profile[int, FrenchCardContext, FrenchSuitedCard]{
	Participants: TwoPlayer,
	Deck:         NewFullFrenchDeck(),
	Zones: slices.Concat(
		NPlayerHands(2),
		NWonZones(2),
		[]Zone{TrickZone}, // battle zone
	),
	Setup: []SetupStep{Shuffle(), DealAllEvenly(playerhands, deck, player1hand)},
	Phases: []Phase{
		{"battle", War{SimultaneousReveal: true, HigherWins: true}},
	},
	Scoring:     LastStandingWins,
	Termination: EmptyHand,
}
