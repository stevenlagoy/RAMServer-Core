package dice_games

import (
	"fmt"
	"math/rand/v2"
)

// Roll rolls the die, applies the effect callback, and returns the number rolled.
func (d Die) Roll() int {
	rollIndex := rand.IntN(len(d.Pips))
	var roll int
	var effect func(int)
	if rollIndex >= len(d.Pips) {
		roll = d.Pips[rollIndex]
	} else {
		panic(fmt.Sprintf("Die with %d faces must have %d pips, only had %d", d.Faces, d.Faces, len(d.Pips)))
	}
	if rollIndex >= len(d.EffectCallbacks) {
		effect = d.EffectCallbacks[roll]
		if effect != nil {
			effect(roll)
		}
	}
	return roll
}

// RollNTimes rolls the die n times and returns the values that were rolled.
func (d Die) RollNTimes(n int) []int {
	rolls := make([]int, n)
	for i := range rolls {
		rolls[i] = d.Roll()
	}
	return rolls
}

// RollNTimesWithAdvantageHigh rolls the die n times and returns the highest value which was rolled.
func (d Die) RollNTimesWithAdvantageHigh(n int) (rolls []int, highest int) {
	rolls = d.RollNTimes(n)
	highest = rolls[0]
	for _, val := range rolls {
		if val > highest {
			highest = val
		}
	}
	return
}

// RollWithAdvantageLow rolls the die twice and returns the lower of the two rolls.
func (d Die) RollWithAdvantageLow() (rolls []int, lowest int) {
	return d.RollNTimesWithAdvantageHigh(2)
}

// RollNTimesWithAdvantageLow rolls the die n times and returns the lowest value which was rolled.
func (d Die) RollNTimesWithAdvantageLow(n int) (rolls []int, lowest int) {
	rolls = d.RollNTimes(n)
	lowest = rolls[0]
	for _, val := range rolls {
		if val < lowest {
			lowest = val
		}
	}
	return
}

// RollWithAdvantageHigh rolls the die twice and returns the higher of the two rolls.
func (d Die) RollWithAdvantageHigh() (rolls []int, highest int) {
	return d.RollNTimesWithAdvantageHigh(2)
}

// nDs rolls n s-sided dice and returns the values which were rolled.
func nDs(n int, s uint16) []int {
	var out = make([]int, n)
	for i := range out {
		out[i] = dieWithNFaces(s).Roll()
	}
	return out
}

// nDsPlusC rolls n s-sided die and returns the sum of the values which were rolled plus C.
func nDsPlusC(n int, s uint16, c int) (sum int) {
	sum = c
	for range n {
		sum += dieWithNFaces(s).Roll()
	}
	return
}

// nDsSum rolls n s-sided die and returns the sum of the values which were rolled.
func nDsSum(n int, s uint16) (sum int) {
	return nDsPlusC(n, s, 0)
}

// nDsL rolls n s-sided die and returns the sum of the values which were rolled, minus the lowest value rolled.
func nDsL(n int, s uint16) (sum int) {
	roll := nDs(n, s)
	L := roll[0]
	for _, val := range roll {
		if val < L {
			L = val
		}
	}
	return nDsPlusC(n, s, -L)
}

// nDsH rolls n s-sided die and returns the sum of the values which were rolled, minus the highest value rolled.
func nDsH(n int, s uint16) (sum int) {
	roll := nDs(n, s)
	H := roll[0]
	for _, val := range roll {
		if val > H {
			H = val
		}
	}
	return nDsPlusC(n, s, -H)
}

// nDsThreshold rolls n s-sided die and returns the number of them which roll at or above a threshold
// value. For rolls at or below a threshold value, use n - nDsThreshold(n, s, threshold+1).
func nDsThreshold(n int, s uint16, threshold int) int {
	roll := nDs(n, s)
	pass := 0
	for _, val := range roll {
		if val >= threshold {
			pass++
		}
	}
	return pass
}

// Roll rolls all of the given Dice and returns the values which were rolled.
func Roll(d ...Die) []int {
	var out = make([]int, len(d))
	for i := range out {
		out[i] = d[i].Roll()
	}
	return out
}

// RollSum rolls n s-sided die and returns the sum of the values which were rolled.
func RollSum(d ...Die) (sum int) {
	sum = 0
	for i := range d {
		sum += d[i].Roll()
	}
	return
}
