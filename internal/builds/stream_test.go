package builds

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	snapA = `{"generatedAt":"2026-11-28T12:00:00Z","queues":[]}`
	snapB = `{"generatedAt":"2026-11-28T12:01:00Z","builders":[],"queues":[]}`
	// testIdle is short so that the silent-stream test ends quickly.
	testIdle = 20 * time.Millisecond
	// liveIdle and keepaliveEvery keep a connection alive for
	// keepaliveCount keepalives, several idle timeouts in all, with a wide
	// margin between two keepalives and the timeout.
	liveIdle       = 200 * time.Millisecond
	keepaliveEvery = 20 * time.Millisecond
	keepaliveCount = 30
)

// scriptedEvents answers each connection to the event stream with the next
// of its replies, then repeats the last one.
type scriptedEvents struct {
	replies []func(w http.ResponseWriter, r *http.Request)
	calls   chan int // receives each connection's index
}

func (s *scriptedEvents) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != eventsPath || r.Header.Get("Authorization") != "Bearer "+testToken ||
		r.Header.Get("Accept") != contentEventStream {
		http.Error(w, "unexpected request", http.StatusTeapot)
		return
	}
	i := <-s.calls
	s.replies[min(i, len(s.replies)-1)](w, r)
}

// events sends these event frames, then closes the connection.
func events(frames ...string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentEventStream)
		for _, f := range frames {
			_, _ = fmt.Fprint(w, f)
		}
	}
}

func status(code int, body string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		_, _ = fmt.Fprint(w, body)
	}
}

func snapshotFrame(data string) string { return "event: snapshot\ndata: " + data + "\n\n" }

// streamHarness runs a Client's Stream against scripted connections, with a
// sleep that hands every backoff to the test and returns at once.
type streamHarness struct {
	snaps  <-chan Snapshot
	errs   chan error
	sleeps chan time.Duration
	cancel context.CancelFunc
}

func newStreamHarness(t *testing.T, edit func(*Client), replies ...func(http.ResponseWriter, *http.Request)) *streamHarness {
	t.Helper()
	calls := make(chan int, 1)
	script := &scriptedEvents{replies: replies, calls: calls}
	ts := httptest.NewServer(script)
	t.Cleanup(ts.Close)
	go func() {
		for i := 0; ; i++ {
			select {
			case calls <- i:
			case <-t.Context().Done():
				return
			}
		}
	}()
	ctx, cancel := context.WithCancel(t.Context())
	h := &streamHarness{errs: make(chan error), sleeps: make(chan time.Duration), cancel: cancel}
	c := &Client{BaseURL: ts.URL, Token: staticToken, StreamHTTP: ts.Client(),
		Sleep: func(ctx context.Context, d time.Duration) error {
			select {
			case h.sleeps <- d:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}}
	if edit != nil {
		edit(c)
	}
	snaps, err := c.Stream(ctx, func(err error) {
		select {
		case h.errs <- err:
		case <-ctx.Done():
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	h.snaps = snaps
	t.Cleanup(cancel)
	return h
}

func (h *streamHarness) snapshot(t *testing.T) Snapshot {
	t.Helper()
	snap, ok := <-h.snaps
	if !ok {
		t.Fatal("stream closed")
	}
	return snap
}

// failure reads the next connection's error and the backoff after it.
func (h *streamHarness) failure(t *testing.T) (time.Duration, error) {
	t.Helper()
	err := <-h.errs
	return <-h.sleeps, err
}

func TestStreamReconnects(t *testing.T) {
	t.Parallel()
	h := newStreamHarness(t, nil,
		events(snapshotFrame(snapA)),
		events(": keepalive\n\n", snapshotFrame(snapB)),
		status(http.StatusServiceUnavailable, `{"error":"shutting down"}`),
		status(http.StatusServiceUnavailable, `{"error":"shutting down"}`),
	)
	if got := h.snapshot(t); string(got.Raw) != snapA {
		t.Errorf("first = %s, want %s", got.Raw, snapA)
	}
	if d, err := h.failure(t); !errors.Is(err, errStreamEnded) || d != MinBackoff {
		t.Errorf("after the first close: %v, backoff %s; want errStreamEnded, %s", err, d, MinBackoff)
	}
	if got := h.snapshot(t); string(got.Raw) != snapB || got.Builders == nil {
		t.Errorf("second = %s (builders %v), want %s with an empty builder list", got.Raw, got.Builders, snapB)
	}
	if d, err := h.failure(t); !errors.Is(err, errStreamEnded) || d != MinBackoff {
		t.Errorf("after the second close: %v, backoff %s; want errStreamEnded, %s (reset)", err, d, MinBackoff)
	}
	var fe *Error
	if d, err := h.failure(t); !errors.As(err, &fe) || fe.Status != http.StatusServiceUnavailable ||
		fe.Message != "shutting down" || d != 2*MinBackoff {
		t.Errorf("refused: %v, backoff %s; want a 503 shutting down, %s", err, d, 2*MinBackoff)
	}
	if d, _ := h.failure(t); d != 4*MinBackoff {
		t.Errorf("refused again: backoff %s, want %s", d, 4*MinBackoff)
	}
}

func TestStreamBackoffDoublesToItsCap(t *testing.T) {
	t.Parallel()
	h := newStreamHarness(t, nil, status(http.StatusInternalServerError, `{"error":"internal error"}`))
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second,
		16 * time.Second, MaxBackoff, MaxBackoff}
	var got []time.Duration
	for range want {
		d, _ := h.failure(t)
		got = append(got, d)
	}
	if !slices.Equal(got, want) {
		t.Errorf("backoffs = %v, want %v", got, want)
	}
}

func TestStreamEndsWithItsContext(t *testing.T) {
	t.Parallel()
	h := newStreamHarness(t, nil, events(snapshotFrame(snapA)))
	h.snapshot(t)
	h.cancel()
	for range h.snaps {
		t.Error("a snapshot after the context ended")
	}
}

func TestStreamBadEvent(t *testing.T) {
	t.Parallel()
	h := newStreamHarness(t, nil, events(snapshotFrame(`{"queues":`)))
	if _, err := h.failure(t); err == nil || !strings.HasPrefix(err.Error(), "fonderie event: ") {
		t.Errorf("err = %v, want a fonderie event error", err)
	}
}

func TestStreamSilentConnection(t *testing.T) {
	t.Parallel()
	silent := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentEventStream)
		w.WriteHeader(http.StatusOK)
		http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}
	h := newStreamHarness(t, func(c *Client) { c.IdleTimeout = testIdle }, silent)
	if _, err := h.failure(t); !errors.Is(err, errStreamIdle) {
		t.Errorf("err = %v, want errStreamIdle", err)
	}
}

func TestStreamNoAnswer(t *testing.T) {
	t.Parallel()
	mute := func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	h := newStreamHarness(t, func(c *Client) { c.IdleTimeout = testIdle }, mute)
	if _, err := h.failure(t); !errors.Is(err, errStreamIdle) {
		t.Errorf("err = %v, want errStreamIdle", err)
	}
}

func TestStreamKeepalivesKeepItOpen(t *testing.T) {
	t.Parallel()
	chatty := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentEventStream)
		rc := http.NewResponseController(w)
		tick := time.NewTicker(keepaliveEvery)
		defer tick.Stop()
		for range keepaliveCount {
			_, _ = fmt.Fprint(w, ": keepalive\n\n")
			_ = rc.Flush()
			<-tick.C
		}
		_, _ = fmt.Fprint(w, snapshotFrame(snapA))
	}
	h := newStreamHarness(t, func(c *Client) { c.IdleTimeout = liveIdle }, chatty)
	if got := h.snapshot(t); string(got.Raw) != snapA {
		t.Errorf("snapshot = %s, want %s", got.Raw, snapA)
	}
	if _, err := h.failure(t); !errors.Is(err, errStreamEnded) {
		t.Errorf("err = %v, want errStreamEnded, not errStreamIdle", err)
	}
}

func TestIdleTimeoutDefault(t *testing.T) {
	t.Parallel()
	if got, want := (&Client{}).idleTimeout(), 45*time.Second; got != want {
		t.Errorf("default idle timeout = %s, want %s", got, want)
	}
	if got := (&Client{IdleTimeout: testIdle}).idleTimeout(); got != testIdle {
		t.Errorf("set idle timeout = %s, want %s", got, testIdle)
	}
}

func TestStreamRefusesBadURL(t *testing.T) {
	t.Parallel()
	for _, base := range []string{"fonderie.svc:8080", "ftp://fonderie", "http://", "http://[::1"} {
		c := &Client{BaseURL: base, Token: staticToken}
		if _, err := c.Stream(t.Context(), nil); err == nil || !strings.HasPrefix(err.Error(), "fonderie URL") {
			t.Errorf("%q: err = %v, want a fonderie URL error", base, err)
		}
	}
}

func TestReadEvents(t *testing.T) {
	t.Parallel()
	input := ": comment\n" +
		"event: other\ndata: {}\n\n" + // not a snapshot
		"data: " + snapA + "\n\n" + // no event name
		"event: snapshot\n\n" + // no data
		"id: 7\nevent: snapshot\r\ndata: {\"generatedAt\":\"2026-11-28T12:00:00Z\",\ndata:\"queues\":[]}\n\n" +
		snapshotFrame(snapB)
	out := make(chan Snapshot, 2)
	lines := 0
	delivered, err := readEvents(t.Context(), strings.NewReader(input), func() { lines++ }, out)
	close(out)
	if !delivered || !errors.Is(err, errStreamEnded) {
		t.Errorf("readEvents = %v, %v; want delivered and errStreamEnded", delivered, err)
	}
	var got []string
	for s := range out {
		got = append(got, string(s.Raw))
	}
	if want := []string{snapA, snapB}; !slices.Equal(got, want) {
		t.Errorf("snapshots = %q, want %q", got, want)
	}
	if wantLines := strings.Count(input, "\n"); lines != wantLines {
		t.Errorf("heard %d lines, want %d", lines, wantLines)
	}
}
