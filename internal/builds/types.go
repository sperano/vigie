// Package builds reads fonderie, the image build queue: its snapshot of
// every queue and builder, its event stream of snapshots, and its cancel
// route. The types follow fonderie's docs/openapi.yaml.
package builds

import (
	"bytes"
	"encoding/json"
	"errors"
	"time"
)

// State is a build's state.
type State string

// The build states fonderie lists.
const (
	StateQueued     State = "queued"
	StateWaiting    State = "waiting"
	StateRunning    State = "running"
	StateSucceeded  State = "succeeded"
	StateFailed     State = "failed"
	StateSuperseded State = "superseded"
	StateDeferred   State = "deferred"
	StateCancelled  State = "cancelled"
)

// BuilderState is a BuildKit builder's health.
type BuilderState string

// The builder states fonderie's probes report.
const (
	BuilderHealthy     BuilderState = "healthy"
	BuilderUnreachable BuilderState = "unreachable"
	BuilderRefused     BuilderState = "refused"
)

// Snapshot is GET /api/v1/queues and every event of GET /api/v1/events.
type Snapshot struct {
	GeneratedAt time.Time `json:"generatedAt"`
	// Builders is nil when fonderie's builder probes are off, empty until
	// their first round ends.
	Builders []Builder `json:"builders,omitempty"`
	Queues   []Queue   `json:"queues"`
	// Raw is the snapshot's JSON as fonderie sent it, on one line, so that
	// a relay passes on what vigie does not read.
	Raw json.RawMessage `json:"-"`
}

// Queue is one (image, environment) key.
type Queue struct {
	Image       string  `json:"image"`
	Environment string  `json:"environment"`
	Running     *Build  `json:"running"`  // nil when none runs
	Pending     []Build `json:"pending"`  // in start order
	Finished    []Build `json:"finished"` // the last 10, newest first
}

// Build is one build request; optional fields are empty when unset.
type Build struct {
	ID          string          `json:"id"`
	Image       string          `json:"image"`
	Environment string          `json:"environment"`
	Kind        string          `json:"kind"` // manual or branch-head
	Ref         string          `json:"ref"`
	Branch      string          `json:"branch,omitempty"`
	SHA         string          `json:"sha,omitempty"`
	State       State           `json:"state"`
	Reason      string          `json:"reason,omitempty"`
	RequestedBy string          `json:"requestedBy"`
	Source      string          `json:"source"` // api, push or reconcile
	Attempt     int             `json:"attempt"`
	TaskName    string          `json:"taskName,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
	NotBefore   *time.Time      `json:"notBefore,omitempty"`
	FirstSeenAt *time.Time      `json:"firstSeenAt,omitempty"`
	StartedAt   *time.Time      `json:"startedAt,omitempty"`
	FinishedAt  *time.Time      `json:"finishedAt,omitempty"`
	CancelledBy string          `json:"cancelledBy,omitempty"`
	MergedIDs   []string        `json:"mergedIds,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"` // the runner's result JSON
}

// Builder is a BuildKit builder's latest probe.
type Builder struct {
	Platform  string       `json:"platform"`
	Address   string       `json:"address"`
	State     BuilderState `json:"state"`
	Workers   int          `json:"workers"`   // 0 unless healthy
	CheckedAt time.Time    `json:"checkedAt"` // when the latest probe started
	Since     time.Time    `json:"since"`     // when the current state began
	Error     string       `json:"error,omitempty"`
}

// errNoQueues refuses a snapshot without its required queues (null, say).
var errNoQueues = errors.New("snapshot without queues")

// DecodeSnapshot decodes a snapshot and keeps its JSON in Raw, compacted
// onto one line when it spans several (an event's data must be one line).
func DecodeSnapshot(data []byte) (Snapshot, error) {
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return Snapshot{}, err
	}
	if snap.Queues == nil {
		return Snapshot{}, errNoQueues
	}
	if !bytes.ContainsAny(data, "\r\n") {
		snap.Raw = bytes.Clone(bytes.TrimSpace(data))
		return snap, nil
	}
	var compact bytes.Buffer
	_ = json.Compact(&compact, data) // cannot fail: data just decoded
	snap.Raw = compact.Bytes()
	return snap, nil
}
