package hearts

import (
	"testing"

	cg "github.com/stevenlagoy/ramserver-core/server/rules_libraries/card_games"
)

func TestRandomMatches(t *testing.T) {
	for seed := int64(0); seed < 50; seed++ {
		if err := cg.PlayRandom(Profile(), 4, seed); err != nil {
			t.Fatal(err)
		}
	}
}
