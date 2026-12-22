package bitbattles

type Move struct {
	moveId      string
	moveType    int // pokemon fire type
	attackType  int // physical or magical
	power       int // attack power
	status      int // status afflicted
	statusPower int // how strong status
	buff        int // buff added
	buffPower   int // how strong buff
	accuracy    int // chance of hitting, bounded 0-100
	uses        int // how many times you can use it
}

func (m Move) Encode() []byte {
	return []byte{
		byte(m.moveType),
		byte(m.attackType),
		byte(m.power),
		byte(m.status),
		byte(m.statusPower),
		byte(m.buff),
		byte(m.buffPower),
		byte(m.accuracy),
		byte(m.uses),
	}
}
