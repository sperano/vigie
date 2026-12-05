package source

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// PRSearchLimit is how many open PRs the search returns.
	PRSearchLimit    = 50
	agentLabelPrefix = "kelos:"
	mergeConflicting = "CONFLICTING"
	changesRequested = "CHANGES_REQUESTED"
	stateDraft       = "draft"
	stateChecksRun   = "checks running"
	stateChanges     = "changes requested"
	stateReview      = "awaiting your review"
	// dependabotAuthor is Dependabot's search qualifier value.
	dependabotAuthor = "app/dependabot"
)

const prQuery = `
query($q: String!, $n: Int!) {
  search(query: $q, type: ISSUE, first: $n) {
    nodes { ... on PullRequest {
      number title url headRefName isDraft updatedAt mergeable reviewDecision
      repository { name }
      labels(first: 10) { nodes { name } }
      commits(last: 1) { nodes { commit { statusCheckRollup { state } } } }
    } }
  }
}`

var (
	checksFailed  = map[string]bool{"FAILURE": true, "ERROR": true}
	checksPending = map[string]bool{"PENDING": true, "EXPECTED": true}
)

type pullRequest struct {
	Number         int    `json:"number"`
	Title          string `json:"title"`
	URL            string `json:"url"`
	HeadRefName    string `json:"headRefName"`
	IsDraft        bool   `json:"isDraft"`
	UpdatedAt      string `json:"updatedAt"`
	Mergeable      string `json:"mergeable"`
	ReviewDecision string `json:"reviewDecision"`
	Repository     struct {
		Name string `json:"name"`
	} `json:"repository"`
	Labels struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"labels"`
	Commits struct {
		Nodes []struct {
			Commit struct {
				StatusCheckRollup *struct {
					State string `json:"state"`
				} `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
}

type prSearch struct {
	Search struct {
		// Pointers: a non-PR search hit decodes as an empty object.
		Nodes []*pullRequest `json:"nodes"`
	} `json:"search"`
}

// GitHub lists the owner's open PRs through the GraphQL API.
type GitHub struct {
	Owner     string
	StaleDays int
	APIURL    string // GraphQL endpoint; GitHubGraphQLURL when empty
	Client    *http.Client
	Token     TokenFunc
	Now       func() time.Time
}

// Fetch lists open PRs in the owner's non-archived repositories, except
// Dependabot's (Dependabot lists them).
func (g GitHub) Fetch(ctx context.Context) ([]Row, error) {
	return g.search(ctx, "-author:"+dependabotAuthor, SourcePR)
}

// Dependabot lists Dependabot's open PRs in the owner's non-archived
// repositories, as their own row type: a separate search, so that they
// neither crowd other PRs out of the first PRSearchLimit nor get crowded out.
func (g GitHub) Dependabot(ctx context.Context) ([]Row, error) {
	return g.search(ctx, "author:"+dependabotAuthor, SourceDependabot)
}

// search lists the open PRs matching the owner's base query and author, as
// rows of src.
func (g GitHub) search(ctx context.Context, author, src string) ([]Row, error) {
	query := fmt.Sprintf("is:pr is:open owner:%s archived:false %s", g.Owner, author)
	var res prSearch
	vars := map[string]any{"q": query, "n": PRSearchLimit}
	if err := g.graphQL(ctx, prQuery, vars, &res); err != nil {
		return nil, err
	}
	stale := Staleness{Days: g.StaleDays, Now: g.Now()}
	var rows []Row
	for _, pr := range res.Search.Nodes {
		if pr != nil && pr.URL != "" {
			rows = append(rows, prRow(*pr, src, stale))
		}
	}
	return rows, nil
}

func checksState(pr pullRequest) string {
	nodes := pr.Commits.Nodes
	if len(nodes) == 0 || nodes[0].Commit.StatusCheckRollup == nil {
		return ""
	}
	return nodes[0].Commit.StatusCheckRollup.State
}

// prState maps an open PR to its state, and whether it needs you or is busy.
func prState(pr pullRequest) (state string, needsYou, busy bool) {
	checks := checksState(pr)
	switch {
	case pr.IsDraft:
		return stateDraft, false, false
	case pr.Mergeable == mergeConflicting:
		return StateConflicts, true, false
	case checksFailed[checks]:
		return StateChecksFailing, true, false
	case checksPending[checks]:
		return stateChecksRun, false, true
	case pr.ReviewDecision == changesRequested:
		return stateChanges, false, false
	default:
		return stateReview, true, false
	}
}

func agentVariant(pr pullRequest) string {
	for _, l := range pr.Labels.Nodes {
		if variant, ok := strings.CutPrefix(l.Name, agentLabelPrefix); ok {
			return variant
		}
	}
	return ""
}

func prRow(pr pullRequest, src string, stale Staleness) Row {
	state, needsYou, busy := prState(pr)
	title := pr.Title
	if variant := agentVariant(pr); variant != "" {
		title = "[" + variant + "] " + title
	}
	since := parseTime(pr.UpdatedAt)
	if needsYou && stale.IsStale(since) {
		state, needsYou = StateStale, false
	}
	return Row{
		Source:     src,
		Origin:     OriginGitHub,
		Name:       pr.Repository.Name + "#" + strconv.Itoa(pr.Number),
		State:      state,
		Since:      since,
		Detail:     title,
		NeedsYou:   needsYou,
		Busy:       busy,
		Target:     Target{URL: pr.URL},
		Ref:        PRRef(pr.URL),
		ParentRefs: prParents(pr),
	}
}

// prParents links an agent PR to the Vikunja task its branch is named after.
func prParents(pr pullRequest) []string {
	if id, ok := branchTask(pr.HeadRefName); ok {
		return []string{VikunjaRef(id)}
	}
	return nil
}
