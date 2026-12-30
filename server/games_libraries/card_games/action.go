package cardgames

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/stevenlagoy/ramserver-core/server/game"
)

// ActionKind says what sort of action this is. Rulesets may define their own using
// a value above ActCustom.
type ActionKind uint8

const (
	ActPlay ActionKind = iota + 1
	ActDeclare
	ActDeal
	ActResign
	ActCustom ActionKind = 100
)

// KindSpec describes how an action kind is written as text, including a name, and whether it has a token and a number.
type KindSpec struct {
	Name  string
	Token bool
	Arg   bool
}

var builtinKinds = map[ActionKind]KindSpec{
	ActPlay:    {Name: "play", Token: true},
	ActDeclare: {Name: "declare", Arg: true},
	ActDeal:    {Name: "deal"},
	ActResign:  {Name: "resign"},
}

// Action is comparable, so a submitted action is validated with == against Legal. The server sets Actor
// based on the connection.
type Action struct {
	Kind  ActionKind
	Actor PlayerOrder
	Token TokenID
	Arg   int
}

// codec reads and writes actions as text, with the form: name [card code] [number]. For example, "play
// KS", "declare 1", "deal", "resign". Case is ignored.
type codec struct {
	deck   Deck
	kinds  map[ActionKind]KindSpec
	byName map[string]ActionKind
}

func newCodec(deck Deck, custom map[ActionKind]KindSpec) (codec, error) {
	c := codec{deck: deck, kinds: map[ActionKind]KindSpec{}, byName: map[string]ActionKind{}}
	for k, spec := range builtinKinds {
		c.kinds[k] = spec
	}
	for k, spec := range custom {
		if k < ActCustom {
			return c, fmt.Errorf("action kind %d is reserved by the library; custom kinds can be defined above %d", k, ActCustom)
		}
		c.kinds[k] = spec
	}
	for k, spec := range c.kinds {
		name := strings.ToLower(spec.Name)
		if name == "" || strings.ContainsAny(name, " \t") {
			return c, fmt.Errorf("action kind %d has an invalid name %q", k, spec.Name)
		}
		if _, dup := c.byName[name]; dup {
			return c, fmt.Errorf("two conflicting action kinds are named %q", spec.Name)
		}
		c.byName[name] = k
	}
	return c, nil
}

func (c codec) Encode(a Action) string {
	spec, ok := c.kinds[a.Kind]
	if !ok {
		return fmt.Sprintf("kind%d", a.Kind)
	}
	parts := []string{spec.Name}
	if spec.Token {
		parts = append(parts, c.deck.Code(a.Token))
	}
	if spec.Arg {
		parts = append(parts, strconv.Itoa(a.Arg))
	}
	return strings.Join(parts, " ")
}

func malformed(format string, args ...any) error {
	return fmt.Errorf("%w: %s", game.ErrMalformedAction, fmt.Sprintf(format, args...))
}

// Decode reads the text form of an action. Returned errors wrap game.ErrMalformedAction.
func (c codec) Decode(actor PlayerOrder, text string) (Action, error) {
	f := strings.Fields(text)
	if len(f) == 0 {
		return Action{}, malformed("the action is empty")
	}
	kind, ok := c.byName[strings.ToLower(f[0])]
	if !ok {
		return Action{}, malformed("unknown action kind %q", f[0])
	}
	spec := c.kinds[kind]
	want := 1
	if spec.Token {
		want++
	}
	if spec.Arg {
		want++
	}
	if len(f) != want {
		return Action{}, malformed("%q takes %d value(s), got %d", spec.Name, want-1, len(f)-1)
	}
	a, i := Action{Kind: kind, Actor: actor}, 1
	if spec.Token {
		id, ok := c.deck.ByCode(f[i])
		if !ok {
			return Action{}, malformed("unknown card %q", f[i])
		}
		a.Token, i = id, i+1
	}
	if spec.Arg {
		n, err := strconv.Atoi(f[i])
		if err != nil {
			return Action{}, malformed("%q is not a number", f[i])
		}
		a.Arg = n
	}
	return a, nil
}

// describeDefault is the plain-English text of an action to be used when no phase supplies a better one.
func (c codec) describeDefault(a Action) string {
	spec := c.kinds[a.Kind]
	if spec.Name == "" {
		return fmt.Sprintf("Action %d", a.Kind)
	}
	label := strings.ToUpper(spec.Name[:1]) + spec.Name[1:]
	if spec.Token {
		label += " " + c.deck.Name(a.Token)
	}
	if spec.Arg {
		label += " " + strconv.Itoa(a.Arg)
	}
	return label
}
