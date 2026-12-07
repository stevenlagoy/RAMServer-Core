package session

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/stevenlagoy/ramserver-core/server/game"
	"github.com/stevenlagoy/ramserver-core/server/internal/persistence"
	"github.com/stevenlagoy/ramserver-core/server/internal/admin"
)

// Owns the lifetime of every active Session.

type SessionStore struct {
	ctx      context.Context // the server's lifetime
	mu       sync.Mutex
	sessions map[string]storedSession
	persist  persistence.Store
	closing  bool
	workers  sync.WaitGroup
	Metrics  *admin.Metrics
}

type storedSession struct {
	session *Session
	cancel  context.CancelFunc // stops the Session's Run goroutine
}

func NewSessionStore(ctx context.Context, stores ...persistence.Store) *SessionStore {
	if ctx == nil {
		ctx = context.Background()
	}
	var persist persistence.Store
	if len(stores) != 0 {
		persist = stores[0]
	}
	return &SessionStore{
		ctx:      ctx,
		sessions: make(map[string]storedSession),
		persist:  persist,
	}
}

// Starts a new, empty Session for g under gameName. It runs until its last member leaves, it is
// removed, or the store's context is cancelled. The creator must Join it. Caller must ensure id is unique.
func (st *SessionStore) Create(id, gameName string, g game.Game, public bool) (*Session, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.closing || st.ctx.Err() != nil {
		return nil, ErrSessionClosed
	}
	if _, exists := st.sessions[id]; exists {
		return nil, fmt.Errorf("session: id %q already in use", id)
	}
	ctx, cancel := context.WithCancel(st.ctx)
	s := NewSession(id, gameName, g, public, st.persist)
	s.Metrics = st.Metrics
	st.Metrics.Inc(admin.SessionsCreated)
	token, err := generateJoinToken(id)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("generate initial join token: %w", err)
	}
	s.setJoinToken(token)
	s.onEmpty = func() { st.Remove(id) }
	st.sessions[id] = storedSession{session: s, cancel: cancel}
	st.workers.Add(1)
	go func() {
		defer st.workers.Done()
		s.Run(ctx)
	}()
	return s, nil
}

// Returns session for id, if it exists.
func (st *SessionStore) Get(id string) (*Session, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	stored, ok := st.sessions[id]
	// Find by Join Token
	if !ok {
		for _, s := range st.sessions {
			if strings.EqualFold(s.session.joinTokenValue(), id) {
				stored, ok = s, true
			}
		}
	}
	return stored.session, ok
}

// Returns sessions for gameName (or all games if gameName is empty). When publicOnly
// is true, private lobbies are excluded.
func (st *SessionStore) List(gameName string, publicOnly bool) []*Session {
	st.mu.Lock()
	defer st.mu.Unlock()
	var result []*Session
	for _, stored := range st.sessions {
		s := stored.session
		if gameName != "" && s.GameName != gameName {
			continue
		}
		if publicOnly && !s.Public {
			continue
		}
		result = append(result, s)
	}
	return result
}

// Deletes id from the store and stops its Session's Run goroutine
func (st *SessionStore) Remove(id string) {
	st.mu.Lock()
	stored, ok := st.sessions[id]
	delete(st.sessions, id)
	st.mu.Unlock()
	if ok {
		stored.cancel()
	}
}

// Shutdown stops all sessions and waits for their Run goroutines to finish.
// Calling this before closing the persistence store ensures terminal writes complete.
// New sessions cannot be created after shutdown begins.
func (st *SessionStore) Shutdown() {
	st.mu.Lock()
	st.closing = true
	cancels := make([]context.CancelFunc, 0, len(st.sessions))
	for _, stored := range st.sessions {
		cancels = append(cancels, stored.cancel)
	}
	st.mu.Unlock()

	for _, cancel := range cancels {
		cancel()
	}
	st.workers.Wait()
}
