package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	pb "github.com/stevenlagoy/ramserver-core/server/gen/ramserver/v1"
	"google.golang.org/protobuf/proto"
)

const (
	defaultTarget       = "ws://127.0.0.1:8080/connect"
	defaultResultsPath  = "loadtest-results.json"
	protocolVersion     = "1.4"
	maxFrameSize        = 64 << 10
	maxClients          = 4
	maxDuration         = 5 * time.Minute
	operationTimeout    = 5 * time.Second
	setupGracePeriod    = 60 * time.Second
	maxWebSocketMessage = maxFrameSize + 4
)

type options struct {
	target      string
	clients     int
	duration    time.Duration
	resultsPath string
}

type report struct {
	Target                 string         `json:"target"`
	Clients                int            `json:"clients"`
	Duration               string         `json:"duration"`
	ElapsedSeconds         float64        `json:"elapsed_seconds"`
	StartedAt              time.Time      `json:"started_at"`
	FinishedAt             time.Time      `json:"finished_at"`
	ConnectionsAttempted   int            `json:"connections_attempted"`
	ConnectionsEstablished int            `json:"connections_established"`
	ConnectionFailures     int            `json:"connection_failures"`
	ProtocolErrors         int            `json:"protocol_errors"`
	ActionsAttempted       int64          `json:"actions_attempted"`
	ActionsCompleted       int64          `json:"actions_completed"`
	ActionLatencyMS        latencySummary `json:"action_latency_ms"`
	Failures               []string       `json:"failures"`
}

type latencySummary struct {
	Count int     `json:"count"`
	Min   float64 `json:"min"`
	Mean  float64 `json:"mean"`
	P50   float64 `json:"p50"`
	P95   float64 `json:"p95"`
	P99   float64 `json:"p99"`
	Max   float64 `json:"max"`
}

type metrics struct {
	mu      sync.Mutex
	report  report
	samples []float64
}

type protocolFailure struct {
	message string
}

func (e *protocolFailure) Error() string { return e.message }

func main() {
	var opts options
	flag.StringVar(&opts.target, "target", defaultTarget, "loopback WebSocket endpoint to test")
	flag.IntVar(&opts.clients, "clients", 2, "number of simulated players (2 or 4)")
	flag.DurationVar(&opts.duration, "duration", 30*time.Second, "bounded workload duration (maximum 5m)")
	flag.StringVar(&opts.resultsPath, "results", defaultResultsPath, "JSON report output path")
	flag.Parse()

	if err := validateOptions(opts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	result, runErr := runLoadTest(opts)
	if err := writeReport(opts.resultsPath, result); err != nil {
		fmt.Fprintf(os.Stderr, "write load-test report: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Load test finished: %d/%d actions completed; report: %s\n",
		result.ActionsCompleted, result.ActionsAttempted, opts.resultsPath)
	if runErr != nil {
		fmt.Fprintln(os.Stderr, runErr)
		os.Exit(1)
	}
}

func validateOptions(opts options) error {
	if opts.clients < 2 || opts.clients > maxClients || opts.clients%2 != 0 {
		return fmt.Errorf("--clients must be an even number from 2 to %d", maxClients)
	}
	if opts.duration <= 0 || opts.duration > maxDuration {
		return fmt.Errorf("--duration must be greater than zero and at most %s", maxDuration)
	}
	if strings.TrimSpace(opts.resultsPath) == "" {
		return errors.New("--results must not be empty")
	}

	target, err := url.Parse(opts.target)
	if err != nil {
		return fmt.Errorf("invalid --target: %w", err)
	}
	if target.Scheme != "ws" || target.User != nil || target.Path != "/connect" || target.RawQuery != "" || target.Fragment != "" {
		return errors.New("--target must be a ws:// loopback URL ending in /connect, without credentials or query parameters")
	}
	host, port, err := net.SplitHostPort(target.Host)
	if err != nil {
		return fmt.Errorf("--target must include an explicit port: %w", err)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return errors.New("--target must use a loopback IP address (127.0.0.1 or ::1); remote hosts are not allowed")
	}
	portNumber, err := net.LookupPort("tcp", port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return fmt.Errorf("invalid --target port %q", port)
	}
	return nil
}

func runLoadTest(opts options) (report, error) {
	stats := newMetrics(opts.target, opts.clients, opts.duration)
	ctx, cancel := context.WithTimeout(context.Background(), opts.duration+setupGracePeriod)
	defer cancel()

	pairCount := opts.clients / 2
	ready := make(chan error, pairCount)
	start := make(chan struct{})
	var workers sync.WaitGroup
	for pairID := 0; pairID < pairCount; pairID++ {
		workers.Add(1)
		go func(pairID int) {
			defer workers.Done()
			pair, err := setupPair(ctx, opts.target, pairID, stats)
			if err != nil {
				stats.addFailure(fmt.Errorf("pair %d setup: %w", pairID+1, err))
				ready <- err
				return
			}
			defer pair.close()
			ready <- nil
			select {
			case <-start:
			case <-ctx.Done():
				return
			}
			if err := pair.run(ctx, stats); err != nil && ctx.Err() == nil {
				stats.addFailure(fmt.Errorf("pair %d workload: %w", pairID+1, err))
			}
		}(pairID)
	}

	for i := 0; i < pairCount; i++ {
		select {
		case err := <-ready:
			if err != nil {
				cancel()
				workers.Wait()
				return stats.finish(time.Now()), err
			}
		case <-ctx.Done():
			cancel()
			workers.Wait()
			return stats.finish(time.Now()), fmt.Errorf("load-test setup did not finish: %w", ctx.Err())
		}
	}

	startedAt := time.Now()
	stats.start(startedAt)
	close(start)
	timer := time.NewTimer(opts.duration)
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	cancel()
	workers.Wait()

	result := stats.finish(time.Now())
	if result.ActionsCompleted == 0 {
		stats.addFailure(errors.New("no game actions completed during the workload"))
		result = stats.finish(time.Now())
	}
	if len(result.Failures) > 0 {
		return result, fmt.Errorf("load test failed with %d error(s)", len(result.Failures))
	}
	return result, nil
}

func setupPair(ctx context.Context, target string, pairID int, metrics *metrics) (*playerPair, error) {
	pair := &playerPair{}
	for player := 0; player < 2; player++ {
		metrics.connectionAttempted()
		conn, _, err := (&websocket.Dialer{HandshakeTimeout: operationTimeout}).DialContext(ctx, target, nil)
		if err != nil {
			metrics.connectionFailed()
			pair.close()
			return nil, fmt.Errorf("connect player %d: %w", player+1, err)
		}
		metrics.connectionEstablished()
		pair.players[player] = newPlayer(conn)
	}

	for player, c := range pair.players {
		name := fmt.Sprintf("loadtest-%d-%d", pairID+1, player+1)
		connectSeq, err := c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_ConnectRequest{
			ConnectRequest: &pb.ConnectRequest{ProtocolVersion: protocolVersion, ClientName: "ci-loadtest"},
		}})
		if err != nil {
			pair.close()
			return nil, fmt.Errorf("send connect request: %w", err)
		}
		opCtx, cancel := operationContext(ctx)
		response, err := c.awaitReply(opCtx, connectSeq)
		cancel()
		if err != nil {
			pair.close()
			return nil, fmt.Errorf("connect handshake: %w", err)
		}
		if response.GetConnectResponse() == nil {
			pair.close()
			return nil, errors.New("server returned an unexpected connect response")
		}

		authSeq, err := c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_AuthRequest{
			AuthRequest: &pb.AuthRequest{DisplayName: name},
		}})
		if err != nil {
			pair.close()
			return nil, fmt.Errorf("send auth request: %w", err)
		}
		opCtx, cancel = operationContext(ctx)
		response, err = c.awaitReply(opCtx, authSeq)
		cancel()
		if err != nil {
			pair.close()
			return nil, fmt.Errorf("authentication: %w", err)
		}
		if response.GetAuthResponse() == nil || response.GetAuthResponse().GetPlayerId() == "" {
			pair.close()
			return nil, errors.New("server returned an invalid auth response")
		}
		c.playerID = response.GetAuthResponse().GetPlayerId()
	}

	createSeq, err := pair.players[0].send(&pb.ClientMessage{Payload: &pb.ClientMessage_JoinSessionRequest{
		JoinSessionRequest: &pb.JoinSessionRequest{GameId: "chess", CreateNew: true},
	}})
	if err != nil {
		pair.close()
		return nil, fmt.Errorf("send create-session request: %w", err)
	}
	opCtx, cancel := operationContext(ctx)
	created, err := pair.players[0].awaitStateReply(opCtx, createSeq)
	cancel()
	if err != nil {
		pair.close()
		return nil, fmt.Errorf("create session: %w", err)
	}
	if created.GetSessionId() == "" {
		pair.close()
		return nil, errors.New("server returned an empty session ID")
	}
	pair.sessionID = created.GetSessionId()

	joinSeq, err := pair.players[1].send(&pb.ClientMessage{Payload: &pb.ClientMessage_JoinSessionRequest{
		JoinSessionRequest: &pb.JoinSessionRequest{GameId: "chess", SessionId: pair.sessionID},
	}})
	if err != nil {
		pair.close()
		return nil, fmt.Errorf("send join-session request: %w", err)
	}
	opCtx, cancel = operationContext(ctx)
	if _, err = pair.players[1].awaitStateReply(opCtx, joinSeq); err != nil {
		cancel()
		pair.close()
		return nil, fmt.Errorf("join session: %w", err)
	}
	cancel()

	if err := pair.readyAndWait(ctx); err != nil {
		pair.close()
		return nil, fmt.Errorf("start match: %w", err)
	}
	return pair, nil
}

func operationContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, operationTimeout)
}

type incomingMessage struct {
	message *pb.ServerMessage
	err     error
}

type player struct {
	conn     *websocket.Conn
	incoming chan incomingMessage
	writeMu  sync.Mutex
	seq      uint64
	stateMu  sync.RWMutex
	state    *pb.StateUpdate
	playerID string
}

func newPlayer(conn *websocket.Conn) *player {
	c := &player{conn: conn, incoming: make(chan incomingMessage, 128)}
	conn.SetReadLimit(maxWebSocketMessage)
	go c.readLoop()
	return c
}

func (c *player) readLoop() {
	for {
		messageType, data, err := c.conn.ReadMessage()
		if err != nil {
			c.incoming <- incomingMessage{err: err}
			return
		}
		if messageType != websocket.BinaryMessage {
			c.incoming <- incomingMessage{err: &protocolFailure{message: fmt.Sprintf("expected binary WebSocket frame, got type %d", messageType)}}
			return
		}
		message, err := decodeServerFrame(data)
		if err != nil {
			c.incoming <- incomingMessage{err: err}
			return
		}
		if message == nil {
			continue
		}
		if state := message.GetStateUpdate(); state != nil {
			c.stateMu.Lock()
			c.state = state
			c.stateMu.Unlock()
		}
		c.incoming <- incomingMessage{message: message}
	}
}

func decodeServerFrame(data []byte) (*pb.ServerMessage, error) {
	if len(data) < 4 {
		return nil, &protocolFailure{message: "server frame is shorter than its length header"}
	}
	frameSize := binary.BigEndian.Uint32(data[:4])
	if frameSize > maxFrameSize {
		return nil, &protocolFailure{message: fmt.Sprintf("server frame exceeds maximum size: %d", frameSize)}
	}
	if int(frameSize) != len(data)-4 {
		return nil, &protocolFailure{message: "server frame length header does not match payload size"}
	}
	if frameSize == 0 {
		return nil, nil
	}
	message := new(pb.ServerMessage)
	if err := proto.Unmarshal(data[4:], message); err != nil {
		return nil, &protocolFailure{message: fmt.Sprintf("decode server protobuf: %v", err)}
	}
	return message, nil
}

func (c *player) send(message *pb.ClientMessage) (uint64, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.seq++
	message.Sequence = c.seq
	payload, err := proto.Marshal(message)
	if err != nil {
		return 0, err
	}
	if len(payload) > maxFrameSize {
		return 0, fmt.Errorf("client frame exceeds maximum size: %d", len(payload))
	}
	frame := make([]byte, 4+len(payload))
	binary.BigEndian.PutUint32(frame[:4], uint32(len(payload)))
	copy(frame[4:], payload)
	if err := c.conn.SetWriteDeadline(time.Now().Add(operationTimeout)); err != nil {
		return 0, err
	}
	if err := c.conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
		return 0, err
	}
	return c.seq, nil
}

func (c *player) awaitReply(ctx context.Context, sequence uint64) (*pb.ServerMessage, error) {
	for {
		select {
		case event := <-c.incoming:
			if event.err != nil {
				return nil, event.err
			}
			message := event.message
			if response := message.GetErrorResponse(); response != nil {
				return nil, &protocolFailure{message: fmt.Sprintf("server error %s: %s", response.GetCode(), response.GetMessage())}
			}
			if message.GetInReplyTo() == sequence {
				return message, nil
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (c *player) awaitStateReply(ctx context.Context, sequence uint64) (*pb.StateUpdate, error) {
	message, err := c.awaitReply(ctx, sequence)
	if err != nil {
		return nil, err
	}
	state := message.GetStateUpdate()
	if state == nil {
		return nil, &protocolFailure{message: "expected a correlated state update"}
	}
	return state, nil
}

func (c *player) latestState() *pb.StateUpdate {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.state
}

func (c *player) waitForState(ctx context.Context, matches func(*pb.StateUpdate) bool) (*pb.StateUpdate, error) {
	for {
		if state := c.latestState(); state != nil && matches(state) {
			return state, nil
		}
		select {
		case event := <-c.incoming:
			if event.err != nil {
				return nil, event.err
			}
			if response := event.message.GetErrorResponse(); response != nil {
				return nil, &protocolFailure{message: fmt.Sprintf("server error %s: %s", response.GetCode(), response.GetMessage())}
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (c *player) waitForVersion(ctx context.Context, version uint64) (*pb.StateUpdate, error) {
	return c.waitForState(ctx, func(state *pb.StateUpdate) bool {
		return state.GetStateVersion() >= version
	})
}

func (c *player) close() {
	_ = c.conn.Close()
}

type playerPair struct {
	players   [2]*player
	sessionID string
}

func (p *playerPair) close() {
	for _, c := range p.players {
		if c != nil {
			c.close()
		}
	}
}

func (p *playerPair) readyAndWait(parent context.Context) error {
	ctx, cancel := operationContext(parent)
	defer cancel()
	sequences := [2]uint64{}
	for i, c := range p.players {
		sequence, err := c.send(&pb.ClientMessage{Payload: &pb.ClientMessage_SetReadyRequest{
			SetReadyRequest: &pb.SetReadyRequest{SessionId: p.sessionID, Ready: true},
		}})
		if err != nil {
			return fmt.Errorf("send ready request: %w", err)
		}
		sequences[i] = sequence
	}
	for i, c := range p.players {
		if _, err := c.awaitStateReply(ctx, sequences[i]); err != nil {
			return fmt.Errorf("ready response: %w", err)
		}
	}
	for _, c := range p.players {
		if _, err := c.waitForState(ctx, func(state *pb.StateUpdate) bool {
			return state.GetStatus() == pb.SessionStatus_SESSION_STATUS_IN_PROGRESS
		}); err != nil {
			return fmt.Errorf("wait for match start: %w", err)
		}
	}
	return nil
}

func (p *playerPair) synchronizedStates(ctx context.Context) ([2]*pb.StateUpdate, error) {
	var states [2]*pb.StateUpdate
	for {
		states[0], states[1] = p.players[0].latestState(), p.players[1].latestState()
		if states[0] == nil || states[1] == nil {
			for i, c := range p.players {
				if states[i] == nil {
					state, err := c.waitForVersion(ctx, 1)
					if err != nil {
						return states, err
					}
					states[i] = state
				}
			}
		}
		if states[0].GetStateVersion() == states[1].GetStateVersion() {
			return states, nil
		}
		if states[0].GetStateVersion() < states[1].GetStateVersion() {
			state, err := p.players[0].waitForVersion(ctx, states[1].GetStateVersion())
			if err != nil {
				return states, err
			}
			states[0] = state
		} else {
			state, err := p.players[1].waitForVersion(ctx, states[0].GetStateVersion())
			if err != nil {
				return states, err
			}
			states[1] = state
		}
	}
}

func (p *playerPair) run(ctx context.Context, metrics *metrics) error {
	for ctx.Err() == nil {
		waitCtx, cancel := operationContext(ctx)
		states, err := p.synchronizedStates(waitCtx)
		cancel()
		if err != nil {
			return err
		}
		state := states[0]
		if state.GetStatus() == pb.SessionStatus_SESSION_STATUS_WAITING {
			if err := p.readyAndWait(ctx); err != nil {
				return err
			}
			continue
		}
		if state.GetStatus() != pb.SessionStatus_SESSION_STATUS_IN_PROGRESS {
			return fmt.Errorf("unexpected session status %s", state.GetStatus())
		}

		active := -1
		for i, c := range p.players {
			if c.playerID == state.GetActivePlayerId() {
				active = i
				break
			}
		}
		if active < 0 {
			return errors.New("state update has no active player in this session")
		}
		actor := p.players[active]
		legalCtx, legalCancel := operationContext(ctx)
		legalSeq, err := actor.send(&pb.ClientMessage{Payload: &pb.ClientMessage_LegalActionsRequest{
			LegalActionsRequest: &pb.LegalActionsRequest{SessionId: p.sessionID},
		}})
		if err != nil {
			legalCancel()
			return fmt.Errorf("send legal-actions request: %w", err)
		}
		legalReply, err := actor.awaitReply(legalCtx, legalSeq)
		legalCancel()
		if err != nil {
			return fmt.Errorf("get legal actions: %w", err)
		}
		legal := legalReply.GetLegalActionsResponse()
		if legal == nil {
			return &protocolFailure{message: "expected a legal-actions response"}
		}
		if len(legal.GetLegalActions()) == 0 {
			waitCtx, cancel = operationContext(ctx)
			for _, c := range p.players {
				if _, err := c.waitForState(waitCtx, func(update *pb.StateUpdate) bool {
					return update.GetStatus() == pb.SessionStatus_SESSION_STATUS_WAITING
				}); err != nil {
					cancel()
					return fmt.Errorf("wait for completed match: %w", err)
				}
			}
			cancel()
			continue
		}

		version := state.GetStateVersion()
		metrics.actionAttempted()
		started := time.Now()
		actionSeq, err := actor.send(&pb.ClientMessage{Payload: &pb.ClientMessage_ActionRequest{
			ActionRequest: &pb.ActionRequest{
				SessionId:            p.sessionID,
				EncodedAction:        legal.GetLegalActions()[0].GetPayload(),
				ExpectedStateVersion: version,
			},
		}})
		if err != nil {
			return fmt.Errorf("send game action: %w", err)
		}
		actionCtx, actionCancel := operationContext(ctx)
		actorState, err := actor.awaitStateReply(actionCtx, actionSeq)
		if err == nil && actorState.GetStateVersion() <= version {
			err = &protocolFailure{message: "action response did not advance the state version"}
		}
		if err == nil {
			_, err = p.players[1-active].waitForVersion(actionCtx, version+1)
		}
		actionCancel()
		if err != nil {
			return fmt.Errorf("wait for action update: %w", err)
		}
		metrics.actionCompleted(time.Since(started))
	}
	return nil
}

func newMetrics(target string, clients int, duration time.Duration) *metrics {
	return &metrics{report: report{
		Target:   target,
		Clients:  clients,
		Duration: duration.String(),
		Failures: []string{},
	}}
}

func (m *metrics) start(at time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.report.StartedAt = at
}

func (m *metrics) connectionAttempted() {
	m.mu.Lock()
	m.report.ConnectionsAttempted++
	m.mu.Unlock()
}

func (m *metrics) connectionEstablished() {
	m.mu.Lock()
	m.report.ConnectionsEstablished++
	m.mu.Unlock()
}

func (m *metrics) connectionFailed() {
	m.mu.Lock()
	m.report.ConnectionFailures++
	m.mu.Unlock()
}

func (m *metrics) actionAttempted() {
	m.mu.Lock()
	m.report.ActionsAttempted++
	m.mu.Unlock()
}

func (m *metrics) actionCompleted(latency time.Duration) {
	m.mu.Lock()
	m.report.ActionsCompleted++
	m.samples = append(m.samples, float64(latency)/float64(time.Millisecond))
	m.mu.Unlock()
}

func (m *metrics) addFailure(err error) {
	if err == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var protocolErr *protocolFailure
	if errors.As(err, &protocolErr) {
		m.report.ProtocolErrors++
	}
	m.report.Failures = append(m.report.Failures, err.Error())
}

func (m *metrics) finish(at time.Time) report {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.report.FinishedAt = at
	if !m.report.StartedAt.IsZero() {
		m.report.ElapsedSeconds = at.Sub(m.report.StartedAt).Seconds()
	}
	m.report.ActionLatencyMS = summarizeLatencies(m.samples)
	result := m.report
	result.Failures = append([]string{}, m.report.Failures...)
	sort.Strings(result.Failures)
	return result
}

func summarizeLatencies(samples []float64) latencySummary {
	if len(samples) == 0 {
		return latencySummary{}
	}
	sorted := append([]float64(nil), samples...)
	sort.Float64s(sorted)
	total := 0.0
	for _, sample := range sorted {
		total += sample
	}
	return latencySummary{
		Count: len(sorted),
		Min:   sorted[0],
		Mean:  total / float64(len(sorted)),
		P50:   percentile(sorted, 0.50),
		P95:   percentile(sorted, 0.95),
		P99:   percentile(sorted, 0.99),
		Max:   sorted[len(sorted)-1],
	}
}

func percentile(sorted []float64, p float64) float64 {
	index := int(math.Ceil(p*float64(len(sorted)))) - 1
	if index < 0 {
		index = 0
	}
	return sorted[index]
}

func writeReport(path string, result report) error {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o600)
}
