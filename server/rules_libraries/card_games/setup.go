package cardgames

/* Step taken before the start of a match. */
type SetupStep func(...any) any

func Shuffle[V any, C any](
	Tokens []TokenSpec[V, C],
	randomSeed uint64,
) []TokenSpec[V, C] {
	ShuffleSlice(Tokens, randomSeed) // Need to check that this doesn't mutate something unintentionally, ShuffleSlice shuffles in-place
	return Tokens
}

var _ SetupStep = Shuffle

func DealToZone[V any, C any](
	Zone *Zone,
	Tokens []*TokenSpec[V, C],
) {
}

var _ SetupStep = DealToZone

func DealNEvenly[V any, C any](
	n int,
	Zones []*Zone,
	Tokens []*TokenSpec[V, C],
	ExtrasZone *Zone,
) {
	for i, zone := range Zones {
		tokens := Tokens[n*i : n*(i+1)]
		DealToZone[V, C](zone, tokens)
	}
	tokens := Tokens[len(Zones)*n:]
	DealToZone[V, C](ExtrasZone, tokens)
}

func DealAllEvenly[V any, C any](
	Zones []*Zone,
	Tokens []*TokenSpec[V, C],
	ExtrasZone *Zone,
) {
	perZone := len(Tokens) / len(Zones)
	DealNEvenly(perZone, Zones, Tokens, ExtrasZone)
}

var _ SetupStep = DealAllEvenly
