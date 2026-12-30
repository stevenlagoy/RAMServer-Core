package cardgames

import (
	"fmt"
	"strconv"
	"strings"
)

// TokenID identifies one token by its position in the deck.
type TokenID int

// Card is anything that can describe itself to a player.
type Card interface {
	Name() string
	Symbol() string
}

// Coded is an optional interface for a card. Without this, the symbol becomes the code.
type Coded interface{ Code() string }

// Token is one entry in a deck. The game piece itself is held in Data.
type Token struct {
	Name   string
	Symbol string
	Code   string
	Data   any
}

// Deck is the list of tokens used in a match, which does not change during play.
type Deck struct{ Tokens []Token }

func NewDeck[T Card](items ...T) Deck {
	d := Deck{Tokens: make([]Token, len(items))}
	for i, it := range items {
		code := it.Symbol()
		if c, ok := any(it).(Coded); ok {
			code = c.Code()
		}
		d.Tokens[i] = Token{Name: it.Name(), Symbol: it.Symbol(), Code: code, Data: it}
	}
	return d
}

func (d Deck) Size() int { return len(d.Tokens) }

func (d Deck) valid(id TokenID) bool { return id >= 0 && int(id) < len(d.Tokens) }

func (d Deck) Name(id TokenID) string {
	if !d.valid(id) {
		return ""
	}
	return d.Tokens[id].Name
}

func (d Deck) Symbol(id TokenID) string {
	if !d.valid(id) {
		return ""
	}
	return d.Tokens[id].Symbol
}

func (d Deck) Code(id TokenID) string {
	if !d.valid(id) {
		return ""
	}
	return d.Tokens[id].Code
}

// ByCode finds a token by its code, ignoring case.
func (d Deck) ByCode(code string) (TokenID, bool) {
	for i, t := range d.Tokens {
		if strings.EqualFold(t.Code, code) {
			return TokenID(i), true
		}
	}
	return 0, false
}

// CheckCodes reports a token code that is empty, contains whitespace, or is used twice.
func (d Deck) CheckCodes() error {
	seen := map[string]int{}
	for i, t := range d.Tokens {
		if t.Code == "" || strings.ContainsAny(t.Code, " \t\n") {
			return fmt.Errorf("deck: token %d (%s) has an invalid code %q", i, t.Name, t.Code)
		}
		key := strings.ToUpper(t.Code)
		if prev, dup := seen[key]; dup {
			return fmt.Errorf("deck: tokens %d and %d share the code %q", prev, i, t.Code)
		}
		seen[key] = i
	}
	return nil
}

// Attr returns a token's data as type T. Returns false for unknown IDs or tokens of another type.
func Attr[T any](d Deck, id TokenID) (T, bool) {
	var zero T
	if !d.valid(id) {
		return zero, false
	}
	v, ok := d.Tokens[id].Data.(T)
	return v, ok
}

// Concat joins decks in order.
func Concat(ds ...Deck) Deck {
	var out Deck
	for _, d := range ds {
		out.Tokens = append(out.Tokens, d.Tokens...)
	}
	return out
}

// Multiply repeats a deck n times. Copies get distinct IDs and numbers are added to tokens' codes.
func Multiply(d Deck, n int) Deck {
	var out Deck
	for copy := 0; copy < n; copy++ {
		for _, t := range d.Tokens {
			if copy > 0 {
				t.Code += "#" + strconv.Itoa(copy+1)
			}
			out.Tokens = append(out.Tokens, t)
		}
	}
	return out
}

func KeepTokens(d Deck, keep func(Token) bool) Deck {
	var out Deck
	for _, t := range d.Tokens {
		if keep(t) {
			out.Tokens = append(out.Tokens, t)
		}
	}
	return out
}

// Where adapts a typed test for KeepTokens. Tokens whose data is not a T fail the test.
func Where[T any](pred func(T) bool) func(Token) bool {
	return func(t Token) bool {
		v, ok := t.Data.(T)
		return ok && pred(v)
	}
}
