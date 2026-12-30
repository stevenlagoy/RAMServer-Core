package dice_games

// Die is an object which can be tossed or rolled to get a random number.
type Die struct {
	Faces           uint16
	Pips            []int
	EffectCallbacks []func(roll int)
}

// dieWithNFaces creates a new die with n faces, with the faces bearing pips from 1 to n.
func dieWithNFaces(n uint16) Die {
	s := make([]int, n)
	for i := range s {
		s[i] = i + 1
	}
	return Die{Faces: n, Pips: s}
}

var (
	Coin                       = Die{Faces: 2, Pips: []int{0, 1}}
	BinaryTetraDie             = Die{Faces: 4, Pips: []int{0, 1, 0, 1}}
	TetrahedronDie             = dieWithNFaces(4)
	D4                         = TetrahedronDie
	CubeDie                    = dieWithNFaces(6)
	D6                         = CubeDie
	OctahedronDie              = dieWithNFaces(8)
	D8                         = OctahedronDie
	PentagonalTrapezohedronDie = Die{Faces: 10, Pips: []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}}
	D10                        = PentagonalTrapezohedronDie
	DodecahedronDie            = dieWithNFaces(12)
	D12                        = DodecahedronDie
	IcosahedronDie             = dieWithNFaces(20)
	D20                        = IcosahedronDie
	D60                        = dieWithNFaces(60)
	D120                       = dieWithNFaces(120)
)
