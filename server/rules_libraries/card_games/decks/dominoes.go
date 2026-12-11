package decks

import (
	"fmt"

	. "github.com/stevenlagoy/ramserver-core/server/rules_libraries/card_games"
)

/* Domino with one low and one high nonnegative value. */
type Domino struct {
	HighEnd int // Higher number of pips on this domino
	LowEnd  int // Lower number of pipe on this domino
}

func (d Domino) Name() string {
	return fmt.Sprintf("%d-%d", d.HighEnd, d.LowEnd)
}

func (d Domino) Value() [2]int {
	return [2]int{d.HighEnd, d.LowEnd}
}

var _ TokenSpec[[2]int] = Domino{}

// Double Six Dominoes ----------------------------------------------------------------------------

/* Set of dominoes including every combination of zero to six pips. */
type DoubleSixDominoes struct {
	Dominoes [28]Domino
}

func (d DoubleSixDominoes) Tokens() []Domino {
	return d.Dominoes[:]
}

func (d DoubleSixDominoes) Size() int {
	return len(d.Dominoes)
}

var _ DeckSpec[[2]int, Domino] = DoubleSixDominoes{}

func NewDoubleSixDominoes() DoubleSixDominoes {
	var dominoes DoubleSixDominoes
	i := 0
	for hi := range 7 {
		for lo := range hi + 1 {
			dominoes.Dominoes[i] = Domino{HighEnd: hi, LowEnd: lo}
			i++
		}
	}
	return dominoes
}

// Double Nine Dominoes ---------------------------------------------------------------------------

/* Set of dominoes including every combination of zero to nine pips. */
type DoubleNineDominoes struct {
	Dominoes [55]Domino
}

func (d DoubleNineDominoes) Tokens() []Domino {
	return d.Dominoes[:]
}

func (d DoubleNineDominoes) Size() int {
	return len(d.Dominoes)
}

var _ DeckSpec[[2]int, Domino] = DoubleNineDominoes{}

func NewDoubleNineDominoes() DoubleNineDominoes {
	var dominoes DoubleNineDominoes
	i := 0
	for hi := range 10 {
		for lo := range hi + 1 {
			dominoes.Dominoes[i] = Domino{HighEnd: hi, LowEnd: lo}
			i++
		}
	}
	return dominoes
}

// Double Twelve Dominoes -------------------------------------------------------------------------

/* Set of dominoes including every combination of zero to twelve pips. */
type DoubleTwelveDominoes struct {
	Dominoes [91]Domino
}

func (d DoubleTwelveDominoes) Tokens() []Domino {
	return d.Dominoes[:]
}

func (d DoubleTwelveDominoes) Size() int {
	return len(d.Dominoes)
}

var _ DeckSpec[[2]int, Domino] = DoubleTwelveDominoes{}

func NewDoubleTwelveDominoes() DoubleTwelveDominoes {
	var dominoes DoubleTwelveDominoes
	i := 0
	for hi := range 13 {
		for lo := range hi + 1 {
			dominoes.Dominoes[i] = Domino{HighEnd: hi, LowEnd: lo}
			i++
		}
	}
	return dominoes
}
