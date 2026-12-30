package cardgames

// One typed variable in State.Vars. Allows phases to pass information to each other
type Key[T any] struct{ name string }

func NewKey[T any](name string) Key[T] { return Key[T]{name} }

func Get[T any](s *State, k Key[T]) (T, bool) {
	v, ok := s.Vars[k.name].(T)
	return v, ok
}

func Set[T any](s *State, k Key[T], v T) {
	if s.Vars == nil {
		s.Vars = map[string]any{}
	}
	s.Vars[k.name] = v
}
