# vigie — agent top

`vigie` is a terminal UI that answers "which coding agent needs me, who is
running what, who is idle". It is a Go port of a Python prototype
(`just agents-top` in sperano/hollingsworth, never merged). Public repo,
GPL-3.0.

## Reference implementation

The prototype lives on branch `feat/agents-top` of sperano/hollingsworth
(closed PR #189). Read it before changing behaviour; port its test cases:

```bash
gh api repos/sperano/hollingsworth/contents/scripts/agents_top_sources.py?ref=feat/agents-top -q .content | base64 -d
gh api repos/sperano/hollingsworth/contents/scripts/agents_top.py?ref=feat/agents-top -q .content | base64 -d
# also agents_top_sources_test.py, agents_top_test.py
```

## Sources

Fetched concurrently. A failing source (no kubeconfig, no GitHub token,
Vikunja down) becomes one `error` row flagged as needing you; the others still
render.

| Source | How | States | Needs you when |
| --- | --- | --- | --- |
| Local Claude Code sessions | `~/.claude/sessions/<pid>.json` (`pid`, `name`, `cwd`, `tmux`, `status` idle/busy, `statusUpdatedAt` ms); skip files whose pid is missing, ≤0 or dead (`kill(pid,0)`, EPERM = alive) | `busy`, `idle`, other raw status | status is neither busy nor idle |
| Kelos Sessions | client-go REST client, list `sessions.kelos.dev` (`v1alpha2`) in `kelos-agents`; `Active` condition | `busy`, `idle`, lowercased phase if not Ready | phase Failed |
| Kelos Tasks | list `tasks.kelos.dev` + pods `-l kelos.dev/component=task` whose phase is not `Succeeded` | while Running, its activity: `implementing` (no role label, `vikunja.spe.quebec/task` label), `discussing` (name `vikunja-discuss-*`), `conflict fix` (role `pr-conflict`), `<bot> fix` (role `pr-followup` whose prompt names a `Review bot:` and whose `<request>` is not a `/` command; `cubic-dev-ai[bot]` → `cubic`), `pr follow-up`, `task follow-up`, any other role as is, else `running`; `blocked` (the `wait-for-blockers` init container is running), `waiting`, `pending`, `done` for 1 h after completion, then hidden; `capped` while the Task and its pod exist when the pod failed on one of the capped exits (`review-round-cap:4`, the review round limit); else `failed`, DETAIL naming the first container (init containers first) that exited non-zero and its code (`kelos-agent exit 1`), else Kelos's message, else its Vikunja task and PR; DETAIL starts with the activity when the state is a phase | Failed, unless capped |
| GitHub PRs | POST to `https://api.github.com/graphql` (token: minted from the `VIGIE_GITHUB_APP_*` App when all three are set, read-only permissions, renewed 5 min before expiry; else `GH_TOKEN`, else `GITHUB_TOKEN`, else `gh auth token`; half set is a start-up error); search `is:pr is:open owner:<owner> archived:false -author:app/dependabot`, first 50 | `draft`, `conflicts`, `checks failing`, `checks running`, `changes requested`, `review`; a `kelos:<variant>` label → detail `[variant] title` | conflicts, checks failing, review |
| Dependabot PRs (TYPE `dependabot`) | as GitHub PRs, its own search with `author:app/dependabot`, first 50 (so neither crowds the other out) | as GitHub PRs | as GitHub PRs |
| Account usage | Secrets in the Kelos namespace: `claude-oauth-primary`, `claude-oauth-secondary` (key `CLAUDE_CODE_OAUTH_TOKEN`; a missing one has no row) and `codex-oauth` (key `CODEX_AUTH_JSON`, `~/.codex/auth.json`). Claude: a one-token Haiku request to `/v1/messages` (`anthropic-beta: oauth-2025-04-20`; a `setup-token` token is inference-only), reading the `anthropic-ratelimit-unified-*` headers of the answer, 429 included. Codex: `GET https://chatgpt.com/backend-api/wham/usage` with the access token and `ChatGPT-Account-Id`; never refresh the token (the Kelos controller does). A reading is reused for `--usage-interval` (default 10m) per Secret value | `ok`, `warning` (Claude's `allowed_warning`, or a window ≥ 80%), `limited`, `error` (that account only; an unreadable Secret fails the source); DETAIL `[active]` (token equals `claude-oauth`'s), the ChatGPT plan, each window `5h 12% resets 2h` | limited (Codex, or a Claude account unless `claude-oauth` is readable and holds another token), error (any account) |
| Vikunja | tasks with label id 1 (`in progress`) and `done = false`, paginated; the newest comment per task; the project titles (`/projects`, archived included, paginated); NAME is `#<id>` (the row's identity) shown as `#<id> - <project title> #<index>` (`Row.Label`), DETAIL is `[assignee] title` | `in review` (label titled `pr open`, whatever the comments), `agent started` (busy) / `agent stopped` / `merged` / `ready` / `discuss` / `PR open` (the `--kelos-user`'s newest comment ends with a marker of a kind that needs nothing of you, below), `reply from <user>`, `idle` (operator spoke last, or no comments) | the newest comment is neither the operator's nor such a Kelos notice, and the PR is not open |

- **Newest comment:** expand `comments` and `comment_count` on the task list.
  Vikunja caps expanded comments at 50 globally across the task page, so use
  the newest embedded comment only when its task's count proves the slice is
  complete. Otherwise fetch the newest `newestCommentWindow` comments with
  `order_by=desc`.
  Cache by task `updated` and comment count across refreshes. Newest is by
  (`created`, `id`): Vikunja lists same-second comments oldest first even
  with `order_by=desc`, so the fallback reads a few (`newestCommentWindow`).
- **Kelos notices:** every fixed notice by `--kelos-user` (default `gordon`)
  ends with `<!-- kelos:<kind>[ task=<Kelos Task>] -->` (hollingsworth
  `helm/kelos/README.md`, "Gordon Cole's voice"). `start`, `restart`,
  `queued`, `branch-locked`, `chain-started` → `agent started`, busy, DETAIL
  ends with the named Task, until stale (below); `stop` → `agent stopped`; `merged`, `ready`,
  `discuss` → their kind; `pr-open` → `PR open`; any other kind or no marker
  stays `reply from <user>`, needing you. No text fallback.
- **An agent speaks for its row** (`source.Enrich`, run by `FetchAll`): a
  Kelos Task that is not done, failed or capped gives the Vikunja task and PR rows
  it links to (ParentRefs) its state, time and busy flag, and clears their
  needs-you; a running Task beats a queued one, then the most recent. Skipped
  when the Kelos Task source failed. A row no Task links to by ref is spoken
  for by the in-flight Task its start notice named (`Row.AgentTask`).
- **Task links:** a Task's PR is `status.results.pr`, else the `PR: <url>`
  line of its prompt when it has a role label (conflict, follow-up and
  plumbing prompts start with one; an implementation prompt is the owner's
  text and is not read). Its Vikunja task is the `vikunja.spe.quebec/task`
  label, else the `kelos/vikunja-<id>` branch in `spec.branch` or
  `status.results.branch`.
- **Staleness:** a needs-you PR or agent reply untouched for 30 days shows as
  `stale` and is not flagged (abandoned experiment PRs would stay red forever).
  So does a Kelos start notice that old, rather than `agent started` forever.
- **No `kubectl`, and `gh` only for `gh auth token`** (the server image is
  `scratch`): Kelos and the token Secret through client-go
  (`source.NewKubeClient`: in-cluster when `KUBERNETES_SERVICE_HOST` is
  set, else the kubeconfig loading rules), get/list only, no watch; lists are
  raw GETs paged 50 at a time (`continue`), each page streamed into typed
  structs holding only the fields vigie reads (no `unstructured`: a full
  pod list once took 40–65 MiB per refresh and OOMKilled the server); GitHub
  over `net/http`. `gh auth token` is the only command left, the laptop's
  last GitHub token fallback.
- **Vikunja token:** `VIKUNJA_API_TOKEN`, else key `token` of Secret
  `vikunja/agent-claude` (base64). Never print tokens, nor put them in an
  error.

## Image builds (`vigie serve` only)

`internal/builds` is fonderie's client (types from sperano/fonderie
`docs/openapi.yaml`). The server keeps one event stream to fonderie for its
lifetime (started by `Run`, stopped by `Close`) and relays it:
`GET /api/v1/builds` (the latest snapshot's bytes, `builders` included; 503
before the first, 502 once down over `BuildsDownLimit`),
`GET /api/v1/builds/events` (through the board stream's `serveEvents`),
`DELETE /api/v1/builds/{id}` (actor from `X-Authentik-Username`). Off, they
answer 404 `builds not configured`; the snapshot's `features.builds` tells
the UI.

## TUI

Bubble Tea v2 stack: `charm.land/bubbletea/v2`, `charm.land/bubbles/v2`,
`charm.land/lipgloss/v2` (keep the three on the same major).

- Keys: ↑/↓ and k/j move, pgup/pgdn/home/end, enter opens the row's target,
  `r` refreshes now, `q`/ctrl+c quits, `h` hides the selected row (or
  unhides it while hidden rows are shown), `H` toggles showing hidden rows,
  `d` toggles hiding done Kelos Task rows (a Task shows `done` for
  `RecentDone` as confirmation it finished, before its PR row alone carries
  on; `d` drops that grace window from the listing, resets to off every
  run). Auto-refresh every `--interval`
  (default 2m). While a refresh runs, show it in the status line and keep the
  previous rows. Keep the selection across refreshes by row identity
  (source+name), not by index. Handle window resize.
- Layout: header with time and `N need you · N busy · N idle` (busy counts
  agent rows only: local, kelos session, kelos task; a Task speaking for its
  PR and Vikunja task is one busy agent); below it, the account usage
  readings (the `usage` source, its error row included), one per account by
  name: mark, name, state, DETAIL, coloured by severity, wrapped onto
  further lines rather than cut off at the terminal width. They are not table
  rows: not counted, not selectable, never hidden; the web app bar links each
  to its usage page. Then columns mark,
  TYPE, ORIGIN, NAME, STATE, AGE, DETAIL (DETAIL takes the remaining width, truncated
  with `…`); footer with key help and the last action or error. Needs-you rows
  are red with `●`, busy green (any busy row, not only agents), the rest dim. Sort: needs you, then busy, then
  the rest, each most recent first.
- Tree: a row that obviously belongs to another shown row is nested under it,
  with `├─`/`└─`/`│` guides before its NAME. Links, most specific first:
  - PR → Vikunja task: head branch `kelos/vikunja-<id>`.
  - Kelos Task → its PR (`status.results.pr`, else the prompt's `PR:` line),
    else the Vikunja task (label `vikunja.spe.quebec/task`, else
    `spec.branch` or `status.results.branch` `kelos/vikunja-<id>`).
  A row whose parents are not shown stays top-level. Each level is sorted by
  the rule above using each row's own state and time; a child's urgency does
  not promote its parent. Colours and the needs-you and idle counts are per
  row; busy counts agents (see Layout).
- Hidden rows: kept by identity (source+name) in `--hidden-file`
  (`internal/hidden`), left out of the table, the header counts (which add
  `N hidden`, and `N done` whenever any done Kelos Task rows are counted) and
  `--once`; `H` lists them dim with mark `-`. Only the row is
  hidden: its children move to the top level. A source's error row cannot be
  hidden. The file is re-read and updated (load, change, save if changed) on
  every refresh and every `h`, so several processes share it; an unparsable file
  is never overwritten. An entry is pruned when its source was read in full
  (no error row, each PR search under its limit) and no longer lists it.
- Ages use the largest unit: `59s`, `1h`, `3d`.
- `--once` prints one plain-text snapshot and exits. No colour when `NO_COLOR`
  is set or stdout is not a TTY.

### What enter opens

| Row | Target |
| --- | --- |
| vikunja | `<vikunja web>/tasks/<id>` (the web base is the API URL without `/api/v1`) |
| pr | the PR URL |
| kelos task | its Lucarne run, `<lucarne>/runs/<cluster>/<ns>/<Task UID>`; with no Lucarne URL (or no UID), its PR (`status.results.pr`); else the Vikunja task in label `vikunja.spe.quebec/task`; else `<console>/api/resources/tasks/<ns>/<name>/logs` (the console has no per-task page) |
| kelos session | the console base URL |
| usage (header, web only: the TUI cannot select it) | `https://claude.ai/settings/usage`, `https://chatgpt.com/codex/settings/usage` |
| local claude | `tmux switch-client -t <pane>` when `$TMUX` is set (the stored value looks like `hollingsworth:@5.%6`); otherwise footer "not in tmux" |
| error | nothing |

Open URLs with `open` on darwin and `xdg-open` elsewhere, using exec without a
shell.

## Configuration

Flags with environment-variable defaults. Nothing secret or personal is
hard-coded beyond these defaults:

| Setting | Default |
| --- | --- |
| Kelos namespace | `kelos-agents` |
| GitHub owner | `sperano` |
| Vikunja API URL | `https://vikunja.spe.quebec/api/v1` |
| Vikunja token Secret (namespace/name/key) | `vikunja` / `agent-claude` / `token` |
| Operator Vikunja username | `eric` |
| Kelos notice Vikunja username (an empty flag makes notices replies; an empty env var keeps the default) | `gordon` |
| In-progress label id | `1` |
| PR-open label title | `pr open` |
| Kelos console URL | `https://kelos.spe.quebec` |
| Lucarne URL (empty turns run links off) | `https://lucarne.spe.quebec` |
| Lucarne cluster name (not empty while the Lucarne URL is set) | `hollingsworth` |
| Capped Task exits (`<container>:<code>`, comma-separated, as the chart's `EXPECTED_EXITS`) | `review-round-cap:4` |
| Stale days | `30` |
| Refresh interval | `2m` |
| Account usage Secrets (empty turns each off) / active Claude copy / reading lifetime | `claude-oauth-primary,claude-oauth-secondary`, `codex-oauth` / `claude-oauth` / `10m` |
| Hidden-rows file | `<os.UserConfigDir>/vigie/hidden.json` |
| Server listen address (`vigie serve` only; not empty) | `:8080` |
| fonderie URL and token file (`vigie serve` only, `--fonderie-url`/`FONDERIE_URL`, `--fonderie-token-file`/`FONDERIE_TOKEN_FILE`; both or neither) | empty: builds off |

When the default file is missing, read the former `atop/hidden.json`; write
the loaded set to the new path on its first change.

## Layout and rules

- Module `github.com/sperano/vigie`, main package at the repo root, so that
  `go install github.com/sperano/vigie@latest` works. Suggested packages:
  `internal/source` (row, local, kelos, github, vikunja, usage, an exec helper with
  context timeouts), `internal/board` (UI-neutral: tree, sort, marks, ages,
  enter targets and header counts, shared by every front end), `internal/ui`
  (Bubble Tea model, keys, styling, view, opener), `internal/builds` (the fonderie client), `internal/server` (the
  `vigie serve` HTTP API: snapshot, SSE events, refresh, hidden rows;
  local sessions are off there), `internal/config`, and `web/` (the Svelte 5
  + Vite + strict TypeScript UI, npm, conventions copied from sillage: the
  binary embeds `web/placeholder` by default and `web/dist` with `-tags
  webdist`, which the `Dockerfile` uses; `go.mod` ignores `web/node_modules`).
- Inject command runners, HTTP clients, the clock and the opener through small
  interfaces or func fields, so that parsers, fetchers and the model can be
  tested without a cluster.
- Use named constants, not magic numbers. Keep files under ~500 lines and
  functions under ~50. Tests go in sibling `_test.go` files and are
  table-driven. Cover:
  - every parser and state mapping;
  - staleness, sorting and age formatting;
  - enter-target selection;
  - newest-comment pagination (`httptest`);
  - model key handling: moves, clamping, selection kept across refresh, enter
    calling the injected opener.
- Gate before every PR: `gofmt -l .` is empty (with `web/node_modules`
  present, list the files from git instead: gofmt ignores `go.mod`'s
  `ignore`), `go vet ./...`, `go test -race ./...`, `staticcheck ./...`; in
  `web/`, `npm run lint`, `npm run check`, `npm test`, `npm run build`, then
  `go vet -tags webdist ./...` and `go test -race -tags webdist ./...`. CI
  (`.github/workflows/ci.yml`) runs the same on push and PR, plus
  `docker buildx build --platform linux/amd64,linux/arm64 .` (no push).
- The README covers install, keys, the sources table (what each shows, when
  it is flagged, what enter opens), configuration, requirements (cluster
  access through a kubeconfig or in-cluster, a GitHub token and its lookup
  order), and a note that `~/.claude/sessions` is a Claude
  Code internal, not a documented interface.
- Before a PR: review with the `idiomatic-go` agent, then `pr-challenger`.
- Work in a git worktree under `.claude/worktrees/<branch>`; never on `main`.
  End every task with a PR.
- Before calling the work done, run `vigie --once` against the live sources and
  confirm that rows come from all five (Dependabot's PRs as `dependabot`), and the account usage line too.
