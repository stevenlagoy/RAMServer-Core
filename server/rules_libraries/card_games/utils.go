package cardgames

import "math/rand/v2"

type Order int

func makeRange(min, max int) []int {
	return makeRangeStepped(min, max, 1)
}

func makeRangeStepped(min, max, step int) []int {
	if max < min {
		return []int{}
	}
	a := make([]int, max-min+1)
	d := 0
	for i := range a {
		d %= step
		if d == 0 {
			a[i] = min + i
		}
		d++
	}
	return a
}

func ShuffleSlice[S ~[]E, E any](s S, seed uint64) {
	r := rand.New(rand.NewPCG(seed, 1024))
	r.Shuffle(len(s), func(i, j int) {
		s[i], s[j] = s[j], s[i]
	})
}
