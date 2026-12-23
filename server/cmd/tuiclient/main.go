package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	pb "github.com/stevenlagoy/ramserver-core/server/gen/ramserver/v1"
	"github.com/stevenlagoy/ramserver-core/server/internal/transport"
	"google.golang.org/protobuf/proto"
)

const (
	defaultAddr = "ws://127.0.0.1:8080/connect"
	maxFrame    = 64 << 10
)

func dialServer(addr string) (net.Conn, error) {
	if strings.HasPrefix(addr, "ws://") || strings.HasPrefix(addr, "wss://") {
		// Websocket
		conn, resp, err := websocket.DefaultDialer.Dial(addr, nil)
		if err != nil {
			if resp != nil {
				return nil, fmt.Errorf(
					"WebSocket handshake failed (%s): %w", resp.Status, err,
				)
			}
			return nil, err
		}
		return transport.NewWebSocketNetConn(conn), nil
	}
	return net.Dial("tcp", addr)
}

func writeFrame(w io.Writer, payload []byte) error {
	if len(payload) > maxFrame {
		return fmt.Errorf("frame too large: %d bytes (max %d)", len(payload), maxFrame)
	}

	buf := make([]byte, 4+len(payload))
	binary.BigEndian.PutUint32(buf, uint32(len(payload)))
	copy(buf[4:], payload)
	_, err := w.Write(buf)
	return err
}

func readFrame(r io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}

	n := binary.BigEndian.Uint32(header[:])
	if n > maxFrame {
		return nil, fmt.Errorf("frame too large: %d bytes (max %d)", n, maxFrame)
	}

	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func getTime() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

// client is one connection to the server
type client struct {
	conn    net.Conn
	reader  *bufio.Reader
	writeMu sync.Mutex
	seq     uint64 // last sequence sent; only the sending goroutine touches it

	mu        sync.Mutex
	sessionID string // learned from StateUpdate, cleared by LeaveSessionResponse
}

func newClient(conn net.Conn) *client {
	return &client{conn: conn, reader: bufio.NewReader(conn)}
}

func (c *client) currentSession() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessionID
}

func (c *client) writeRaw(payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return writeFrame(c.conn, payload)
}

// Assigns the next sequence number to msg and sends it
func (c *client) send(msg *pb.ClientMessage) error {
	c.seq++
	msg.Sequence = c.seq
	frame, err := proto.Marshal(msg)
	if err != nil {
		return err
	}
	if err := c.writeRaw(frame); err != nil {
		return err
	}
	return nil
}

func (c *client) sendRaw(payload []byte) error {
	if err := c.writeRaw(payload); err != nil {
		return err
	}
	return nil
}

// Waits for the next server message, answering heartbeats along the way so the
// server's read deadline stays alive
func (c *client) next() (*pb.ServerMessage, error) {
	for {
		frame, err := readFrame(c.reader)
		if err != nil {
			return nil, err
		}
		if len(frame) == 0 {
			if err := c.writeRaw(nil); err != nil {
				return nil, fmt.Errorf("reply to heartbeat: %w", err)
			}
			continue
		}
		var msg pb.ServerMessage
		if err := proto.Unmarshal(frame, &msg); err != nil {
			continue
		}
		c.track(&msg)
		return &msg, nil
	}
}

func (c *client) track(msg *pb.ServerMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := msg.GetStateUpdate(); s != nil {
		c.sessionID = s.GetSessionId()
	}
	if l := msg.GetLeaveSessionResponse(); l != nil && l.GetSessionId() == c.sessionID {
		c.sessionID = ""
	}
}

// Sends msg and waits for the next server message, which during the handshake is its reply
func (c *client) request(msg *pb.ClientMessage) (*pb.ServerMessage, error) {
	if err := c.send(msg); err != nil {
		return nil, err
	}
	return c.next()
}

// Runs ConnectRequest then AuthRequest, returning the issued player_id
func (c *client) handshake(version, displayName string) (string, error) {
	connect := &pb.ClientMessage{Payload: &pb.ClientMessage_ConnectRequest{ConnectRequest: &pb.ConnectRequest{
		ProtocolVersion: version,
		ClientName:      "tuiclient",
	}}}
	resp, err := c.request(connect)
	if err != nil {
		return "", err
	}
	if e := resp.GetErrorResponse(); e != nil {
		return "", fmt.Errorf("connect rejected: %s: %s", e.GetCode(), e.GetMessage())
	}
	resp, err = c.request(&pb.ClientMessage{Payload: &pb.ClientMessage_AuthRequest{AuthRequest: &pb.AuthRequest{DisplayName: displayName}}})
	if err != nil {
		return "", err
	}
	if e := resp.GetErrorResponse(); e != nil {
		return "", fmt.Errorf("auth rejected: %s: %s", e.GetCode(), e.GetMessage())
	}
	return resp.GetAuthResponse().GetPlayerId(), nil
}

func (c *client) receiveLoop() error {
	for {
		if _, err := c.next(); err != nil {
			return err
		}
	}
}

func main() {
	addrDefault := os.Getenv("RAMSERVER_ADDR")
	if addrDefault == "" {
		addrDefault = defaultAddr
	}

	addr := flag.String("addr", addrDefault, "server address")
	name := flag.String("name", "tuiclient", "display name sent in AuthRequest")
	version := flag.String("version", transport.ProtocolVersion, "protocol version sent in ConnectRequest")
	flag.Parse()

	conn, err := dialServer(*addr)
	if err != nil {
		fmt.Println("Error connecting to server:", err)
		return
	}
	defer func(conn net.Conn) {
		err := conn.Close()
		if err != nil {
			fmt.Println("Error closing connection:", err)
		}
	}(conn)

	fmt.Println("Connected to", *addr)
	c := newClient(conn)

	if _, err := c.handshake(*version, *name); err != nil {
		fmt.Println("Handshake failed:", err)
		return
	}

	receiveDone := make(chan error, 1)
	go func() {
		receiveDone <- c.receiveLoop()
	}()

	input := make(chan string)
	inputDone := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 1024), maxFrame+1)
		for scanner.Scan() {
			input <- scanner.Text()
		}
		close(input)
		inputDone <- scanner.Err()
	}()

	for {
		select {
		case line, ok := <-input:
			if !ok {
				if err := <-inputDone; err != nil {
					fmt.Println("Error reading stdin:", err)
					return
				}
			}
			switch strings.TrimSpace(line) {
			case "":
				continue
			case "quit":
				fallthrough
			case "exit":
				return
			}
		case err := <-receiveDone:
			if err != nil {
				fmt.Println("Connection closed:", err)
				return
			}
		}
	}
}

/*
Start by asking what game to play, and whether to create (public / private) or to join with an ID or token or by scrolling to select an open session
Create or join a session automatically, and allow setting readiness or regenerating join token (if owner), or copying the join token
Show connected players, names, and IDs
When game starts, print out a scrollable list of actions with their descriptions
Also allow actions to be typed in
Allow out-of-turn actions
After each state update, update the view with a formatted state view
Show the outcome reason and description when the game ends
*/
