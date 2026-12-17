package euchre

import (
	"slices"

	. "github.com/stevenlagoy/ramserver-core/server/rules_libraries/card_games"
	"github.com/stevenlagoy/ramserver-core/server/rules_libraries/card_games/decks"
)

func profile() {
	var euchre = NewProfile("euchre")
	hands := euchre.PerPlayer("hand", Private)
	kitty = euchre.Shared("kitty", Hidden)
	tricks = euchre.Shared("trick", Public)
	won := euchre.PerTeam("won", Public)

	euchre.Deck(Strip(NewFullFrenchDeck(), RankAtLeast(Nine)))
	euchre.Setup(Shuffle(), Deal(5).Each(hands).Rest(kitty))
	euchre.Phase(MakeTrump(kitty))
	euchre.Phase(TrickTaking(hands, tricks, won, WithFollow(FollowSuit), WithRanking(EuchreRanking)))
	euchre.DealEnd(AllTricksPlayed(tricks))
	euchre.MatchEnd(FirstToScore(10))
	p, err := euchre.Build()
}

var euchreProf = Profile[decks.FrenchCard]{
	Participants: NPairs(2).Clockwise(),
	Deck:         decks.NewStrippedFrenchDeck(),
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

// var goFishProf = Profile[int, FrenchCardContext, FrenchSuitedCard]{
// 	Participants: NtoMPlayer(3, 6).Clockwise(),
// 	Deck:         NewFullFrenchDeck(),
// 	Zones: slices.Concat(
// 		NPlayerHands(6),
// 		[]Zone{StockZone}, // Pool
// 		NWonZones(6),
// 	),
// 	Setup: []SetupStep{Shuffle(), DealNEvenly(7, playerhands, deck, stock)},
// 	Phases: []Phase{
// 		{"fish for cards", Request{
// 			RequestForm:           RequestRankFromPlayer,
// 			ContinueOnSuccess:     true,
// 			FailureSearchFromZone, // Turn is restored if a catch is made
// 		}},
// 	},
// 	Scoring:     PointScoring,
// 	Termination: AllPlayersOut,
// }

// var warProf = Profile[int, FrenchCardContext, FrenchSuitedCard]{
// 	Participants: TwoPlayer,
// 	Deck:         NewFullFrenchDeck(),
// 	Zones: slices.Concat(
// 		NPlayerHands(2),
// 		NWonZones(2),
// 		[]Zone{TrickZone}, // battle zone
// 	),
// 	Setup: []SetupStep{Shuffle(), DealAllEvenly(playerhands, deck, player1hand)},
// 	Phases: []Phase{
// 		{"battle", War{SimultaneousReveal: true, HigherWins: true}},
// 	},
// 	Scoring:     LastStandingWins,
// 	Termination: EmptyHand,
// }

/*
Addiction
1 Player
Standard Deck
Layout building game


Canasta
Double deck


Crazy Eights
2 to 4 players
Standard deck
Shedding game


Dominoes
Dominoes
Shedding / layout building game


Egyptian Ratscrew


Euchre
4 players 2 teams
Stripped deck
Trick-taking game


Go Fish
3 to 6 players
Standard deck
Matching game


Hearts
4 players
Standard deck
Trick-taking game


Pinocle



Quadrominoes
Quadrominoes
Shedding / layout building game


Rook
Rook Deck
Hidden teams
Trick taking game


Rummy
Matching game


Solitaire
1 player
Standard deck
Building game


Spades
Trick-taking game


Spit
2 players
Standard deck
No turns
Shedding game


Twenty Nine



Twochre
5 players, 2 teams
Stripped deck (plus 2 of clubs)
Trick-taking game



Uno
Uno deck
Shedding game


War
2 players
Standard deck
War type game

*/
