package server

import (
	"crypto/subtle"
	"sync"

	"github.com/stevenlagoy/ramserver-core/server/internal/session"
)

// An issued player identity and where it's currently connected
type identity struct {
	reconnectToken string
	displayName    string
	client         *Client          // nil once the connection closes
	session        *session.Session // nil while not in a session
}

// Identities issued since startup; kept in memory only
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

// Binds playerID to c if the token matches, returning the previous connection and session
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

// Records playerID's current session, or nil
func (ids *identities) setSession(playerID string, s *session.Session) {
	ids.mu.Lock()
	defer ids.mu.Unlock()
	if id, ok := ids.byID[playerID]; ok {
		id.session = s
	}
}

// Unbinds c from playerID; false if a newer connection already took over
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
