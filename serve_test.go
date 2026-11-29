package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/sperano/vigie/internal/config"
	"github.com/sperano/vigie/internal/hidden"
	"github.com/sperano/vigie/internal/source"
	"github.com/sperano/vigie/web"
)

func TestServerServesTheEmbeddedUI(t *testing.T) {
	t.Parallel()
	fetch := func(context.Context) []source.Row { return nil }
	srv, err := newServer(config.Config{Interval: config.DefaultInterval}, fetch, nil,
		hidden.File{Path: filepath.Join(t.TempDir(), "hidden.json")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	want, err := fs.ReadFile(web.FS(), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/", "/a/deep/link"} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		got, _ := io.ReadAll(rec.Result().Body)
		if rec.Code != http.StatusOK || string(got) != string(want) {
			t.Errorf("GET %s = %d %q, want 200 with web's index.html", target, rec.Code, got)
		}
	}
}

func TestServerFonderie(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	tokenFile := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenFile, []byte("t0ken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fetch := func(context.Context) []source.Row { return nil }
	tests := []struct {
		name      string
		tokenFile string
		wantErr   error
		wantCode  int // of GET /api/v1/builds before any snapshot
	}{
		{name: "off", wantCode: http.StatusNotFound},
		{name: "on", tokenFile: tokenFile, wantCode: http.StatusServiceUnavailable},
		{name: "unreadable token", tokenFile: filepath.Join(dir, "missing"), wantErr: fs.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := config.Config{Interval: config.DefaultInterval, FonderieTokenFile: tt.tokenFile}
			if tt.tokenFile != "" {
				cfg.FonderieURL = "http://127.0.0.1:1"
			}
			srv, err := newServer(cfg, fetch, nil, hidden.File{Path: filepath.Join(t.TempDir(), "hidden.json")})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			t.Cleanup(srv.Close)
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/builds", nil))
			if rec.Code != tt.wantCode {
				t.Errorf("GET /api/v1/builds = %d, want %d", rec.Code, tt.wantCode)
			}
		})
	}
}
