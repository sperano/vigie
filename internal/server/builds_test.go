package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sperano/vigie/internal/builds"
)

const (
	buildsURL       = "/api/v1/builds"
	buildsEventsURL = "/api/v1/builds/events"
	fonderieToken   = "fonderie-token"
	runningID       = "20261128-120000-ab12"
	finishedID      = "20261127-090000-cd34"
	badID           = "bad"
	badBuildID      = `{"error":"bad build id"}`
	cancelledBody   = `{"id":"` + runningID + `","state":"cancelled","cancelledBy":"eric"}`
	notCancellable  = `{"error":"not cancellable","state":"succeeded"}`
	buildNotFound   = `{"error":"build not found"}`
	// fonderieSnapA has a field vigie does not know and a space json.Marshal
	// would not write, so only a byte-for-byte relay keeps them.
	fonderieSnapA = `{"generatedAt":"2026-11-28T12:05:00Z", "builders":[{"platform":"linux/arm64","address":"tcp://buildkit-publish-arm64.buildkit.svc:1234","state":"unreachable","workers":0,"checkedAt":"2026-11-28T12:04:30Z","since":"2026-11-28T11:50:00Z","error":"dial tcp: i/o timeout","future":true}],"queues":[]}`
	fonderieSnapB = `{"generatedAt":"2026-11-28T12:06:00Z","builders":[],"queues":[{"image":"vigie","environment":"hollingsworth","running":null,"pending":[],"finished":[]}]}`
)

// fakeFonderie serves fonderie's event stream and cancel route: the open
// stream writes each frame the test sends; with refuse set, the stream
// answers that status. Cancels report the actor headers they carried.
type fakeFonderie struct {
	frames  chan string
	refuse  atomic.Int32
	actors  chan []string
	streams chan struct{} // receives once per stream connection, once it is open
	drop    chan struct{} // ends the open stream
	ended   chan struct{} // receives when a stream connection ends, if nothing is pending
}

func (f *fakeFonderie) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Header.Get("Authorization") != "Bearer "+fonderieToken {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"unauthorized"}`)
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/events":
		f.events(w, r)
	case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/builds/"+runningID:
		f.actors <- r.Header.Values(builds.ActorHeader)
		_, _ = io.WriteString(w, cancelledBody)
	case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/builds/"+finishedID:
		f.actors <- r.Header.Values(builds.ActorHeader)
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, notCancellable)
	case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/builds/"+badID:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, badBuildID)
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, buildNotFound)
	}
}

func (f *fakeFonderie) events(w http.ResponseWriter, r *http.Request) {
	if code := int(f.refuse.Load()); code != 0 {
		w.WriteHeader(code)
		_, _ = io.WriteString(w, `{"error":"shutting down"}`)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	_ = rc.Flush()
	f.streams <- struct{}{}
	defer func() {
		select {
		case f.ended <- struct{}{}:
		default: // a test that does not wait for it
		}
	}()
	for {
		select {
		case frame := <-f.frames:
			_, _ = io.WriteString(w, frame)
			_ = rc.Flush()
		case <-f.drop:
			return
		case <-r.Context().Done():
			return
		}
	}
}

func snapshotFrameOf(data string) string { return "event: snapshot\ndata: " + data + "\n\n" }

// buildsHarness is a harness whose server relays a fake fonderie through a
// real builds.Client. Its backoff hands each wait to sleeps, then waits on
// wake: the test decides when the client reconnects.
type buildsHarness struct {
	*harness
	fonderie *fakeFonderie
	client   *builds.Client
	sleeps   chan time.Duration
	wake     chan struct{}
	changed  chan struct{} // the build broker's signals
}

func newBuildsHarness(t *testing.T) *buildsHarness {
	t.Helper()
	f := &fakeFonderie{frames: make(chan string), actors: make(chan []string, 1), streams: make(chan struct{}, 1), drop: make(chan struct{}), ended: make(chan struct{}, 1)}
	ts := httptest.NewServer(f)
	t.Cleanup(ts.Close)
	bh := &buildsHarness{fonderie: f, sleeps: make(chan time.Duration), wake: make(chan struct{})}
	bh.client = &builds.Client{
		BaseURL: ts.URL, Token: func() (string, error) { return fonderieToken, nil },
		HTTP: ts.Client(), StreamHTTP: ts.Client(),
		Sleep: func(ctx context.Context, d time.Duration) error {
			select {
			case bh.sleeps <- d:
			case <-ctx.Done():
				return ctx.Err()
			}
			select {
			case <-bh.wake:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}
	bh.harness = newHarness(t, func(o *Options) { o.Builds = bh.client })
	changed, err := bh.srv.builds.events.subscribe()
	if err != nil {
		t.Fatal(err)
	}
	bh.changed = changed
	return bh
}

// run starts the server's loop, and with it the fonderie stream.
func (bh *buildsHarness) run(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		bh.srv.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

// deliver sends a snapshot on the open fonderie stream and waits until the
// server holds it.
func (bh *buildsHarness) deliver(data string) {
	bh.fonderie.frames <- snapshotFrameOf(data)
	<-bh.changed
}

func (bh *buildsHarness) get(t *testing.T) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	bh.srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, buildsURL, nil))
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	return rec.Code, rec.Body.String()
}

func errorJSON(msg string) string {
	data, _ := json.Marshal(errorBody{Error: msg})
	return string(data) + "\n"
}

func TestBuildsRoutesOff(t *testing.T) {
	t.Parallel()
	h := newHarness(t, nil)
	for _, req := range []struct{ method, target string }{
		{http.MethodGet, buildsURL}, {http.MethodGet, buildsEventsURL}, {http.MethodDelete, buildsURL + "/" + runningID},
	} {
		rec := httptest.NewRecorder()
		h.srv.Handler().ServeHTTP(rec, httptest.NewRequest(req.method, req.target, nil))
		if rec.Code != http.StatusNotFound || rec.Body.String() != errorJSON(errBuildsOff) {
			t.Errorf("%s %s = %d %q, want 404 %q", req.method, req.target, rec.Code, rec.Body, errBuildsOff)
		}
	}
}

func TestSnapshotFeatures(t *testing.T) {
	t.Parallel()
	if newHarness(t, nil).srv.snapshot(false, false).Features.Builds {
		t.Error("features.builds = true without fonderie")
	}
	if !newBuildsHarness(t).srv.snapshot(false, false).Features.Builds {
		t.Error("features.builds = false with fonderie")
	}
}

func TestBuildsRelaysTheLatestSnapshot(t *testing.T) {
	t.Parallel()
	bh := newBuildsHarness(t)
	bh.run(t)
	<-bh.fonderie.streams
	if code, body := bh.get(t); code != http.StatusServiceUnavailable || body != errorJSON(errNoBuilds) {
		t.Errorf("before the first snapshot: %d %q, want 503 %q", code, body, errNoBuilds)
	}
	bh.deliver(fonderieSnapA)
	if code, body := bh.get(t); code != http.StatusOK || body != fonderieSnapA {
		t.Errorf("after the first: %d %s, want 200 and fonderie's bytes", code, body)
	}
	bh.deliver(fonderieSnapB)
	if code, body := bh.get(t); code != http.StatusOK || body != fonderieSnapB {
		t.Errorf("after the second: %d %s, want 200 %s", code, body, fonderieSnapB)
	}
}

// openEvents opens the build event stream over HTTP.
func (bh *buildsHarness) openEvents(t *testing.T) *bufio.Reader {
	t.Helper()
	ts := httptest.NewServer(bh.srv.Handler())
	t.Cleanup(ts.Close)
	resp, err := ts.Client().Get(ts.URL + buildsEventsURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	if ct := resp.Header.Get("Content-Type"); resp.StatusCode != http.StatusOK || ct != "text/event-stream" {
		t.Fatalf("GET = %d %q, want 200 text/event-stream", resp.StatusCode, ct)
	}
	return bufio.NewReader(resp.Body)
}

// failed waits until the client recorded a failed connection and backs off.
func (bh *buildsHarness) failed() time.Duration { return <-bh.sleeps }

func TestBuildsStreamDown(t *testing.T) {
	t.Parallel()
	bh := newBuildsHarness(t)
	bh.run(t)
	<-bh.fonderie.streams
	bh.deliver(fonderieSnapA)
	bh.fonderie.refuse.Store(http.StatusServiceUnavailable)
	bh.fonderie.drop <- struct{}{}
	bh.failed()
	if code, body := bh.get(t); code != http.StatusOK || body != fonderieSnapA {
		t.Errorf("just down: %d %s, want the last snapshot", code, body)
	}
	bh.clock.advance(BuildsDownLimit)
	bh.wake <- struct{}{}
	bh.failed() // refused
	if code, body := bh.get(t); code != http.StatusOK || body != fonderieSnapA {
		t.Errorf("down for the limit: %d %s, want the last snapshot", code, body)
	}
	bh.clock.advance(time.Second)
	if code, body := bh.get(t); code != http.StatusBadGateway || body != errorJSON("fonderie: 503 shutting down") {
		t.Errorf("down past the limit: %d %q, want 502 with fonderie's error", code, body)
	}
	bh.fonderie.refuse.Store(0)
	bh.wake <- struct{}{}
	<-bh.fonderie.streams
	bh.deliver(fonderieSnapB)
	if code, body := bh.get(t); code != http.StatusOK || body != fonderieSnapB {
		t.Errorf("back up: %d %s, want 200 %s", code, body, fonderieSnapB)
	}
}

func TestBuildsDownBeforeTheFirstSnapshot(t *testing.T) {
	t.Parallel()
	bh := newBuildsHarness(t)
	bh.fonderie.refuse.Store(http.StatusServiceUnavailable)
	bh.run(t)
	bh.failed()
	if code, body := bh.get(t); code != http.StatusServiceUnavailable || body != errorJSON(errNoBuilds) {
		t.Errorf("just down: %d %q, want 503 %q", code, body, errNoBuilds)
	}
	bh.clock.advance(BuildsDownLimit + time.Second)
	if code, body := bh.get(t); code != http.StatusBadGateway || body != errorJSON("fonderie: 503 shutting down") {
		t.Errorf("down past the limit: %d %q, want 502 with fonderie's error", code, body)
	}
}

// refusedStream is a Builds whose Stream fails at once.
type refusedStream struct{ calls atomic.Int32 }

var errBadURL = errors.New("fonderie URL: bad")

func (r *refusedStream) Stream(context.Context, func(error)) (<-chan builds.Snapshot, error) {
	r.calls.Add(1)
	return nil, errBadURL
}

func (*refusedStream) Cancel(context.Context, string, string) (json.RawMessage, error) {
	return nil, errBadURL
}

func TestBuildsStreamNotStarted(t *testing.T) {
	t.Parallel()
	fake := &refusedStream{}
	h := newHarness(t, func(o *Options) { o.Builds = fake })
	h.srv.buildsOnce.Do(h.srv.startBuilds)
	h.srv.builds.done.Wait()
	h.clock.advance(BuildsDownLimit + time.Second)
	rec := httptest.NewRecorder()
	h.srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, buildsURL, nil))
	if rec.Code != http.StatusBadGateway || rec.Body.String() != errorJSON(errBadURL.Error()) {
		t.Errorf("GET = %d %q, want 502 %q", rec.Code, rec.Body, errBadURL)
	}
	if n := fake.calls.Load(); n != 1 {
		t.Errorf("Stream called %d times, want 1", n)
	}
}

func TestBuildsNoStreamAfterClose(t *testing.T) {
	t.Parallel()
	fake := &refusedStream{}
	h := newHarness(t, func(o *Options) { o.Builds = fake })
	h.srv.Close()
	h.srv.Run(t.Context()) // returns at once: the server is closed
	h.srv.builds.done.Wait()
	if n := fake.calls.Load(); n != 0 {
		t.Errorf("Stream called %d times after Close, want 0", n)
	}
}

func TestCloseStopsTheBuildsStream(t *testing.T) {
	t.Parallel()
	bh := newBuildsHarness(t)
	bh.run(t)
	<-bh.fonderie.streams
	bh.srv.Close() // returns once the stream's reader ended
	if bh.srv.builds.events.len() != 0 {
		t.Error("build event streams still subscribed after Close")
	}
	<-bh.fonderie.ended // fonderie saw vigie hang up
}

func TestBuildsEvents(t *testing.T) {
	t.Parallel()
	bh := newBuildsHarness(t)
	bh.run(t)
	<-bh.fonderie.streams
	bh.deliver(fonderieSnapA)
	r := bh.openEvents(t)
	if got := readFrame(t, r); got != snapshotFrameOf(fonderieSnapA) {
		t.Errorf("first frame = %q, want the latest snapshot", got)
	}
	bh.deliver(fonderieSnapB)
	if got := readFrame(t, r); got != snapshotFrameOf(fonderieSnapB) {
		t.Errorf("next frame = %q, want the next snapshot", got)
	}
	bh.ticks.fire(KeepaliveInterval)
	if got := readFrame(t, r); got != keepaliveFrame {
		t.Errorf("frame = %q, want a keepalive", got)
	}
}

func TestBuildsEventsWaitForTheFirstSnapshot(t *testing.T) {
	t.Parallel()
	bh := newBuildsHarness(t)
	bh.run(t)
	<-bh.fonderie.streams
	r := bh.openEvents(t) // subscribed: the headers follow the subscription
	bh.deliver(fonderieSnapA)
	if got := readFrame(t, r); got != snapshotFrameOf(fonderieSnapA) {
		t.Errorf("first frame = %q, want the first snapshot", got)
	}
}

func TestBuildCancelRelay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, id, actor string
		setActor        bool
		wantActors      []string
		wantCode        int
		wantBody        string
	}{
		{name: "cancelled", id: runningID, actor: "eric", setActor: true, wantActors: []string{"eric"},
			wantCode: http.StatusOK, wantBody: cancelledBody},
		{name: "no Authentik user", id: runningID, wantCode: http.StatusOK, wantBody: cancelledBody},
		{name: "finished", id: finishedID, actor: "eric", setActor: true, wantActors: []string{"eric"},
			wantCode: http.StatusConflict, wantBody: notCancellable},
		{name: "unknown", id: "nope", wantCode: http.StatusNotFound, wantBody: buildNotFound},
		{name: "bad id", id: badID, wantCode: http.StatusBadRequest, wantBody: badBuildID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			bh := newBuildsHarness(t)
			req := httptest.NewRequest(http.MethodDelete, buildsURL+"/"+tt.id, nil)
			if tt.setActor {
				req.Header.Set(actorHeader, tt.actor)
			}
			rec := httptest.NewRecorder()
			bh.srv.Handler().ServeHTTP(rec, req)
			if rec.Code != tt.wantCode || rec.Body.String() != tt.wantBody {
				t.Errorf("DELETE = %d %s, want %d %s", rec.Code, rec.Body, tt.wantCode, tt.wantBody)
			}
			if tt.wantCode == http.StatusNotFound || tt.wantCode == http.StatusBadRequest {
				return
			}
			if got := <-bh.fonderie.actors; !slices.Equal(got, tt.wantActors) {
				t.Errorf("fonderie's actor headers = %q, want %q", got, tt.wantActors)
			}
		})
	}
}

func TestBuildCancelFonderieProblems(t *testing.T) {
	t.Parallel()
	bh := newBuildsHarness(t)
	bh.client.Token = func() (string, error) { return "wrong", nil }
	rec := httptest.NewRecorder()
	bh.srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, buildsURL+"/"+runningID, nil))
	if rec.Code != http.StatusBadGateway || rec.Body.String() != errorJSON("fonderie: 401 unauthorized") {
		t.Errorf("refused token: %d %q, want 502 with fonderie's error", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "wrong") {
		t.Error("the token is in the answer")
	}
	rec = httptest.NewRecorder()
	newHarness(t, func(o *Options) { o.Builds = &refusedStream{} }).srv.Handler().ServeHTTP(rec,
		httptest.NewRequest(http.MethodDelete, buildsURL+"/"+runningID, nil))
	if rec.Code != http.StatusBadGateway || rec.Body.String() != errorJSON(errBadURL.Error()) {
		t.Errorf("unreachable: %d %q, want 502 %q", rec.Code, rec.Body, errBadURL)
	}
}
