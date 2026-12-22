package bitbattles

type Monster struct {
	id         string
	hp         int    // health
	pAttack    int    // physical attack
	pDefense   int    // physical defense
	mAttack    int    // magical attack
	mDefense   int    // magical defense
	speed      int    // speed, bro what do you think this means?
	tenacity   int    // chance to do special something? bounded 0-100
	elasticity int    // chance to multiply buffs? bounded 0-100
	moves      []Move // monster moves
}

func (m Monster) Encode() []byte {
	data := []byte{
		byte(m.id),
		byte(m.hp),
		byte(m.pAttack),
		byte(m.pDefense),
		byte(m.mAttack),
		byte(m.mDefense),
		byte(m.speed),
		byte(m.tenacity),
		byte(m.elasticity),
		byte(len(m.moves)),
	}

	for _, move := range m.moves {
		data = append(data, move.Encode()...)
	}

	return data
}
