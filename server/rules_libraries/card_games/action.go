package cardgames

type ActionKind string

var (
	PlayAction    ActionKind = "play"
	DrawAction    ActionKind = "draw"
	RequestAction ActionKind = "request"
	PassAction    ActionKind = "pass"
	DeclareAction ActionKind = "declare"
)

type Action struct {
	Kind   ActionKind
	Actor  int
	Tokens []TokenID
	Target Order  // other player, if any
	Arg    string // rank asked for, trump declared, etc.
}
