package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/sperano/vigie/internal/builds"
)

// Build relay routes.
const (
	routeBuilds       = "GET /api/v1/builds"
	routeBuildsEvents = "GET /api/v1/builds/events"
	routeBuildCancel  = "DELETE /api/v1/builds/{id}"
	// actorHeader is the user Envoy's Authentik forward-auth signed in.
	actorHeader = "X-Authentik-Username"
)

const (
	errBuildsOff = "builds not configured"
	errNoBuilds  = "no builds snapshot yet"
)

// BuildsDownLimit is how long the fonderie stream may be down before
// GET /api/v1/builds answers 502 rather than the last snapshot.
const BuildsDownLimit = time.Minute

// Builds is the part of *builds.Client the relay uses.
type Builds interface {
	Stream(ctx context.Context, onError func(error)) (<-chan builds.Snapshot, error)
	Cancel(ctx context.Context, id, actor string) (json.RawMessage, error)
}

// relayedStatuses are fonderie's cancel refusals passed on as they are; any
// other is vigie's problem with fonderie, a 502.
var relayedStatuses = map[int]bool{
	http.StatusBadRequest: true, http.StatusNotFound: true, http.StatusConflict: true,
}

// buildsRelay holds the latest snapshot fonderie's stream delivered and
// tells the build event streams of each one.
type buildsRelay struct {
	events *broker
	done   sync.WaitGroup // the stream's reader

	mu        sync.Mutex
	latest    []byte    // the snapshot's JSON as fonderie sent it; nil before the first
	downSince time.Time // when the stream went down; zero while up
	lastErr   string    // why it went down
	closed    bool      // set by Close: no stream starts after it
}

// startBuilds keeps one fonderie stream for the server's lifetime; after
// Close it starts none.
func (s *Server) startBuilds() {
	if s.opts.Builds == nil {
		return
	}
	s.builds.mu.Lock()
	defer s.builds.mu.Unlock()
	if s.builds.closed {
		return
	}
	s.builds.done.Go(s.relayBuilds)
}

// relayBuilds keeps the latest snapshot of the stream until it closes.
func (s *Server) relayBuilds() {
	snaps, err := s.opts.Builds.Stream(s.life, s.buildsDown)
	if err != nil {
		s.buildsDown(err)
		return
	}
	for snap := range snaps {
		s.builds.mu.Lock()
		s.builds.latest, s.builds.downSince, s.builds.lastErr = snap.Raw, time.Time{}, ""
		s.builds.mu.Unlock()
		s.builds.events.publish()
	}
}

// stopBuilds waits for the stream to end, once the server's life ended,
// and keeps startBuilds from starting another.
func (s *Server) stopBuilds() {
	s.builds.mu.Lock()
	s.builds.closed = true
	s.builds.mu.Unlock()
	s.builds.done.Wait()
}

// buildsDown records a failed or ended stream connection.
func (s *Server) buildsDown(err error) {
	s.builds.mu.Lock()
	defer s.builds.mu.Unlock()
	if s.builds.downSince.IsZero() {
		s.builds.downSince = s.opts.Now()
	}
	s.builds.lastErr = err.Error()
}

func (s *Server) handleBuilds(w http.ResponseWriter, _ *http.Request) {
	if s.opts.Builds == nil {
		writeError(w, http.StatusNotFound, errBuildsOff)
		return
	}
	s.builds.mu.Lock()
	latest, downSince, lastErr := s.builds.latest, s.builds.downSince, s.builds.lastErr
	s.builds.mu.Unlock()
	switch {
	case !downSince.IsZero() && s.opts.Now().Sub(downSince) > BuildsDownLimit:
		writeError(w, http.StatusBadGateway, lastErr)
	case latest == nil:
		writeError(w, http.StatusServiceUnavailable, errNoBuilds)
	default:
		writeRaw(w, http.StatusOK, latest)
	}
}

// handleBuildsEvents streams the latest snapshot on connection, when there
// is one, and each one the fonderie stream delivers after.
func (s *Server) handleBuildsEvents(w http.ResponseWriter, r *http.Request) {
	if s.opts.Builds == nil {
		writeError(w, http.StatusNotFound, errBuildsOff)
		return
	}
	s.serveEvents(w, r, s.builds.events, func() ([]byte, error) {
		s.builds.mu.Lock()
		defer s.builds.mu.Unlock()
		return s.builds.latest, nil // nil before the first: nothing to send
	})
}

// handleBuildCancel forwards a cancel to fonderie as the signed-in user and
// relays its answer.
func (s *Server) handleBuildCancel(w http.ResponseWriter, r *http.Request) {
	if s.opts.Builds == nil {
		writeError(w, http.StatusNotFound, errBuildsOff)
		return
	}
	body, err := s.opts.Builds.Cancel(r.Context(), r.PathValue("id"), r.Header.Get(actorHeader))
	var refused *builds.Error
	switch {
	case err == nil:
		writeRaw(w, http.StatusOK, body)
	case errors.As(err, &refused) && relayedStatuses[refused.Status] && json.Valid(refused.Body):
		writeRaw(w, refused.Status, refused.Body)
	default:
		writeError(w, http.StatusBadGateway, err.Error())
	}
}

// writeRaw answers JSON that is already encoded.
func writeRaw(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body) // the client may have left; nothing to tell it
}
