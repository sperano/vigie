package builds

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"
)

const snapshotFile = "testdata/snapshot.json"

func readSnapshotFile(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(snapshotFile)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.TrimSpace(data)
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func ptr(t time.Time) *time.Time { return &t }

func TestDecodeSnapshotFile(t *testing.T) {
	t.Parallel()
	data := readSnapshotFile(t)
	snap, err := DecodeSnapshot(data)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(snap.Raw, data) {
		t.Errorf("Raw = %s, want the file", snap.Raw)
	}
	wantBuilders := []Builder{
		{Platform: "linux/amd64", Address: "tcp://buildkit-publish-amd64.buildkit.svc:1234", State: BuilderHealthy, Workers: 1,
			CheckedAt: at("2026-11-28T12:04:30Z"), Since: at("2026-11-28T08:00:00Z")},
		{Platform: "linux/arm64", Address: "tcp://buildkit-publish-arm64.buildkit.svc:1234", State: BuilderUnreachable,
			CheckedAt: at("2026-11-28T12:04:30Z"), Since: at("2026-11-28T11:50:00Z"), Error: "context deadline exceeded"},
	}
	if !reflect.DeepEqual(snap.Builders, wantBuilders) {
		t.Errorf("Builders = %+v, want %+v", snap.Builders, wantBuilders)
	}
	if !snap.GeneratedAt.Equal(at("2026-11-28T12:05:00Z")) || len(snap.Queues) != 2 {
		t.Fatalf("snapshot = %s with %d queues, want 12:05 with 2", snap.GeneratedAt, len(snap.Queues))
	}
	idle := snap.Queues[1]
	if idle.Image != "vigie" || idle.Running != nil || len(idle.Pending) != 0 || len(idle.Finished) != 0 {
		t.Errorf("idle queue = %+v, want vigie with no build", idle)
	}
	checkPuckdbQueue(t, snap.Queues[0])
}

func checkPuckdbQueue(t *testing.T, q Queue) {
	t.Helper()
	wantRunning := &Build{
		ID: "20261128-120000-ab12", Image: "puckdb", Environment: "hollingsworth", Kind: "manual", Ref: "main",
		Branch: "main", SHA: "0123456789abcdef0123456789abcdef01234567", State: StateRunning, RequestedBy: "eric",
		Source: "api", Attempt: 1, TaskName: "image-build-puckdb-20261128-120000-ab12",
		CreatedAt: at("2026-11-28T12:00:00Z"), FirstSeenAt: ptr(at("2026-11-28T12:00:00Z")), StartedAt: ptr(at("2026-11-28T12:00:05Z")),
	}
	if !reflect.DeepEqual(q.Running, wantRunning) {
		t.Errorf("running = %+v, want %+v", q.Running, wantRunning)
	}
	wantPending := Build{
		ID: "push-0123456789ab-a1b2c3", Image: "puckdb", Environment: "hollingsworth", Kind: "branch-head", Ref: "main",
		Branch: "main", SHA: "89abcdef0123456789abcdef0123456789abcdef", State: StateWaiting, Reason: "missing required checks: ci",
		RequestedBy: "github:eric", Source: "push", Attempt: 1, CreatedAt: at("2026-11-28T12:01:00Z"),
		NotBefore: ptr(at("2026-11-28T12:06:00Z")), MergedIDs: []string{"push-0011223344aa-a1b2c3"},
	}
	if len(q.Pending) != 1 || !reflect.DeepEqual(q.Pending[0], wantPending) {
		t.Errorf("pending = %+v, want [%+v]", q.Pending, wantPending)
	}
	if len(q.Finished) != 2 {
		t.Fatalf("finished = %+v, want 2 builds", q.Finished)
	}
	cancelled, succeeded := q.Finished[0], q.Finished[1]
	if cancelled.State != StateCancelled || cancelled.CancelledBy != "eric" || !cancelled.FinishedAt.Equal(at("2026-11-27T09:02:00Z")) {
		t.Errorf("finished[0] = %+v, want cancelled by eric at 09:02", cancelled)
	}
	if succeeded.State != StateSucceeded || succeeded.Attempt != 2 || string(succeeded.Result) != `{"status":"published"}` {
		t.Errorf("finished[1] = %+v, want succeeded on attempt 2 with its result", succeeded)
	}
}

func TestDecodeSnapshotWithoutBuilders(t *testing.T) {
	t.Parallel()
	snap, err := DecodeSnapshot([]byte(`{"generatedAt":"2026-11-28T12:05:00Z","queues":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if snap.Builders != nil || snap.Queues == nil || len(snap.Queues) != 0 {
		t.Errorf("snapshot = %+v, want no builders and an empty queue list", snap)
	}
}

func TestDecodeSnapshotCompactsLines(t *testing.T) {
	t.Parallel()
	snap, err := DecodeSnapshot([]byte("{\"generatedAt\": \"2026-11-28T12:05:00Z\",\r\n \"queues\": []}"))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"generatedAt":"2026-11-28T12:05:00Z","queues":[]}`; string(snap.Raw) != want {
		t.Errorf("Raw = %q, want %q", snap.Raw, want)
	}
}

func TestDecodeSnapshotRefuses(t *testing.T) {
	t.Parallel()
	var syntax *json.SyntaxError
	if _, err := DecodeSnapshot([]byte(`{"queues":`)); !errors.As(err, &syntax) {
		t.Errorf("truncated: err = %v, want a syntax error", err)
	}
	for _, body := range []string{`null`, `{"generatedAt":"2026-11-28T12:05:00Z"}`} {
		if _, err := DecodeSnapshot([]byte(body)); !errors.Is(err, errNoQueues) {
			t.Errorf("%s: err = %v, want errNoQueues", body, err)
		}
	}
}
