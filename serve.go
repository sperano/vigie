package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sperano/vigie/internal/builds"
	"github.com/sperano/vigie/internal/config"
	"github.com/sperano/vigie/internal/hidden"
	"github.com/sperano/vigie/internal/server"
	"github.com/sperano/vigie/internal/source"
	"github.com/sperano/vigie/web"
)

// serve runs the HTTP server, with the web UI at /, until SIGTERM or an
// interrupt.
// sources names the sources fetch reads.
func serve(cfg config.Config, fetch func(context.Context) []source.Row, sources []string, hiddenFile hidden.File) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	srv, err := newServer(cfg, fetch, sources, hiddenFile)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "vigie: listening on", ln.Addr())
	return srv.Serve(ctx, ln)
}

// newServer wires the server to the sources, the hidden-row file, fonderie
// when configured and the embedded web UI. An unreadable fonderie token
// file is an error.
func newServer(cfg config.Config, fetch func(context.Context) []source.Row, sources []string, hiddenFile hidden.File) (*server.Server, error) {
	opts := server.Options{
		Fetch:        fetch,
		Sources:      sources,
		Now:          time.Now,
		Interval:     cfg.Interval,
		UpdateHidden: hiddenFile.Update,
		Frontend:     web.FS(),
	}
	if cfg.FonderieURL != "" {
		token := builds.TokenFile(cfg.FonderieTokenFile)
		if _, err := token(); err != nil {
			return nil, err
		}
		opts.Builds = &builds.Client{BaseURL: cfg.FonderieURL, Token: token}
	}
	return server.New(opts), nil
}
