// Package source fetches the agent signals vigie shows, one row per agent,
// PR or task. Parsing is kept apart from fetching so that every state
// mapping can be tested on plain JSON.
package source

import (
	"html"
	"regexp"
	"strings"
	"time"
)

// Source names, shown in the TYPE column and used in row identity.
const (
	SourceLocal        = "local claude"
	SourceKelosSession = "kelos session"
	SourceKelosTask    = "kelos task"
	SourcePR           = "pr"
	// SourceDependabot rows are Dependabot's PRs, kept out of SourcePR.
	SourceDependabot = "dependabot"
	SourceVikunja    = "vikunja"
	// SourceUsage rows are the subscription limits of the agents' accounts.
	SourceUsage = "usage"
)

// Origin names identify where work represented by a row began.
const (
	OriginLocal   = "local"
	OriginKelos   = "kelos"
	OriginGitHub  = "github"
	OriginVikunja = "vikunja"
	OriginWiki    = "wiki"
	OriginUnknown = "unknown"
)

// Shared state names.
const (
	StateStale         = "stale"
	StateError         = "error"
	StateIdle          = "idle"
	StateBusy          = "busy"
	StateFailed        = "failed"
	StateFailure       = "failure"
	StateChecksFailing = "checks failing"
	StateBlocked       = "blocked"
	StateConflicts     = "conflicts"
	// StateDone is a Kelos Task that succeeded, shown for RecentDone.
	StateDone = "done"
)

// Day is a calendar day, for staleness and ages.
const Day = 24 * time.Hour

const (
	// snippetRunes caps the comment excerpt shown in a Vikunja row.
	snippetRunes = 100
	// zeroTimePrefix marks Go's zero time as Kubernetes serialises it.
	zeroTimePrefix = "0001-"
)

// Target is what enter opens for a row: a URL, a tmux pane, or nothing.
type Target struct {
	URL      string
	TmuxPane string
}

// Row is one line of the table.
type Row struct {
	Source string
	Origin string
	Name   string
	// Label is how NAME is shown when it says more than Name, which stays
	// the row's identity; empty shows Name.
	Label    string
	State    string
	Since    time.Time // zero when unknown
	Detail   string
	NeedsYou bool
	Busy     bool
	Target   Target
	// Ref names this row for other rows to link to; empty when nothing can.
	Ref string
	// ParentRefs are the refs of rows this one belongs under, most specific
	// first; the first one shown becomes its parent.
	ParentRefs []string
	// AgentTask is the Kelos Task a start notice on this row named, for
	// Enrich to link them when no ref does; empty otherwise.
	AgentTask string
}

// Key identifies a row across refreshes.
func (r Row) Key() string {
	return r.Source + "\x00" + r.Name
}

// DisplayName is the NAME shown for the row.
func (r Row) DisplayName() string {
	if r.Label != "" {
		return r.Label
	}
	return r.Name
}

// errorRowName is the NAME of a source's error row.
const errorRowName = "-"

// ErrorRow reports a source that could not be read.
func ErrorRow(source string, err error) Row {
	return Row{Source: source, Origin: defaultOrigin(source), Name: errorRowName, State: StateError, Detail: err.Error(), NeedsYou: true}
}

func defaultOrigin(source string) string {
	switch source {
	case SourceLocal:
		return OriginLocal
	case SourceKelosSession, SourceUsage:
		return OriginKelos
	case SourcePR, SourceDependabot:
		return OriginGitHub
	case SourceVikunja:
		return OriginVikunja
	default:
		return OriginUnknown
	}
}

// IsSourceError reports whether r is a source's error row, as opposed to a
// row whose own state happens to be "error".
func (r Row) IsSourceError() bool {
	return r.Name == errorRowName && r.State == StateError
}

// Staleness decides when a needs-you row has been untouched long enough to
// stop flagging it.
type Staleness struct {
	Days int
	Now  time.Time
}

// IsStale reports whether since is older than the staleness window.
func (s Staleness) IsStale(since time.Time) bool {
	window := time.Duration(s.Days) * Day
	return !since.IsZero() && s.Now.Sub(since) > window
}

// parseTime reads an RFC 3339 timestamp, returning the zero time for an
// empty, unparsable or zero value.
func parseTime(value string) time.Time {
	if value == "" || strings.HasPrefix(value, zeroTimePrefix) {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return t
}

var (
	tagRE   = regexp.MustCompile(`<[^>]+>`)
	spaceRE = regexp.MustCompile(`\s+`)
)

// snippet turns an HTML comment into one line of plain text.
func snippet(text string) string {
	plain := html.UnescapeString(tagRE.ReplaceAllString(text, " "))
	plain = strings.TrimSpace(spaceRE.ReplaceAllString(plain, " "))
	if runes := []rune(plain); len(runes) > snippetRunes {
		return string(runes[:snippetRunes])
	}
	return plain
}
