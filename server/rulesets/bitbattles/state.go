package bitbattles

import (
	"encoding/binary"
	"fmt"
)

type StatePhase int

const (
	StateBattle StatePhase = iota
	StateFinished
)

type Player struct {
	playerId      string
	monsters      []MonsterState
	active        int
	seenOpponents []bool
}

type PlayerView struct {
	phase          StatePhase
	turn           int
	activePlayerId string
	self           PlayerSelfView
	opponent       PlayerOpponentView
}

type MonsterState struct {
	monsterId string
	currentHp int
	moves     []MoveState
}

type MoveState struct {
	moveId string
	uses   int
}

type PlayerSelfView struct {
	playerId string
	monsters []MonsterState
	active   int
}

type PlayerOpponentView struct {
	opponentId   string
	seenMonsters []SeenMonsters
}

type SeenMonsters struct {
	monsterId string
	currentHp int
	slot      int
	active    bool
}

type State struct {
	players      []Player // All players of the game, in order of their turn order
	activePlayer int
	turnNumber   int // Total number of turns which have passed
	phase        StatePhase
}

// this can be expanded but i add for basic safety
func validatePlayerView(v PlayerView) error {
	if v.phase != StateBattle && v.phase != StateFinished {
		return fmt.Errorf("invalid phase %d", v.phase)
	}

	if v.turn < 0 {
		return fmt.Errorf("turn misformated")
	}

	if v.self.playerId == "" || v.opponent.opponentId == "" || v.activePlayerId == "" {
		return fmt.Errorf("player id misformatted")
	}

	if v.self.playerId != v.activePlayerId && v.opponent.opponentId == v.activePlayerId {
		return fmt.Errorf("active player id does not match players")
	}

	return nil
}

/*
Structure:
u8 int - phase
u32 int - turn number
u16 byte length + bytes - active player id
player self view - title
u16 byte length + bytes - opponent player id
opponent seen monsters - title
*/
func (v PlayerView) Encode() ([]byte, error) {
	if err := validatePlayerView(v); err != nil {
		return nil, err
	}

	encoded := []byte{byte(v.phase)}
	var err error
	encoded, err = appendUint32(encoded, v.turn)
	if err != nil {
		return nil, err
	}

	encoded, err = appendString(encoded, v.activePlayerId)
	if err != nil {
		return nil, err
	}

	encoded, err = appendPlayerSelfView(encoded, v.self)
	if err != nil {
		return nil, err
	}

	encoded, err = appendString(encoded, v.opponent.opponentId)
	if err != nil {
		return nil, err
	}

	encoded, err = appendUint16(encoded, len(v.opponent.seenMonsters))
	if err != nil {
		return nil, err
	}

	for _, monster := range v.opponent.seenMonsters {
		encoded, err = appendSeenMonster(encoded, monster)
		if err != nil {
			return nil, err
		}
	}

	return encoded, nil
}

func (PlayerView) Decode(encoded []byte) (PlayerView, int, error) {
	reader := stateViewReader{data: encoded}
	phase, err := reader.readByte()
	if err != nil {
		return PlayerView{}, 0, err
	}

	view := PlayerView{phase: StatePhase(phase)}
	if view.phase != StateBattle && view.phase != StateFinished {
		return PlayerView{}, 0, fmt.Errorf("Invalid game phase %d", phase)
	}

	turnNumber, err := reader.readUint32()
	if err != nil {
		return PlayerView{}, 0, err
	}
	view.turn, err = uint32ToInt(turnNumber)
	if err != nil {
		return PlayerView{}, 0, err
	}

	view.activePlayerId, err = reader.readString()
	if err != nil {
		return PlayerView{}, 0, err
	}

	view.self, err = decodePlayerSelfView(&reader)
	if err != nil {
		return PlayerView{}, 0, err
	}

	view.opponent.opponentId, err = reader.readString()
	if err != nil {
		return PlayerView{}, 0, err
	}

	seen, err := reader.readUint16()
	if err != nil {
		return PlayerView{}, 0, err
	}

	if seen > 0 {
		view.opponent.seenMonsters = make([]SeenMonsters, 0, seen)
	}

	for i := 0; i < int(seen); i++ {
		monster := SeenMonsters{}
		monster.monsterId, err = reader.readString()
		if err != nil {
			return PlayerView{}, 0, err
		}

		hp, readErr := reader.readUint32()
		if readErr != nil {
			return PlayerView{}, 0, readErr
		}
		monster.currentHp, err = uint32ToInt(hp)
		if err != nil {
			return PlayerView{}, 0, err
		}

		slot, readErr := reader.readUint16()
		if readErr != nil {
			return PlayerView{}, 0, readErr
		}
		monster.slot = int(slot)
		active, readErr := reader.readByte()
		if readErr != nil {
			return PlayerView{}, 0, readErr
		}
		if active > 1 || active < 0 {
			return PlayerView{}, 0, fmt.Errorf("invalid active flag")
		}
		monster.active = active == 1
		view.opponent.seenMonsters = append(view.opponent.seenMonsters, monster)
	}
	if err := validatePlayerView(view); err != nil {
		return PlayerView{}, 0, err
	}

	return view, reader.offset, nil
}

func decodePlayerSelfView(reader *stateViewReader) (PlayerSelfView, error) {
	self := PlayerSelfView{}
	var err error
	self.playerId, err = reader.readString()
	if err != nil {
		return PlayerSelfView{}, err
	}
	active, err := reader.readUint16()
	if err != nil {
		return PlayerSelfView{}, err
	}
	self.active = int(active)

	monsterCount, err := reader.readUint16()
	if err != nil {
		return PlayerSelfView{}, err
	}
	if monsterCount == 0 || active >= monsterCount {
		return PlayerSelfView{}, fmt.Errorf("invalid team details")
	}
	self.monsters = make([]MonsterState, 0, monsterCount)
	for i := 0; i < int(monsterCount); i++ {
		monster := MonsterState{}
		monster.monsterId, err = reader.readString()
		if err != nil {
			return PlayerSelfView{}, err
		}

		hp, readErr := reader.readUint32()
		if readErr != nil {
			return PlayerSelfView{}, readErr
		}
		monster.currentHp, err = uint32ToInt(hp)
		if err != nil {
			return PlayerSelfView{}, err
		}

		moveCount, readErr := reader.readUint16()
		if readErr != nil {
			return PlayerSelfView{}, readErr
		}
		if moveCount > 0 {
			monster.moves = make([]MoveState, 0, moveCount)
		}

		for moveIndex := 0; moveIndex < int(moveCount); moveIndex++ {
			move := MoveState{}
			move.moveId, err = reader.readString()
			if err != nil {
				return PlayerSelfView{}, err
			}

			uses, readErr := reader.readUint32()
			if readErr != nil {
				return PlayerSelfView{}, readErr
			}
			move.uses, err = uint32ToInt(uses)
			if err != nil {
				return PlayerSelfView{}, err
			}
			monster.moves = append(monster.moves, move)
		}
		self.monsters = append(self.monsters, monster)
	}
	return self, nil
}

/*
Structure:
u16 byte length + bytes - playerId
u16 int - active monster
u16 int - monster length
monster encoding - each monster as defined previously
*/
func appendPlayerSelfView(encoded []byte, self PlayerSelfView) ([]byte, error) {
	var err error

	encoded, err = appendString(encoded, self.playerId)
	if err != nil {
		return nil, err
	}

	encoded, err = appendUint16(encoded, self.active)
	if err != nil {
		return nil, err
	}

	encoded, err = appendUint16(encoded, len(self.monsters))
	if err != nil {
		return nil, err
	}

	for _, monster := range self.monsters {
		encoded, err = appendMonsterState(encoded, monster)
		if err != nil {
			return nil, err
		}
	}

	return nil, nil
}

/*
Structure:
u16 byte length + bytes - string
*/
func appendString(encoded []byte, value string) ([]byte, error) {
	if value == "" {
		return nil, fmt.Errorf("cannot encode empty string")
	}
	if len(value) > maxUint16 {
		return nil, fmt.Errorf("string length %d does not fit in uint16", len(value))
	}
	encoded, err := appendUint16(encoded, len(value))
	if err != nil {
		return nil, err
	}
	return append(encoded, value...), nil
}

func appendUint16(encoded []byte, value int) ([]byte, error) {
	if value < 0 || value > maxUint16 {
		return nil, fmt.Errorf("value %d does not fit in uint16", value)
	}
	var buffer [2]byte
	binary.BigEndian.PutUint16(buffer[:], uint16(value))
	return append(encoded, buffer[:]...), nil
}

func appendUint32(encoded []byte, value int) ([]byte, error) {
	if value < 0 || uint64(value) > maxUint32 {
		return nil, fmt.Errorf("value %d does not fit in uint32", value)
	}
	var buffer [4]byte
	binary.BigEndian.PutUint32(buffer[:], uint32(value))
	return append(encoded, buffer[:]...), nil
}

/*
Structure:
u16 byte length + bytes - monster id
u16 int - current monster hp
u16 byte length + moves - monster moves
*/
func appendMonsterState(encoded []byte, monster MonsterState) ([]byte, error) {
	var err error

	encoded, err = appendString(encoded, monster.monsterId)
	if err != nil {
		return nil, err
	}

	encoded, err = appendUint16(encoded, monster.currentHp)
	if err != nil {
		return nil, err
	}

	encoded, err = appendUint16(encoded, len(monster.moves))
	if err != nil {
		return nil, err
	}

	for _, move := range monster.moves {
		encoded, err = appendMoveState(encoded, move)
		if err != nil {
			return nil, err
		}
	}

	return encoded, nil
}

/*
Structure:
u16 byte length + bytes - move id
u16 int - current move uses left
*/
func appendMoveState(encoded []byte, move MoveState) ([]byte, error) {
	var err error

	encoded, err = appendString(encoded, move.moveId)
	if err != nil {
		return nil, err
	}

	encoded, err = appendUint16(encoded, move.uses)
	if err != nil {
		return nil, err
	}

	return encoded, nil
}

/*
Structure:
u16 byte length + bytes - move id
u16 int - current move uses left
*/
func appendSeenMonster(encoded []byte, sm SeenMonsters) ([]byte, error) {
	var err error

	encoded, err = appendString(encoded, sm.monsterId)
	if err != nil {
		return nil, err
	}

	encoded, err = appendUint16(encoded, sm.currentHp)
	if err != nil {
		return nil, err
	}

	encoded, err = appendUint16(encoded, sm.slot)
	if err != nil {
		return nil, err
	}

	if sm.active {
		encoded = append(encoded, 1)
	} else {
		encoded = append(encoded, 0)
	}

	return encoded, nil
}

// reading
type stateViewReader struct {
	data   []byte
	offset int
}

func (r *stateViewReader) read(length int) ([]byte, error) {
	if length < 0 || length > len(r.data)-r.offset {
		return nil, fmt.Errorf("unable to read")
	}

	data := r.data[r.offset : r.offset+length]
	r.offset += length
	return data, nil
}

func (r *stateViewReader) readByte() (byte, error) {
	data, err := r.read(1)
	if err != nil {
		return 0, err
	}
	return data[0], nil
}

func (r *stateViewReader) readUint16() (uint16, error) {
	data, err := r.read(2)
	if err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint16(data), nil
}

func (r *stateViewReader) readUint32() (uint32, error) {
	data, err := r.read(4)
	if err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(data), nil
}

func (r *stateViewReader) readString() (string, error) {
	length, err := r.readUint16()
	if err != nil {
		return "", err
	}
	data, err := r.read(int(length))
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", fmt.Errorf("encoded ID must not be empty")
	}
	return string(data), nil
}

func uint32ToInt(value uint32) (int, error) {
	if uint64(value) > uint64(^uint(0)>>1) {
		return 0, fmt.Errorf("encoded value %d does not fit in int", value)
	}
	return int(value), nil
}

const (
	maxUint16 = int(^uint16(0))
	maxUint32 = uint64(1<<32 - 1)
)
