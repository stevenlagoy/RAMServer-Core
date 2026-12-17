package cardgames

import "github.com/stevenlagoy/ramserver-core/server/game"

/* Full set of features which defines one game. */
type Profile[T TokenSpec[any]] struct {
	Participants ParticipantRules
	Deck         DeckSpec[any, T]
	Zones        []Zone
	Setup        []SetupStep
	Phases       []Phase
	Scoring      ScoringRule
	Termination  any // TerminationRule
}

func NewProfile[T TokenSpec[any]](gameID string) Profile[T] {
	return Profile[T]{}
}

func Build[T TokenSpec[any]](p Profile[T]) game.Game {
	return &game.StubGame{}
}

/*
Example:

Euchre
Set up
 	Form teams
    Create zones
    Set initial scores
	Choose a first dealer
Dealing
	Shuffle the deck
	Deal cards to players clockwise alternating 2 and 3, so everyone gets 5
	Put remainder in the kitty
	Turn up one card from the kitty
	If playing with "farmer's hands" or "ace no face" and a player has an applicable hand:
		Deal is over, no points.
Ordering trump
	Start with player to left of dealer
	Order up:
		Dealer takes the card from the kitty and discards one card from hand to kitty
		Trump is set as the suit turned up
		Going alone:
			If playing "partner's best":
				Maker's partner passes one card to maker
				Maker discards one card to kitty
			Partner sits out
	Pass:
		Continue clockwise
Calling trump: (if none ordered)
	Turn the card in the kitty back over
	Start with player to the left of dealer
	Call a suit: (must not be the suit of the previous turned card)
		Trump is set as the called suit
		Going alone:
			If playing "partner's best":
				Maker's partner passes one card to maker
				Maker discards one card to kitty
			Partner sits out
	Pass:
		Continue clockwise
	If playing "screw the dealer" and is dealers turn to choose:
		Dealer is required to call suit
		May go alone (see above)
	Otherwise if all players pass:
		Deal is over, no points.
Trick taking:
	Start with the player closest to the left of the dealer who is in the round
	Player places a card
	Others must follow suit
	If cannot follow suit:
		May play another card
	Continue clockwise
	When all players play a card:
		Score up
		Right bower beats left bower beats rest of deal trump in order, trick trump in order.
		Cards from the trick go into the winner's won zone
	Repeat until no players hold cards (5 tricks)
Scoring:
	Making trump + 3 or 4 tricks -> 1 point
	Making trump + 5 tricks -> 2 points
	Making trump + going alone + 3 or 4 tricks -> 1 point
	Making trump + going alone partners best + 5 tricks -> 3 points
	Making trump + going alone + 5 tricks -> 4 points
	Euchre (3 or more tricks when not making trump) -> 2 points
	1 or 2 tricks -> 0 points
A team wins when they get 10 or more points.
Otherwise, deal again.


b := NewProfile("euchre")
hands := b.PerPlayer("hand", Private)
kitty := b.Shared("kitty", Hidden)
tricks := b.Shared("trick", Public)
won := b.PerTeam("won", Public)

b.Deck(Strip(NewFullFrenchDeck(), RankAtLeast(Nine)))
b.Setup(Shuffle(), Deal(5).Each(hands).Rest(kitty))
b.Phase(MakeTrump(kitty))
b.Phase(TrickTaking(hands, tricks, won, WithFollow(FollowSuit), WithRanking(EuchreRanking)))
b.DealEnd(AllTricksPlayed(tricks))
b.MatchEnd(FirstToScore(10))
p, err := b.Build() // checks every handle exists, every phase has what it needs

*/
