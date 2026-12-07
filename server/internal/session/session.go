package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"log"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"github.com/stevenlagoy/ramserver-core/server/game"
	"github.com/stevenlagoy/ramserver-core/server/internal/admin"
	"github.com/stevenlagoy/ramserver-core/server/internal/match"
	"github.com/stevenlagoy/ramserver-core/server/internal/persistence"
	"github.com/stevenlagoy/ramserver-core/server/internal/transport"
)

// Anything a Session can deliver bytes to. Satisfied by *server.Client.
type Sender interface {
	Send(message []byte)
}

// Once client's participation in a Session's lobby.
type Member struct {
	ClientID    string
	DisplayName string // cosmetic label from AuthRequest
	Sender      Sender
	Role        game.Role
	Ready       bool
	Connected   bool  // false while their seat is held for a reconnect
	Accepted    int64 // actions the game applied for this member
	Rejected    int64 // actions refused for this member

	graceGen   uint64      // bumped on each disconnect so stale expiries are ignored
	graceTimer *time.Timer // removes the member when the grace period ends
}

// One completed round for Session history and leaderboards
type MatchResult struct {
	Turns       int
	Result      game.MatchResult
	EndReason   transport.MatchEndReason
	Seed        int64
	RosterOrder []string
	Roles       map[string]game.Role
	Actions     []game.Action
}

// Reasons for a match ended by a player leaving or not reconnecting in time
const (
	forfeitTermination    game.TerminationReason = "FORFEIT"
	disconnectTermination game.TerminationReason = "DISCONNECT"
)

// Sole actor for everything that happens within: Run goroutine owns members,
// history, and current Match. Other methods communicate over a channel.
type Session struct {
	ID       string
	GameName string
	Game     game.Game
	Public   bool

	// Optional administration counters
	Metrics *admin.Metrics
	closed  atomic.Bool // set by Close

	inbox     chan sessionMsg
	persist   persistence.Store
	createdAt time.Time
	stopped   chan struct{} // closed when Run returns, so callers stop waiting on a Session that will never answer
	onEmpty   func()        // set by SessionStore before Run starts; called when the last member leaves

	// Owned by the Session.Run goroutine.
	matchNumber       int
	matchStartedAt    time.Time
	matchParticipants []persistence.ParticipantRecord
	matchActions      []persistence.ActionRecord

	// Below owned exclusively by Run goroutine

	order        []string // join order, order[0] is current owner
	members      map[string]*Member
	history      []MatchResult
	current      *match.Match
	stateVersion uint64
	emptied      bool // the last member left, so Run returns instead of handling more messages

	created    time.Time
	lastActive time.Time
	joinToken  atomic.Pointer[string]
}

func (s *Session) setJoinToken(token string) {
	s.joinToken.Store(&token)
}

func (s *Session) joinTokenValue() string {
	token := s.joinToken.Load()
	if token == nil {
		return ""
	}
	return *token
}

// Creates an empty Session; its creator joins through Join like any other member
func NewSession(
	id, gameName string,
	g game.Game,
	public bool,
	persist persistence.Store,
) *Session {
	s := &Session{
		ID:           id,
		GameName:     gameName,
		Game:         g,
		Public:       public,
		inbox:        make(chan sessionMsg),
		stopped:      make(chan struct{}),
		members:      make(map[string]*Member),
		persist:      persist,
		createdAt:    time.Now().UTC(),
		stateVersion: 1,
	}
	s.created = time.Now()
	s.lastActive = s.created
	return s
}

// Returns current lobby owner
func (s *Session) owner() string {
	if len(s.order) == 0 {
		return ""
	}
	return s.order[0]
}

// Envelopes request Run processes
type sessionMsg struct {
	join              *joinMsg
	leave             *leaveMsg
	setReady          *setReadyMsg
	submit            *submitMsg
	legalMoves        *legalMovesMsg
	publicInfo        *publicInfoMsg
	info              *infoMsg
	history           *historyMsg
	disconnect        *disconnectMsg
	resume            *resumeMsg
	expire            *expireMsg
	closeReq          *closeMsg
	generateJoinToken *generateJoinTokenMsg
}

type disconnectMsg struct {
	clientID string
	sender   Sender // the connection that closed
	grace    time.Duration
}
type resumeMsg struct {
	clientID       string
	reconnectToken string
	seq            uint64 // AuthRequest sequence to reply to
	sender         Sender
	reply          chan error
}
type expireMsg struct {
	clientID string
	gen      uint64 // graceGen when the timer started
}

type submitMsg struct {
	action           game.Action
	sessionID        string
	expectedStateVer uint64
	sender           Sender
}
type joinMsg struct {
	clientID    string
	displayName string
	seq         uint64 // request sequence, echoed on the joiner's StateUpdate
	sender      Sender
	reply       chan error
}
type publicInfoMsg struct {
	reply chan transport.SessionInfo
}
type historyMsg struct {
	reply chan []transport.MatchResult
}
type generateJoinTokenMsg struct {
	clientID string
	seq      uint64
	reply    chan error
}
type leaveMsg struct {
	clientID string
}
type setReadyMsg struct {
	clientID string
	ready    bool
	seq      uint64 // request sequence, echoed on the requester's reply
}
type legalMovesMsg struct {
	clientID string
	reply    chan []game.ActionSpec
}

var (
	// Returned by Join when game's role limits have no room for participant
	ErrLobbyFull = transport.WrapError(transport.CodeSessionNotJoinable, errors.New("lobby is full"))
	// Returned by Join when a match is already in progress and game does not allow joining mid-match
	ErrAlreadyStarted = transport.WrapError(
		transport.CodeSessionNotJoinable,
		errors.New("match already in progress"),
	)
	// Returned by Join when the Session has stopped, such as after its last member left
	ErrSessionClosed = transport.WrapError(transport.CodeSessionNotJoinable, errors.New("session has closed"))
	// Returned by Join when the Session failed while handling the request
	ErrRequestFailed = transport.WrapError(transport.CodeInternal, errors.New("the session failed to handle the request"))

	ErrNotInSession = errors.New(
		"player is not in the requested session",
	)

	ErrStaleState = errors.New(
		"action was submitted against an outdated state",
	)

	// Returned by Join when the Session has stopped, such as after its last member left
	ErrSessionClosed = transport.WrapError(transport.CodeSessionNotJoinable, errors.New("session has closed"))
)

// Hands msg to Run. Returns false if ctx is cancelled or the Session stops first
func (s *Session) send(ctx context.Context, msg sessionMsg) bool {
	select {
	case s.inbox <- msg:
		return true
	case <-ctx.Done():
	case <-s.stopped:
	}
	return false
}

// Waits for Run's reply to a request it accepted. Returns false if ctx is cancelled, the Session stops,
// or handling the request panicked (Run closes the reply channel without replying)
func await[T any](ctx context.Context, s *Session, reply chan T) (T, bool) {
	select {
	case v, ok := <-reply:
		return v, ok
	case <-ctx.Done():
	case <-s.stopped:
		select {
		case v, ok := <-reply: // Run may have replied just before stopping
			return v, ok
		default:
		}
	}
	var zero T
	return zero, false
}

// The error for a request that got no reply: ctx's error if it was cancelled, ErrSessionClosed if the
// Session has stopped, otherwise ErrRequestFailed because handling the request panicked
func (s *Session) noReplyErr(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-s.stopped:
		return ErrSessionClosed
	default:
		return ErrRequestFailed
	}
}

// Closes the reply channel of a request which expects one, so its caller stops waiting
func (m sessionMsg) closeReply() {
	switch {
	case m.join != nil:
		close(m.join.reply)
	case m.legalMoves != nil:
		close(m.legalMoves.reply)
	case m.publicInfo != nil:
		close(m.publicInfo.reply)
	case m.info != nil:
		close(m.info.reply)
	case m.history != nil:
		close(m.history.reply)
	case m.resume != nil:
		close(m.resume.reply)
	case m.generateJoinToken != nil:
		close(m.generateJoinToken.reply)
	}
	return ErrSessionClosed
}

// Adds clientID to the lobby, blocking until Run processes the request, ctx is cancelled, or the Session stops.
// displayName is shown to other members in StateUpdate rosters; it is never used as identity.
// seq is the JoinSessionRequest's sequence; the joiner's copy of the resulting StateUpdate replies to it.
func (s *Session) Join(ctx context.Context, clientID, displayName string, seq uint64, sender Sender) error {
	reply := make(chan error, 1)
	if !s.send(ctx, sessionMsg{join: &joinMsg{clientID: clientID, displayName: displayName, seq: seq, sender: sender, reply: reply}}) {
		return s.noReplyErr(ctx)
	}
	err, ok := await(ctx, s, reply)
	if !ok {
		return s.noReplyErr(ctx)
	}
	return err
}

// Removes clientID from the lobby. When the last member leaves, the Session removes itself from its store and stops
func (s *Session) Leave(ctx context.Context, clientID string) {
	s.send(ctx, sessionMsg{leave: &leaveMsg{clientID: clientID}})
}

// Adds clientID to the lobby, blocking until Run processes the request, ctx is cancelled, or the Session stops.
// displayName is shown to other members in StateUpdate rosters; it is never used as identity.
// seq is the JoinSessionRequest's sequence; the joiner's copy of the resulting StateUpdate replies to it.
func (s *Session) Join(ctx context.Context, clientID, displayName string, seq uint64, sender Sender) error {
	reply := make(chan error, 1)
	if !s.send(ctx, sessionMsg{join: &joinMsg{clientID: clientID, displayName: displayName, seq: seq, sender: sender, reply: reply}}) {
		return s.noReplyErr(ctx)
	}
	err, ok := await(ctx, s, reply)
	if !ok {
		return s.noReplyErr(ctx)
	}
	return err
}

// Removes clientID from the lobby. When the last member leaves, the Session removes itself from its store and stops
func (s *Session) Leave(ctx context.Context, clientID string) {
	s.send(ctx, sessionMsg{leave: &leaveMsg{clientID: clientID}})
}

// Records whether clientID considers themself ready to start. seq is the SetReadyRequest's sequence:
// the requester's copy of the resulting StateUpdate, or its ErrorResponse, replies to it.
func (s *Session) SetReady(ctx context.Context, clientID string, ready bool, seq uint64) {
	s.send(ctx, sessionMsg{setReady: &setReadyMsg{clientID: clientID, ready: ready, seq: seq}})
}

// Enqueues action for processing. action.ActorID must be set to authenticated client's ID by caller
func (s *Session) Submit(
	ctx context.Context,
	action game.Action,
	sessionID string,
	expectedStateVer uint64,
	sender Sender,
) {
	s.send(ctx, sessionMsg{submit: &submitMsg{
		action:           action,
		sessionID:        sessionID,
		expectedStateVer: expectedStateVer,
		sender:           sender,
	}})
}

// Returns the actions clientID may currently take. Empty before the match starts.
func (s *Session) LegalMoves(ctx context.Context, clientID string) []game.ActionSpec {
	reply := make(chan []game.ActionSpec, 1)
	if !s.send(ctx, sessionMsg{legalMoves: &legalMovesMsg{clientID: clientID, reply: reply}}) {
		return nil
	}
	moves, _ := await(ctx, s, reply)
	return moves
}

// Returns a snapshot of the session for listings. ok is false if ctx was cancelled or the Session has stopped
func (s *Session) PublicInfo(ctx context.Context) (info transport.SessionInfo, ok bool) {
	reply := make(chan transport.SessionInfo, 1)
	if !s.send(ctx, sessionMsg{publicInfo: &publicInfoMsg{reply: reply}}) {
		return transport.SessionInfo{}, false
	}
	return await(ctx, s, reply)
}

// Returns the results of every match finished in this session, with the oldest first
func (s *Session) History(ctx context.Context) []transport.MatchResult {
	reply := make(chan []transport.MatchResult, 1)
	if !s.send(ctx, sessionMsg{history: &historyMsg{reply: reply}}) {
		return nil
	}
	matches, _ := await(ctx, s, reply)
	return matches
}

func (s *Session) GenerateJoinToken(ctx context.Context, clientID string, seq uint64) error {
	reply := make(chan error, 1)
	if !s.send(ctx, sessionMsg{generateJoinToken: &generateJoinTokenMsg{
		clientID: clientID,
		seq:      seq,
		reply:    reply,
	}}) {
		return s.noReplyErr(ctx)
	}
	err, ok := await(ctx, s, reply)
	if !ok {
		return s.noReplyErr(ctx)
	}
	return err
}

// Holds clientID's seat for grace, then removes them if they haven't resumed
func (s *Session) Disconnect(ctx context.Context, clientID string, sender Sender, grace time.Duration) {
	s.send(ctx, sessionMsg{disconnect: &disconnectMsg{clientID: clientID, sender: sender, grace: grace}})
}

// Moves clientID's seat to sender and sends it the AuthResponse, then the current state
func (s *Session) Resume(ctx context.Context, clientID, reconnectToken string, seq uint64, sender Sender) error {
	reply := make(chan error, 1)
	if !s.send(ctx, sessionMsg{resume: &resumeMsg{clientID: clientID, reconnectToken: reconnectToken, seq: seq, sender: sender, reply: reply}}) {
		return s.noReplyErr(ctx)
	}
	err, ok := await(ctx, s, reply)
	if !ok {
		return s.noReplyErr(ctx)
	}
	return err
}

func (s *Session) handleGenerateJoinToken(req *generateJoinTokenMsg) {
	if _, ok := s.members[req.clientID]; !ok {
		req.reply <- ErrNotInSession
		return
	}

	if s.Owner() != req.clientID {
		req.reply <- transport.NewError(
			transport.CodeIllegalAction,
			"only the session owner may generate a join token",
		)
		return
	}

	token, err := generateJoinToken(s.ID)
	if err != nil {
		req.reply <- err
		return
	}
	s.setJoinToken(token)
	s.stateVersion++
	s.broadcastState(req.clientID, req.seq)
	req.reply <- nil
}

func generateJoinToken(sessionID string) (string, error) {
	cryptoBuf := make([]byte, 8)
	if _, err := rand.Read(cryptoBuf); err != nil {
		return "", err
	}
	timeBuf := make([]byte, 8)
	binary.BigEndian.PutUint64(timeBuf, uint64(time.Now().UnixNano()))
	hasher := sha256.New()
	hasher.Write([]byte(sessionID))
	hasher.Write(timeBuf)
	hasher.Write(cryptoBuf)
	hashBytes := hasher.Sum(nil)

	tokenRunes := []rune{
		'A', 'B', 'C', 'D', 'E', 'F', 'G',
		'H', 'J', 'K', 'M', 'N', 'P', 'R',
		'S', 'T', 'U', 'V', 'W', 'X', 'Y',
		'3', '4', '5', '6', '7', '8', '9',
	}
	possibilities := uint64(len(tokenRunes))

	var result strings.Builder
	for i := range 6 {
		// Read a unique 4-byte window from the hash for each character position
		chunk := binary.BigEndian.Uint32(hashBytes[i*4 : (i+1)*4])
		idx := uint64(chunk) % possibilities
		result.WriteRune(tokenRunes[idx])
	}
	return result.String(), nil
}

// Session's actor loop. Owns exclusively every mutable field on Session. Returns when ctx is
// cancelled or the last member leaves; either way, later calls into the Session stop waiting
func (s *Session) Run(ctx context.Context) {
	defer close(s.stopped)
	for {
		select {
		case msg := <-s.inbox:
			s.handle(msg)
			if s.emptied {
				return // handle nothing else, so no one joins a Session that has been removed
			}
		case <-ctx.Done():
			// The ruleset did not produce a terminal result before shutdown.
			// Preserve the unfinished match without declaring a winner or draw.
			if s.current != nil {
				s.saveTerminalMatch("ABORTED", nil, false)
				s.current = nil
			}
			return
		}
	}
}

func (s *Session) handle(msg sessionMsg) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("session %s: panic handling message: %v\n%s", s.ID, r, debug.Stack())
			msg.closeReply()
		}
	}()
	if msg.publicInfo == nil && msg.info == nil { // session inspection is not player activity
		s.lastActive = time.Now()
	}
	switch {
	case msg.join != nil:
		s.handleJoin(msg.join)
	case msg.leave != nil:
		s.handleLeave(msg.leave)
	case msg.setReady != nil:
		s.handleSetReady(msg.setReady)
	case msg.submit != nil:
		s.handleSubmit(msg.submit)
	case msg.legalMoves != nil:
		s.handleLegalMoves(msg.legalMoves)
	case msg.publicInfo != nil:
		s.handlePublicInfo(msg.publicInfo)
	case msg.info != nil:
		s.handleInfo(msg.info)
	case msg.history != nil:
		s.handleHistory(msg.history)
	case msg.closeReq != nil:
		s.handleClose(msg.closeReq)
	case msg.generateJoinToken != nil:
		s.handleGenerateJoinToken(msg.generateJoinToken)
	case msg.disconnect != nil:
		s.handleDisconnect(msg.disconnect)
	case msg.resume != nil:
		s.handleResume(msg.resume)
	case msg.expire != nil:
		s.handleExpire(msg.expire)
	}
}

func (s *Session) handleJoin(j *joinMsg) {
	if s.closed.Load() {
		s.Metrics.Inc(admin.JoinsRejected)
		j.reply <- ErrClosed
		return
	}
	if s.current != nil {
		// TODO: game-defined late-join policy (ie allow only spectators)
		s.Metrics.Inc(admin.JoinsRejected)
		j.reply <- ErrAlreadyStarted
		return
	}
	role := s.assignRole()
	if role == "" {
		s.Metrics.Inc(admin.JoinsRejected)
		j.reply <- ErrLobbyFull
		return
	}
	if _, exists := s.members[j.clientID]; !exists {
		s.order = append(s.order, j.clientID) // only after the join is accepted, so a rejected joiner never gets a turn
	}
	s.members[j.clientID] = &Member{ClientID: j.clientID, DisplayName: j.displayName, Sender: j.sender, Role: role, Connected: true}
	s.Metrics.Inc(admin.JoinsSucceeded)
	s.stateVersion++
	j.reply <- nil
	s.broadcastState(j.clientID, j.seq)
}

// Picks the first role the game declares that still has room. Returns "" if every role is at capacity.
func (s *Session) assignRole() game.Role {
	if assigner, ok := s.Game.(game.OwnerRoleAssigner); ok && len(s.members) == 0 && s.hasRoom(assigner.OwnerRole()) {
		return assigner.OwnerRole()
	}
	if len(s.members) == 0 {
		if assigner, ok := s.Game.(game.OwnerRoleAssigner); ok {
			role := assigner.OwnerRole()
			for _, spec := range s.Game.Roles() {
				if spec.Name == role && (spec.Max == 0 || counts[role] < spec.Max) {
					return role
				}
			}
		}
	}
	for _, spec := range s.Game.Roles() {
		if s.hasRoom(spec.Name) {
			return spec.Name
		}
	}
	return ""
}

// Reports whether the game declares role and another member can take it
func (s *Session) hasRoom(role game.Role) bool {
	count := 0
	for _, m := range s.members {
		if m.Role == role {
			count++
		}
	}
	for _, spec := range s.Game.Roles() {
		if spec.Name == role {
			return spec.Max == 0 || count < spec.Max
		}
	}
	return false
}

// Gives the current owner the game's owner role, if it has one and it's free
func (s *Session) promoteOwner() {
	assigner, ok := s.Game.(game.OwnerRoleAssigner)
	owner, exists := s.members[s.Owner()]
	if ok && exists && s.hasRoom(assigner.OwnerRole()) {
		owner.Role = assigner.OwnerRole()
	}
}

func (s *Session) handleLeave(l *leaveMsg) {
	s.removeMember(l.clientID, false)
}

func (s *Session) handleDisconnect(d *disconnectMsg) {
	m, ok := s.members[d.clientID]
	if !ok || m.Sender != d.sender {
		return // already left, or resumed on a newer connection
	}
	m.Connected = false
	m.graceGen++
	gen := m.graceGen
	m.graceTimer = time.AfterFunc(d.grace, func() {
		s.send(context.Background(), sessionMsg{expire: &expireMsg{clientID: d.clientID, gen: gen}})
	})
	s.stateVersion++
	s.broadcastUnsolicitedState()
}

func (s *Session) handleResume(r *resumeMsg) {
	m, ok := s.members[r.clientID]
	if !ok {
		r.reply <- ErrNotInSession
		return
	}
	if m.graceTimer != nil {
		m.graceTimer.Stop()
		m.graceTimer = nil
	}
	m.Sender = r.sender
	m.Connected = true
	s.stateVersion++
	r.reply <- nil
	// Sent here so the AuthResponse arrives before any StateUpdate
	r.sender.Send(transport.EncodeAuthResponse(r.seq, r.clientID, r.reconnectToken, s.ID))
	s.broadcastUnsolicitedState()
}

func (s *Session) handleExpire(e *expireMsg) {
	m, ok := s.members[e.clientID]
	if !ok || m.Connected || m.graceGen != e.gen {
		return // stale: left, resumed, or disconnected again
	}
	s.removeMember(e.clientID, true)
}

// Ends the match with every other player as the winner
// Ends the match after a member left, with every remaining non-spectator as the winner
func (s *Session) endMatchAfterLeave(termination game.TerminationReason, reason transport.MatchEndReason) {
	var winners []string
	for _, id := range s.current.RosterOrder {
		if m, ok := s.members[id]; ok && m.Role != game.RoleSpectator {
			winners = append(winners, id)
		}
	}
	s.endMatch(game.Result{WinnerIDs: winners, Reason: termination}, reason)
}

// Removes clientID; the Session stops once it's empty
func (s *Session) removeMember(clientID string, disconnected bool) {
	m, exists := s.members[clientID]
	if !exists {
		return
	}

	if m.graceTimer != nil {
		m.graceTimer.Stop()
	}

	role := m.Role
	delete(s.members, clientID)

	for i, id := range s.order {
		if id == clientID {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}

	s.stateVersion++

	if len(s.members) == 0 {
		// An empty session will exit Run without taking its ctx.Done path.
		// Preserve a match abandoned by its last participant before exiting.
		if s.current != nil {
			s.saveTerminalMatch("ABORTED", nil, false)
			s.current = nil
		}
		s.emptied = true
		if s.onEmpty != nil {
			s.onEmpty()
		}
		return
	}

	if s.current == nil {
		s.promoteOwner()
	}

	if s.current != nil {
		if h, ok := s.Game.(game.LeaveHandler); ok {
			// Let the game decide how the departure affects its state.
			s.current.State = h.OnMemberLeave(s.current.State, clientID)

			if result, done := s.current.Outcome(); done {
				reason := transport.EndForfeit
				if disconnected {
					reason = transport.EndDisconnect
				}

				// endMatch broadcasts the MatchResult and waiting state.
				s.endMatch(result, reason)
				return
			}
		} else if role != game.RoleSpectator {
			// Without a LeaveHandler, the server conservatively ends
			// the match because it cannot infer the role's significance.
			// Spectators never affect play, so their leaving is ignored.
			if disconnected {
				s.endMatchAfterLeave(disconnectTermination, transport.EndDisconnect)
			} else {
				s.endMatchAfterLeave(forfeitTermination, transport.EndForfeit)
			}
			return
		}
	}

	if s.current == nil && s.readyToStart() {
		if err := s.startMatch("", 0); err != nil {
			slog.Error(
				"failed to start match",
				"session_id", s.ID,
				"error", err,
			)
			s.broadcastUnsolicitedState()
		}
		return
	}

	s.broadcastUnsolicitedState()
}

func (s *Session) handleSetReady(r *setReadyMsg) {
	member, ok := s.members[r.clientID]
	if !ok {
		return
	}

	if s.current != nil {
		perr := transport.NewError(
			transport.CodeInvalidState,
			"the match has already started",
		)
		perr.SessionID = s.ID
		member.Sender.Send(transport.EncodeError(r.seq, perr))
		return
	}

	if member.Ready != r.ready {
		member.Ready = r.ready
		s.stateVersion++
	}

	if s.readyToStart() {
		if err := s.startMatch(r.clientID, r.seq); err != nil {
			perr := transport.WrapError(transport.CodeInternal, err)
			perr.SessionID = s.ID
			member.Sender.Send(transport.EncodeError(r.seq, perr))
			s.broadcastUnsolicitedState()
		}
		return
	}

	s.broadcastState(r.clientID, r.seq)
}

func (s *Session) readyToStart() bool {
	roster := make(map[string]game.Role, len(s.members))
	ready := make(map[string]bool, len(s.members))
	for id, m := range s.members {
		roster[id] = m.Role
		ready[id] = m.Ready
	}
	return s.Game.ReadyToStart(roster, ready)
}

// Starts the match and broadcasts the first in-progress state. requesterID's copy replies to seq,
// for the SetReadyRequest that completed readiness; pass "" and 0 when no request caused the start
func (s *Session) startMatch(requesterID string, seq uint64) error {
	roles := make(map[string]game.Role, len(s.members))
	for id, m := range s.members {
		roles[id] = m.Role
	}
	current, err := match.NewMatch(s.Game, append([]string(nil), s.order...), roles)
	if err != nil {
		return err
	}
	s.current = current
	s.Metrics.Inc(admin.MatchesStarted)

	// Record metadata for the new match.
	s.matchNumber++
	s.matchStartedAt = time.Now().UTC()
	s.matchActions = nil

	// Snapshot the original match participants.
	s.matchParticipants = make(
		[]persistence.ParticipantRecord,
		0,
		len(s.current.RosterOrder),
	)

	for seat, id := range s.current.RosterOrder {
		member := s.members[id]

		s.matchParticipants = append(
			s.matchParticipants,
			persistence.ParticipantRecord{
				ClientID:    member.ClientID,
				DisplayName: member.DisplayName,
				Role:        string(member.Role),
				Seat:        seat,
			},
		)
	}

	s.broadcastState(requesterID, seq)
	return nil
}

func (s *Session) recordMatchAction(
	action game.Action,
	outcome, rejectionCode, rejectionReason string,
) {
	payload := make([]byte, len(action.Payload))
	copy(payload, action.Payload)

	version := int64(s.stateVersion)
	s.matchActions = append(
		s.matchActions,
		persistence.ActionRecord{
			Seq:             int64(len(s.matchActions) + 1),
			ClientID:        action.ActorID,
			ReceivedAt:      time.Now().UTC(),
			Payload:         payload,
			Outcome:         outcome,
			RejectionCode:   rejectionCode,
			RejectionReason: rejectionReason,
			StateVersion:    &version,
		},
	)

	for i := range s.matchParticipants {
		p := &s.matchParticipants[i]

		if p.ClientID != action.ActorID {
			continue
		}

		if outcome == persistence.ActionAccepted {
			p.ActionsAccepted++
		} else {
			p.ActionsRejected++
		}

		break
	}
}

func (s *Session) handleSubmit(req *submitMsg) {
	action := req.action

	if req.sessionID != s.ID {
		s.rejectAction(req, transport.CodeNotInSession, ErrNotInSession)
		return
	}

	member, ok := s.members[action.ActorID]
	if !ok {
		s.rejectAction(req, transport.CodeNotInSession, ErrNotInSession)
		return
	}

	if req.expectedStateVer != 0 &&
		req.expectedStateVer != s.stateVersion {
		s.rejectAction(req, transport.CodeStaleState, ErrStaleState)
		return
	}

	if s.current == nil {
		s.rejectAction(
			req,
			transport.CodeIllegalAction,
			errors.New("action not allowed while the session is waiting"),
		)
		return
	}

	if err := s.current.ApplyAction(action); err != nil {
		code := transport.CodeIllegalAction
		counter := admin.ActionsRejectedIllegal

		switch {
		case errors.Is(err, match.ErrNotYourTurn):
			code = transport.CodeOutOfTurn
			counter = admin.ActionsRejectedOutOfTurn
		case errors.Is(err, game.ErrMalformedAction):
			code = transport.CodeMalformedMessage
			counter = admin.ActionsRejectedMalformed
		}
		member.Rejected++
		s.Metrics.Inc(counter)

		s.recordMatchAction(
			action,
			persistence.ActionRejected,
			code.String(),
			err.Error(),
		)

		s.rejectAction(req, code, err)
		return
	}

	member.Accepted++
	s.Metrics.Inc(admin.ActionsAccepted)
	s.stateVersion++

	s.recordMatchAction(
		action,
		persistence.ActionAccepted,
		"",
		"",
	)

	slog.Info("action accepted",
		"session_id", s.ID,
		"player_id", action.ActorID,
		"sequence", action.ID,
		"state_version", s.stateVersion,
		"match_turn", s.current.Turns,
	)

	s.broadcastState(action.ActorID, action.ID)

	if result, done := s.current.Outcome(); done {
		s.endMatch(result, transport.EndCompleted)
	}
}

func (s *Session) saveTerminalMatch(
	reason string,
	winners []string,
	isDraw bool,
) {
	if s.persist == nil {
		return
	}

	// Identify the winning players.
	winnerSet := make(map[string]bool, len(winners))
	for _, id := range winners {
		winnerSet[id] = true
	}

	// Copy the participant snapshot and assign winners.
	participants := append(
		[]persistence.ParticipantRecord(nil),
		s.matchParticipants...,
	)

	for i := range participants {
		participants[i].IsWinner =
			winnerSet[participants[i].ClientID]
	}

	// Preserve the action history.
	actions := append(
		[]persistence.ActionRecord(nil),
		s.matchActions...,
	)

	// Construct the database record.
	record := persistence.MatchRecord{
		SessionID:         s.ID,
		SessionCreatedAt:  s.createdAt,
		MatchNumber:       s.matchNumber,
		GameID:            s.GameName,
		StartedAt:         s.matchStartedAt,
		EndedAt:           time.Now().UTC(),
		TerminationReason: reason,
		IsDraw:            isDraw,
		Participants:      participants,
		Actions:           actions,
	}

	// Save the match with a five-second timeout.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	_, err := s.persist.SaveMatch(ctx, record)
	if err != nil {
		log.Printf(
			"session %s: failed to save match %d: %v",
			s.ID,
			s.matchNumber,
			err,
		)
	}
}

// Accepted actions of the current match, in order, for replay
func (s *Session) acceptedActions() []game.Action {
	actions := make([]game.Action, 0, len(s.matchActions))
	for _, a := range s.matchActions {
		if a.Outcome != persistence.ActionAccepted {
			continue
		}
		actions = append(actions, game.Action{
			ID:      uint64(a.Seq),
			ActorID: a.ClientID,
			Payload: append([]byte(nil), a.Payload...),
		})
	}
	return actions
}

func (s *Session) endMatch(result game.MatchResult, reason transport.MatchEndReason) {
	s.history = append(s.history, MatchResult{
		Turns:       s.current.Turns,
		Result:      result,
		EndReason:   reason,
		Seed:        s.current.Seed,
		RosterOrder: append([]string(nil), s.current.RosterOrder...),
		Roles:       cloneRoles(s.current.Roles),
		Actions:     s.acceptedActions(),
	})
	s.broadcastMatchEnded(result, s.current.Turns, reason, s.current.Seed)

	// Persist the completed match.
	termination := string(result.TerminationReason())
	if termination == "" {
		termination = "COMPLETED"
	}
	winners := result.GetWinnerIDs()
	s.saveTerminalMatch(termination, winners, len(winners) == 0)

	s.current = nil
	s.Metrics.Inc(admin.MatchesCompleted)
	for _, m := range s.members {
		m.Ready = false
	}
	s.promoteOwner() // the owner may have left during the match
	s.stateVersion++
	s.broadcastUnsolicitedState()
}

func cloneRoles(roles map[string]game.Role) map[string]game.Role {
	copied := make(map[string]game.Role, len(roles))
	for id, role := range roles {
		copied[id] = role
	}
	return copied
}

func (s *Session) handleLegalMoves(l *legalMovesMsg) {
	if s.current == nil {
		l.reply <- nil
		return
	}
	l.reply <- s.current.LegalActions(l.clientID)
}

func (s *Session) handlePublicInfo(i *publicInfoMsg) {
	status := transport.StatusWaiting
	if s.current != nil {
		status = transport.StatusInProgress
	}
	i.reply <- transport.SessionInfo{
		SessionID:     s.ID,
		JoinToken:     s.joinTokenValue(),
		GameID:        s.GameName,
		Status:        status,
		Players:       s.players(),
		OwnerPlayerID: s.owner(),
		Joinable:      s.current == nil && s.assignRole() != "",
	}
}

func (s *Session) handleHistory(h *historyMsg) {
	matches := make([]transport.MatchResult, len(s.history))
	for i, r := range s.history {
		matches[i] = s.transportResult(r.Result, r.Turns, r.EndReason, r.Seed)
	}
	h.reply <- matches
}

// The roster in join order, with each member's role and readiness
func (s *Session) players() []transport.SessionPlayer {
	players := make([]transport.SessionPlayer, 0, len(s.order))
	for _, id := range s.order {
		if m, ok := s.members[id]; ok {
			players = append(players, transport.SessionPlayer{
				PlayerID:    id,
				DisplayName: m.DisplayName,
				Connected:   m.Connected,
				Ready:       m.Ready,
				Role:        string(m.Role),
			})
		}
	}
	return players
}

// Builds memberID's StateUpdate
func (s *Session) viewFor(memberID string) transport.StateUpdate {
	view := transport.StateUpdate{
		SessionID:     s.ID,
		GameID:        s.GameName,
		Status:        transport.StatusWaiting,
		Players:       s.players(),
		StateVersion:  s.stateVersion,
		OwnerPlayerID: s.Owner(),
		JoinToken:     s.joinTokenValue(),
	}
	if s.current != nil {
		view.Status = transport.StatusInProgress
		view.EncodedView = s.current.ViewFor(memberID)
		view.PlayerOrder = s.current.RosterOrder
		if annotator, ok := s.Game.(game.Annotator); ok {
			view.Annotations = annotator.Annotations(s.current.State, memberID)
		}
		if active := s.current.Game.ActiveTurn(s.current.State); len(active) == 1 {
			view.ActivePlayerID = active[0]
		}
	}
	return view
}

// Sends each member its StateUpdate for a change no client requested, so no copy sets in_reply_to
func (s *Session) broadcastUnsolicitedState() {
	s.broadcastState("", 0)
}

// Sends each connected member its StateUpdate. requesterID's copy replies to seq; all others are unsolicited
func (s *Session) broadcastState(requesterID string, seq uint64) {
	for id, m := range s.members {
		if !m.Connected {
			continue
		}
		var inReplyTo uint64
		if id == requesterID {
			inReplyTo = seq
		}
		m.Sender.Send(transport.EncodeStateUpdate(inReplyTo, s.viewFor(id)))
	}
}

// Convert a finished match result to wire form
func (s *Session) transportResult(result game.MatchResult, turns int, reason transport.MatchEndReason, seed int64) transport.MatchResult {
	// TODO: per-player summaries from the action log
	winners := result.GetWinnerIDs()
	return transport.MatchResult{
		SessionID:         s.ID,
		WinnerPlayerIDs:   winners,
		Draw:              len(winners) == 0,
		Reason:            reason,
		TerminationReason: string(result.TerminationReason()),
		Turns:             uint32(turns),
		RandomSeed:        seed,
	}
}

func (s *Session) broadcastMatchEnded(result game.MatchResult, turns int, reason transport.MatchEndReason, seed int64) {
	payload := transport.EncodeMatchResult(s.transportResult(result, turns, reason, seed))
	for _, m := range s.members {
		if m.Connected {
			m.Sender.Send(payload) // identical for every recipient, so the slice is shared
		}
	}
}

func (s *Session) rejectAction(
	req *submitMsg,
	code transport.ErrorCode,
	err error,
) {
	action := req.action

	slog.Warn("action rejected",
		"session_id", req.sessionID,
		"player_id", action.ActorID,
		"sequence", action.ID,
		"state_version", s.stateVersion,
		"error_code", code.String(),
		"reason", err.Error(),
		"match_active", s.current != nil,
	)

	perr := transport.WrapError(code, err)
	perr.SessionID = req.sessionID
	req.sender.Send(transport.EncodeError(action.ID, perr))
}
