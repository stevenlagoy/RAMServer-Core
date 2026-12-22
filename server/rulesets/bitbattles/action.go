package bitbattles

const (
	actionAttack = 1
	actionSwap   = 2
)

type Action interface {
	From() *Player
	To() *Player
	Encode() []byte
}

type SwapMonster struct {
	user *Player
	from *Monster
	to   *Monster
}

type AttackMonster struct {
	attacker *Monster
	defender *Monster
	move     *Move
}
