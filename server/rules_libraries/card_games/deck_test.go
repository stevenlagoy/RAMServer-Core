package cardgames

import "testing"

type tok struct{ n string }

func (t tok) Name() string   { return t.n }
func (t tok) Symbol() string { return "<" + t.n + ">" }
func (t tok) Value() int     { return 0 }

type other struct{}

func (other) Name() string   { return "other" }
func (other) Symbol() string { return "?" }
func (other) Value() int     { return 0 }

func TestDeckCombinators(t *testing.T) {
	d := NewDeck(tok{"a"}, tok{"b"}, tok{"c"})
	if d.Size() != 3 || d.Name(1) != "b" || d.Symbol(2) != "<c>" {
		t.Fatalf("deck: %+v", d)
	}
	twice := Multiply(d, 2)
	if twice.Size() != 6 || twice.Name(0) != twice.Name(3) {
		t.Error("Multiply should repeat the tokens under new IDs")
	}
	if both := Concat(d, NewDeck(other{})); both.Size() != 4 || both.Name(3) != "other" {
		t.Error("Concat should append in order")
	}
	kept := Filter(Concat(d, NewDeck(other{})), Where(func(x tok) bool { return x.n != "b" }))
	if kept.Size() != 2 || kept.Name(0) != "a" || kept.Name(1) != "c" {
		t.Errorf("Where must drop tokens of another type and failing tokens: %+v", kept)
	}
	if _, ok := Attr[tok](d, 3); ok {
		t.Error("out of range")
	}
	if v, ok := Attr[tok](d, 2); !ok || v.n != "c" {
		t.Error("Attr should return the data")
	}
	if Multiply(d, 0).Size() != 0 {
		t.Error("zero copies is an empty deck")
	}
}
