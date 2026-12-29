package euchre

import (
	"github.com/stevenlagoy/ramserver-core/server/game"
	cg "github.com/stevenlagoy/ramserver-core/server/games_libraries/card_games"
	"github.com/stevenlagoy/ramserver-core/server/games_libraries/card_games/decks"
)

// Name is the game_id clients send in JoinSessionRequest.
const Name = "euchre"

// Zones are declared once and used as handles everywhere else in the ruleset.
var (
	hands = cg.Hand().WithVisibility(cg.SemiPrivate) // everyone sees how many cards each player holds
	stock = cg.Stock()
	kitty = cg.Kitty()
	trick = cg.Trick()
	won   = cg.Won() // one per team
)

// Variables set by one phase and read by later phases and by scoring.
var (
	trumpKey = cg.NewKey[decks.FrenchSuit]("euchre.trump")
	makerKey = cg.NewKey[cg.PlayerOrder]("euchre.maker")
)

// Profile declares the whole game. Everything a ruleset customizes is visible here.
func Profile() cg.Profile {
	deck := decks.StrippedFrench() // 24 cards, nine through ace
	return cg.Profile{
		Name:         Name,
		Participants: cg.NPairs(2), // four players in two partnerships
		Deck:         deck,
		Zones:        []cg.ZoneSpec{hands, stock, kitty, trick, won},
		Setup:        []cg.SetupStep{cg.Fill(stock), cg.RotateDealer()},
		Phases: []cg.Phase{
			// The dealer submits "deal"; the shuffle and the deal happen then.
			cg.DealPhase(
				cg.Shuffle(stock),
				cg.DealEach(stock, hands, cg.Fixed(5)),
				cg.Transfer(stock, kitty, cg.All), // the four undealt cards
			),
			chooseTrump(),
			cg.TrickTaking(
				cg.TrickZones{Hands: hands, Trick: trick, Won: won},
				cg.TrickConfig{Follow: cg.MustFollow(effectiveSuit(deck)), Strength: strength(deck)},
			),
		},
		Scoring:  cg.ScoreFunc(score),
		MatchEnd: cg.FirstToScore(10),

		AnyTime: []cg.AnyTimeRule{cg.Resign()}, // any player may resign at any time
		OnLeave: cg.EndByScore(),               // if a player leaves, the team with more points wins
		PublicVars: []cg.PublicVar{
			cg.Expose("trump", trumpKey, func(t decks.FrenchSuit) any { return t.Name }),
			cg.Expose("maker", makerKey, func(p cg.PlayerOrder) any { return int(p) }),
		},
	}
}

// New is what the server registers: games.Register(euchre.Name, euchre.New).
func New() game.Game { return cg.MustBuild(Profile()) }

// chooseTrump is a custom phase. The player after the dealer names the trump suit and becomes
// the maker. (Real Euchre offers the turned-up card first; this keeps the example short.)
func chooseTrump() cg.Phase {
	return cg.Phase{
		Name: "choose trump", Kind: "declare",
		Turn: cg.RoundRobin{},
		Actions: cg.ActionFunc(func(s *cg.State, p cg.PlayerOrder) []cg.Action {
			out := make([]cg.Action, len(decks.FrenchSuits))
			for i := range out {
				out[i] = cg.Action{Kind: cg.ActDeclare, Actor: p, Arg: i} // Arg indexes decks.FrenchSuits
			}
			return out
		}),
		Effect: cg.EffectFunc(func(s *cg.State, a cg.Action) error {
			cg.Set(s, trumpKey, decks.FrenchSuits[a.Arg])
			cg.Set(s, makerKey, a.Actor)
			return nil
		}),
		Done: cg.EndFunc(func(s *cg.State) bool { _, ok := cg.Get(s, trumpKey); return ok }),
		Describe: func(d cg.Deck, a cg.Action) string {
			if a.Kind == cg.ActDeclare {
				return "Declare " + decks.FrenchSuits[a.Arg].Name + " as trump"
			}
			return ""
		},
	}
}

// isLeftBower reports whether c is the jack of the other suit of trump's color.
func isLeftBower(c decks.FrenchSuitedCard, trump decks.FrenchSuit) bool {
	return c.Rank == decks.JackRank && c.Suit != trump && c.Suit.Color == trump.Color
}

// effectiveSuit is the suit a card counts as for following suit. The left bower counts as trump,
// so a suit function must be able to read the state.
func effectiveSuit(deck cg.Deck) func(*cg.State, cg.TokenID) decks.FrenchSuit {
	return func(s *cg.State, id cg.TokenID) decks.FrenchSuit {
		c, _ := cg.Attr[decks.FrenchSuitedCard](deck, id)
		if trump, ok := cg.Get(s, trumpKey); ok && isLeftBower(c, trump) {
			return trump
		}
		return c.Suit
	}
}

// strength orders the cards of one trick: right bower, left bower, other trump, then the led suit.
func strength(deck cg.Deck) cg.Strength {
	suit, rank := effectiveSuit(deck), decks.RankOf(deck, true) // ace high
	return func(s *cg.State, id, led cg.TokenID) int {
		trump, _ := cg.Get(s, trumpKey)
		c, _ := cg.Attr[decks.FrenchSuitedCard](deck, id)
		switch {
		case c.Rank == decks.JackRank && c.Suit == trump:
			return 300
		case isLeftBower(c, trump):
			return 290
		case suit(s, id) == trump:
			return 200 + rank(id)
		case suit(s, id) == suit(s, led):
			return 100 + rank(id)
		}
		return 0
	}
}

// score gives the makers a point for three or four tricks and two for all five. If they fail,
// the other team scores two (they "euchred" them).
func score(s *cg.State) []int {
	zones := s.Zones.All(won) // one per team, in team order
	out := make([]int, len(zones))
	maker, _ := cg.Get(s, makerKey)
	makers := int(s.Teams[maker])
	switch tricks := zones[makers].Len() / s.Players; {
	case tricks == 5:
		out[makers] = 2
	case tricks >= 3:
		out[makers] = 1
	default:
		for t := range out {
			if t != makers {
				out[t] = 2
			}
		}
	}
	return out
}
