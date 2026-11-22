package server

import (
	"crypto/subtle"
	"sync"

	"github.com/stevenlagoy/ramserver-core/server/internal/session"
)

// One issued player identity: the secret that proves ownership of it, the connection currently using it,
// and the session it's a member of, so a resuming connection can take its seat back
type identity struct {
	reconnectToken string
	displayName    string
	client         *Client          // the newest authenticated connection; nil once it closes
	session        *session.Session // nil while not in a session
}

// Every identity issued since the server started. Tokens are kept in memory only, so they
// stop working when the server restarts
type identities struct {
	mu   sync.Mutex
	byID map[string]*identity
}

func newIdentities() *identities {
	return &identities{byID: make(map[string]*identity)}
}

// Records a newly issued identity, bound to c
func (ids *identities) register(playerID, reconnectToken, displayName string, c *Client) {
	ids.mu.Lock()
	defer ids.mu.Unlock()
	ids.byID[playerID] = &identity{reconnectToken: reconnectToken, displayName: displayName, client: c}
}

// Binds playerID to c if reconnectToken matches the one issued for it. Returns the identity's display
// name, the connection it was bound to before (which the caller closes: the newest connection wins),
// and the session it's in. ok is false for an unknown playerID or a wrong token
func (ids *identities) resume(playerID, reconnectToken string, c *Client) (displayName string, previous *Client, s *session.Session, ok bool) {
	ids.mu.Lock()
	defer ids.mu.Unlock()
	id, found := ids.byID[playerID]
	if !found || subtle.ConstantTimeCompare([]byte(id.reconnectToken), []byte(reconnectToken)) != 1 {
		return "", nil, nil, false
	}
	previous, id.client = id.client, c
	return id.displayName, previous, id.session, true
}

// Records the session playerID is now in, or nil after leaving one
func (ids *identities) setSession(playerID string, s *session.Session) {
	ids.mu.Lock()
	defer ids.mu.Unlock()
	if id, ok := ids.byID[playerID]; ok {
		id.session = s
	}
}

// Unbinds c from playerID when c's connection closes. Returns false if a newer connection has
// already resumed the identity, in which case c no longer speaks for the player
func (ids *identities) release(playerID string, c *Client) bool {
	ids.mu.Lock()
	defer ids.mu.Unlock()
	id, ok := ids.byID[playerID]
	if !ok || id.client != c {
		return false
	}
	id.client = nil
	return true
}
