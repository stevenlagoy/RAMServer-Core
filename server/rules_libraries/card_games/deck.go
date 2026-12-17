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

type Deck struct{ Tokens []Token }

func NewDeck[T Card](items ...T) Deck {
	d := Deck{Tokens: make([]Token, len(items))}
	for i, it := range items {
		d.Tokens[i] = Token{Name: it.Name(), Symbol: it.Symbol(), Data: it}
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

// Token's data as type T. Returns false for unknown IDs or tokens of another type
func Attr[T any](d Deck, id TokenID) (T, bool) {
	var zero T
	if !d.valid(id) {
		return zero, false
	}
	v, ok := d.Tokens[id].Data.(T)
	return v, ok
}

// Joins decks in order
func Concat(ds ...Deck) Deck {
	var out Deck
	for _, d := range ds {
		out.Tokens = append(out.Tokens, d.Tokens...)
	}
	return out
}

// Repeats a deck n times. Copies get distinct IDs.
func Multiply(d Deck, n int) Deck {
	copies := make([]Deck, n)
	for i := range copies {
		copies[i] = d
	}
	return Concat(copies...)
}

func Filter(d Deck, keep func(Token) bool) Deck {
	var out Deck
	for _, t := range d.Tokens {
		if keep(t) {
			out.Tokens = append(out.Tokens, t)
		}
	}
	return out
}

// Addapt a typed test for Filter. Tokens whose data is not a T fail
func Where[T any](pred func(T) bool) func(Token) bool {
	return func(t Token) bool {
		v, ok := t.Data.(T)
		return ok && pred(v)
	}
}
