package cardgames

import "math/rand/v2"

type PlayerOrder int

const Spectator PlayerOrder = -1

type TeamOrder int

func makeRange(min, max int) []int { return makeRangeStepped(min, max, 1) }

func makeRangeStepped(min, max, step int) []int {
	if step < 1 {
		step = 1
	}
	out := []int{}
	for v := min; v <= max; v += step {
		out = append(out, v)
	}
	return out
}

func ShuffleSlice[S ~[]E, E any](s S, seed uint64) {
	r := rand.New(rand.NewPCG(seed, 1024))
	r.Shuffle(len(s), func(i, j int) {
		s[i], s[j] = s[j], s[i]
	})
}
