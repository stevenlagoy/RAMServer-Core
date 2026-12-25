package game

import "fmt"

// Factory constructs a fresh Game instance. Games are stateless, so this just returns the same instance
// most of the time. This can be useful for Games which have to load a lot of data for setup.
type Factory func() Game

// Registry is the server's library of available Games. Each server owns its own Registry so tests can
// register different sets of games per server instance.
type Registry struct {
	games map[string]Factory
}

func NewRegistry() *Registry {
	return &Registry{games: make(map[string]Factory)}
}

// Register makes a game available under a given gameID. Panics on duplicate names.
func (r *Registry) Register(gameID string, factory Factory) {
	if _, exists := r.games[gameID]; exists {
		panic(fmt.Sprintf("game: duplicate registration for %q", gameID))
	}
	r.games[gameID] = factory
}

// New returns a game from the given gameID. Returns an error if the game is not found.
func (r *Registry) New(gameID string) (Game, error) {
	factory, ok := r.games[gameID]
	if !ok {
		return nil, fmt.Errorf("game: unknown game %q", gameID)
	}
	return factory(), nil
}

// RegisteredGameIDs lists every registered game's ID.
func (r *Registry) RegisteredGameIDs() []string {
	names := make([]string, 0, len(r.games))
	for name := range r.games {
		names = append(names, name)
	}
	return names
}
