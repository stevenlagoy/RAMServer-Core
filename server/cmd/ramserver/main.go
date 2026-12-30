package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/stevenlagoy/ramserver-core/server/game"
	"github.com/stevenlagoy/ramserver-core/server/ramserver"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/StubGame"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/chess"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/euchre"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/gofish"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/tictactoe"
	"github.com/stevenlagoy/ramserver-core/server/rulesets/ultimatetictactoe"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run returns instead of exiting, so its deferred cleanup (closing the match store) always runs
func run() error {
	cfg, err := ramserver.LoadConfig(os.Getenv)
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	logs := ramserver.CaptureLogs(cfg.Admin.LogLines)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	store, closeStore, err := ramserver.OpenStore(ctx, cfg.Persistence)
	if err != nil {
		return err
	}
	defer closeStore()

	srv, err := ramserver.New(ctx, ramserver.Options{
		Config: cfg,
		Games:  registerGames(cfg.Games.StubGame),
		Store:  store,
		Logs:   logs,
	})
	if err != nil {
		return err
	}
	return srv.Run(ctx)
}

// registerGames lists the games this server offers. An external developer edits this function
// to add their own ruleset.
func registerGames(includeStub bool) *game.Registry {
	games := game.NewRegistry()
	games.Register("chess", func() game.Game { return &chess.Game{} })
	games.Register("tictactoe", func() game.Game { return &tictactoe.Game{} })
	games.Register("gofish", func() game.Game { return &gofish.Game{} })
	games.Register("ultimate_tictactoe", func() game.Game { return &ultimatetictactoe.Game{} })
	games.Register(euchre.Name, func() game.Game { return euchre.New() })
	if includeStub {
		games.Register("stub", func() game.Game { return &StubGame.StubGame{} })
	}
	return games
}
