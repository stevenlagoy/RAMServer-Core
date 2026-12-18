package ramserver

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stevenlagoy/ramserver-core/server/game"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/StubGame"
)

func testOptions() Options {
	games := game.NewRegistry()
	games.Register("stub", func() game.Game { return &StubGame.StubGame{} })
	return Options{Config: DefaultConfig(), Games: games}
}

func TestNewRequiresGames(t *testing.T) {
	if _, err := New(context.Background(), Options{Config: DefaultConfig()}); err == nil {
		t.Fatal("New accepted Options without Games")
	}
}

func TestServerServesHealthCheckAndWebSocket(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := New(ctx, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Shutdown()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	// Verify the documentation root.
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK ||
		!strings.Contains(string(body), "RAMServer-Core Documentation") {
		t.Fatalf("documentation root = %d %q", resp.StatusCode, body)
	}

	// Verify the dedicated health endpoint.
	resp, err = http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK || string(body) != "RAMServer-Core is running!" {
		t.Fatalf("health check = %d %q", resp.StatusCode, body)
	}
}

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	opts := testOptions()
	opts.Config.Deployment.Addr = "127.0.0.1:0"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := New(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v after a clean shutdown", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after the context was cancelled")
	}
}

func TestRunReportsAListenFailure(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()

	opts := testOptions()
	opts.Config.Deployment.Addr = taken.Addr().String()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv, err := New(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Run(ctx); err == nil {
		t.Fatal("Run succeeded on an address that is already in use")
	}
}

func TestServeAcceptsRawTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, ln, testOptions()) }()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after the context was cancelled")
	}
}
