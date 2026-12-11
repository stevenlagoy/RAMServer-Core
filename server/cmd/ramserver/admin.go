package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/stevenlagoy/ramserver-core/server/config"
	"github.com/stevenlagoy/ramserver-core/server/internal/admin"
	"github.com/stevenlagoy/ramserver-core/server/internal/server"
)

// Keeps recent logs for admin API
var logRing *admin.LogRing

func captureLogs(lines int) *admin.LogRing {
	ring := admin.NewLogRing(lines)
	log.SetOutput(io.MultiWriter(os.Stderr, ring))
	return ring
}

// Starts the admin API on its own listener if cfg.Addr is set. A token file is needed.
// The settings behind cfg are documented in package config.
func startAdmin(ctx context.Context, cfg config.Admin, hub *server.Hub) error {
	if cfg.Addr == "" {
		log.Println("Admin API disabled: set RAMSERVER_ADMIN_ADDR to enable")
		return nil
	}
	if cfg.TokensFile == "" {
		return errors.New("RAMSERVER_ADMIN_TOKENS_FILE is required when RAMSERVER_ADMIN_ADDR is set")
	}
	tokens, err := admin.NewTokenStore(cfg.TokensFile)
	if err != nil {
		return err
	}
	ln, err := admin.Listen(cfg.Addr, cfg.AllowNonLoopback)
	if err != nil {
		return err
	}
	handler := admin.NewHandler(admin.Options{Tokens: tokens, Control: hub, Logs: logRing, Metrics: hub.Metrics})
	go func() {
		if err := admin.Serve(ctx, ln, handler); err != nil {
			log.Printf("admin: API stopped: %v", err)
		}
	}()
	return nil
}

// startCloudAdmin adds the admin HTTP handler to the Cloud Run WebSocket server. It uses no
// second listener or private port because Cloud Run provides HTTPS for the whole service.
func startCloudAdmin(cfg config.Admin, hub *server.Hub) (http.Handler, error) {
	if cfg.TokensFile == "" {
		log.Println("Admin API disabled: set RAMSERVER_ADMIN_TOKENS_FILE to enable")
		return nil, nil
	}
	tokens, err := admin.NewTokenStore(cfg.TokensFile)
	if err != nil {
		return nil, err
	}
	log.Printf("Admin API enabled over the Cloud Run HTTPS service")
	return admin.NewHandler(admin.Options{
		Tokens:  tokens,
		Control: hub,
		Logs:    logRing,
		Metrics: hub.Metrics,
	}), nil
}
