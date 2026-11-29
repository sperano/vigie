package builds

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testToken   = "s3cret-token"
	cancelledID = "20261128-120000-ab12"
	finishedID  = "20261127-090000-cd34"
	notFound    = `{"error":"build not found"}`
	notCancel   = `{"error":"not cancellable","state":"succeeded"}`
)

func staticToken() (string, error) { return testToken, nil }

// fakeFonderie answers the queues and the cancel routes, refusing a wrong
// bearer as fonderie does; actors records each cancel's actor header.
type fakeFonderie struct {
	snapshot []byte
	actors   chan []string
	paths    chan string // the escaped path of every other request
}

func (f *fakeFonderie) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == queuesPath:
		_, _ = w.Write(f.snapshot)
	case r.Method == http.MethodDelete && r.URL.Path == buildsPath+cancelledID:
		f.actors <- r.Header.Values(ActorHeader)
		_, _ = w.Write([]byte(`{"id":"` + cancelledID + `","state":"cancelled"}`))
	case r.Method == http.MethodDelete && r.URL.Path == buildsPath+finishedID:
		f.actors <- r.Header.Values(ActorHeader)
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(notCancel))
	default:
		f.paths <- r.URL.EscapedPath()
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(notFound))
	}
}

func newFake(t *testing.T) (*fakeFonderie, *Client) {
	t.Helper()
	f := &fakeFonderie{snapshot: readSnapshotFile(t), actors: make(chan []string, 1), paths: make(chan string, 1)}
	ts := httptest.NewServer(f)
	t.Cleanup(ts.Close)
	return f, &Client{BaseURL: ts.URL + "/", Token: staticToken, HTTP: ts.Client()}
}

func TestClientSnapshot(t *testing.T) {
	t.Parallel()
	f, c := newFake(t)
	snap, err := c.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if string(snap.Raw) != string(f.snapshot) {
		t.Errorf("Raw = %s, want fonderie's body", snap.Raw)
	}
	if len(snap.Builders) != 2 || snap.Builders[1].State != BuilderUnreachable {
		t.Errorf("builders = %+v, want two, the second unreachable", snap.Builders)
	}
}

func TestClientSnapshotRefusedToken(t *testing.T) {
	t.Parallel()
	_, c := newFake(t)
	c.Token = func() (string, error) { return "wrong", nil }
	_, err := c.Snapshot(context.Background())
	var fe *Error
	if !errors.As(err, &fe) || fe.Status != http.StatusUnauthorized || fe.Message != "unauthorized" {
		t.Fatalf("err = %v, want a 401 unauthorized *Error", err)
	}
	if want := "fonderie: 401 unauthorized"; err.Error() != want {
		t.Errorf("message = %q, want %q", err, want)
	}
}

func TestClientSnapshotUndecodable(t *testing.T) {
	t.Parallel()
	f, c := newFake(t)
	f.snapshot = []byte(`{"generatedAt":"2026-11-28T12:05:00Z"}`)
	if _, err := c.Snapshot(context.Background()); !errors.Is(err, errNoQueues) {
		t.Errorf("err = %v, want errNoQueues", err)
	}
}

func TestClientTokenErrorSendsNothing(t *testing.T) {
	t.Parallel()
	_, c := newFake(t)
	boom := errors.New("no token")
	c.Token = func() (string, error) { return "", boom }
	if _, err := c.Cancel(context.Background(), cancelledID, "eric"); !errors.Is(err, boom) {
		t.Errorf("err = %v, want the token's error", err)
	}
}

func TestClientCancel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, id, actor string
		wantActors      []string
		wantBody        string
		wantStatus      int // zero for success
		wantMessage     string
	}{
		{name: "cancelled", id: cancelledID, actor: "eric", wantActors: []string{"eric"},
			wantBody: `{"id":"` + cancelledID + `","state":"cancelled"}`},
		{name: "no actor", id: cancelledID, wantBody: `{"id":"` + cancelledID + `","state":"cancelled"}`},
		{name: "finished", id: finishedID, actor: "eric", wantActors: []string{"eric"},
			wantBody: notCancel, wantStatus: http.StatusConflict, wantMessage: "not cancellable"},
		{name: "unknown, escaped", id: "a/../" + cancelledID, wantBody: notFound,
			wantStatus: http.StatusNotFound, wantMessage: "build not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, c := newFake(t)
			body, err := c.Cancel(context.Background(), tt.id, tt.actor)
			checkCancel(t, body, err, tt.wantStatus, tt.wantMessage, tt.wantBody)
			if tt.wantStatus == http.StatusNotFound {
				if got, want := <-f.paths, buildsPath+"a%2F..%2F"+cancelledID; got != want {
					t.Errorf("path = %q, want %q", got, want)
				}
				return
			}
			if got := <-f.actors; strings.Join(got, ",") != strings.Join(tt.wantActors, ",") {
				t.Errorf("actor headers = %q, want %q", got, tt.wantActors)
			}
		})
	}
}

func checkCancel(t *testing.T, body []byte, err error, status int, message, wantBody string) {
	t.Helper()
	if status == 0 {
		if err != nil || string(body) != wantBody {
			t.Errorf("Cancel = %s, %v; want %s", body, err, wantBody)
		}
		return
	}
	var fe *Error
	if !errors.As(err, &fe) || fe.Status != status || fe.Message != message || string(fe.Body) != wantBody {
		t.Errorf("err = %#v, want %d %q with body %s", err, status, message, wantBody)
	}
}

func TestErrorWithoutMessage(t *testing.T) {
	t.Parallel()
	e := newError(http.StatusBadRequest, []byte(`{"problems":["X-Fonderie-Actor: too long"]}`))
	if e.Message != "" || e.Error() != "fonderie: 400 Bad Request" {
		t.Errorf("error = %q (message %q), want the status text", e, e.Message)
	}
}

func TestTokenFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	token, err := TokenFile(write("token", "  "+testToken+"\n"))()
	if err != nil || token != testToken {
		t.Errorf("token = %q, %v; want %q", token, err, testToken)
	}
	if _, err := TokenFile(write("empty", "\n"))(); !errors.Is(err, errEmptyToken) {
		t.Errorf("empty file: err = %v, want errEmptyToken", err)
	}
	if _, err := TokenFile(filepath.Join(dir, "missing"))(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: err = %v, want fs.ErrNotExist", err)
	}
}

func TestTokenFileRereads(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "token")
	token := TokenFile(path)
	for _, want := range []string{"first", "rotated"} {
		if err := os.WriteFile(path, []byte(want), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := token(); err != nil || got != want {
			t.Errorf("token = %q, %v; want %q", got, err, want)
		}
	}
}
