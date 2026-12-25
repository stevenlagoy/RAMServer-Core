// Package game defines the game-agnostic interface for all pluggable games
// Server core does not directly interpret game rules
// Delegate rules decisions to a Game implementation
package game

// GameState is a game-defined representation of a Match's current progress (board positions, players'
// hands, scores, etc.). The server core does not inspect game states, only the Game implementation which
// produced it. Go does not enforce immutability. By convention, Apply must return a new GameState value
// instead of mutating one in-place. A game built on a struct should copy before modifying rather than
// mutate through a received pointer.
type GameState any

// Game is the immutable rulebook for one kind of game (imagine the Game as everything inside a board
// game's box, like the instructions and pieces). A Game must not store per-match data; all of that lives
// in the GameState value passed into the Game's methods. One Game built and registered with a name serves
// every concurrent Match of that game.
type Game interface {

	// Roles lists every role this game defines, and how many of each a session may hold
	Roles() []RoleSpec

	// NewStateWithSeed returns the initial GameState for a fresh Match using the server-supplied seed.
	// Deterministic games may ignore seed. rosterOrder lists participant IDs in a meaningful order and
	// roles maps each participant ID to their assigned Role.
	NewStateWithSeed(rosterOrder []string, roles map[string]Role, seed int64) GameState

	// LegalActions returns the actions memberID may currently take. Used to answer clients' requests
	// for possible moves, and to validate moves before applying them.
	LegalActions(state GameState, memberID string) []ActionSpec

	// Validate reports whether action is legal given state. Must not mutate state.
	Validate(state GameState, action Action) error

	// Apply returns the GameState after action is applied. Must not mutate in-place (see GameState).
	// Should not do its own validation.
	Apply(state GameState, action Action) GameState

	// ActiveTurn reports which member ID(s) may currently submit Actions. May return empty for phases
	// with no legal actors, but should not return nil.
	ActiveTurn(state GameState) []string

	// Outcome reports whether state is a finished match, and how it ended if so. Should return false
	// as long as play is continuing.
	Outcome(state GameState) (result MatchResult, complete bool)

	// ReadyToStart reports whether a lobby may begin a match, given its roster and each member's ready
	// flag. May depend on number of players present, number ready to start, and whether required roles are filled.
	ReadyToStart(roster map[string]Role, ready map[string]bool) bool

	// ViewFor returns the portion of state visible to memberID, so hidden information can be withheld
	// based on the recipient. Can return the same state to everyone for games with no hidden information.
	ViewFor(state GameState, memberID string) []byte

	// Name is the common name for this game. Use GameID to uniquely identify games, and Name as the
	// user-friendly display name. This should not be capitalized unless the name or title of the game
	// is always capitalized, IE "chess", "Go Fish", "tic-tac-toe", "Chutes and Ladders"
	Name() string

	// MinPlayers gives the minimum number of players needed to begin a round of this game.
	MinPlayers() int32

	// MaxPlayers gives the maximum number of regular players allowed to play this game at once.
	// Further connections may be given another role, such as "spectator."
	MaxPlayers() int32

	// MinExpectedDurationMinutes gives an expected minimum duration of one round of this game in minutes.
	// Games may be shorter than this, but the majority of games will be completed in this amount of time or more.
	MinExpectedDurationMinutes() uint64

	// MaxExpectedDurationMinutes gives an expected maximum duration of one round of this game in seconds.
	// Games may be longer than this, but the majority of games will be completed in this amount of time or less.
	MaxExpectedDurationMinutes() uint64

	// Description is a short, one-sentence summary of the game.
	Description() string

	// AdditionalInformation is any extra information a game wishes to broadcast to clients, like a number
	// or size of teams, available variations, etc. The values will be converted to strings when sent to clients.
	AdditionalInformation() map[string]any
}

type Action struct {
	ID      uint64 // Client-assigned sequence number
	ActorID string
	Payload []byte
}

type TerminationReason string

// MatchResult reports how a completed Match ended
type MatchResult interface {
	GetWinnerIDs() []string
	TerminationReason() TerminationReason
}

// Result is a generic outcome for a game. Games with more specific results or outcomes can implement
// the MatchResult interface.
type Result struct {
	WinnerIDs []string           // ID of any player who won this match
	Scores    map[string]float32 // scores of each player
	Reason    TerminationReason  // reason for the match ending
}

func (r Result) GetWinnerIDs() []string               { return r.WinnerIDs }
func (r Result) TerminationReason() TerminationReason { return r.Reason }
func (r Result) IsDraw() bool                         { return len(r.WinnerIDs) == 0 }

// ActionSpec describes one action a member may currently take. Payload is the same game-defined encoding
// as a client submits to validate or submit an action.
type ActionSpec struct {
	Payload     []byte
	Description string
}

// OutOfTurnActions is an optional interface for a Game in which some actions, like resigning, may be
// submitted by a member who is not in ActiveTurn. Turn checking will be skipped when AllowsOutOfTurn
// returns true, but Validate is still called.
type OutOfTurnActions interface {
	AllowsOutOfTurn(state GameState, action Action) bool
}

// Annotator is an optional interface for a Game which exposes small facts about a state as StateUpdate.annotations.
// Must depend only on state and memberID.
type Annotator interface {
	Annotations(state GameState, memberID string) map[string]string
}

// OwnerRoleAssigner is an optional interface for games that require the session owner to receive a particular
// role. If omitted, the session assigns roles from Roles() order.
type OwnerRoleAssigner interface {
	OwnerRole() Role
}

// LeaveHandler is an optional interface for a Game which decides what happens when a member leaves or
// disconnects mid-match. Returns the state after the member is gone. If Outcome reports that state as
// terminal, the session ends the match.
type LeaveHandler interface {
	OnMemberLeave(state GameState, memberID string) GameState
}

// FormattedStateViewProvider is an optional interface for a Game which can provide a formatted state
// view in response to a FormattedStateRequest from a client. Formatted state views should be ANSI-formatted
// and printable to a console, and may display the current game state in a more understandable or visually-interesting
// way compared to the regular state encoding.
type FormattedStateViewProvider interface {
	FormattedViewFor(state GameState, memberID string) string
}
