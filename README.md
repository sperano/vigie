# vigie

A `top` for coding agents, originally named `atop` for **agent top**, now called
`vigie`: which agent needs you, who is running what, who is idle. One table,
refreshed every two minutes, covers five sources: local Claude Code sessions,
Kelos Sessions and Tasks, open GitHub PRs (Dependabot's as their own `dependabot` type), and in-progress Vikunja tasks; a
sixth lists the subscription limits of the Claude and ChatGPT accounts the
Kelos agents run on.

```
vigie · 2026-10-14 21:55:04 · 2 need you · 3 busy · 2 idle

  TYPE          ORIGIN   NAME                               STATE                  AGE DETAIL
● vikunja       vikunja  #182 - cocovm #41                  reply from claude      48m [claude-opus] CLI: launch specific VMs …
  local claude  local    vigie-da                           busy                    3m ~/code/vigie tmux main:@5.%6
  vikunja       vikunja  #840 - vigie #12                   conflict fix            5m [claude-fable] we need a refresh
  pr            github   └─ vigie#3                         conflict fix            5m [claude-fable] Show what each agent is doing
  kelos task    github      └─ pr-conflict-9f3              conflict fix            5m https://github.com/sperano/vigie/pull/3
  vikunja       vikunja  #612 - cocovm #57                  implementing           12m [gpt-sol] CLI: list VMs
  kelos task    vikunja  └─ vikunja-cocovm-612              implementing           12m vikunja #612
  vikunja       vikunja  #589 - puckdb #9                   PR open                 2h [claude-fable] improve mcp server, let's …
● pr            github   └─ puckdb#14                       awaiting your review    2h [claude-fable] Propose new MCP server tools
  kelos session kelos    eric-hollingsworth                 idle                    3h hollingsworth
  vikunja       vikunja  #701 - vigie #8                    idle                    1d [claude-opus] write the docs
```

Rows that need you come first and are marked `●`; failures and errors are
red, blocked work, conflicts and limited accounts are yellow, active agents and the rows they
work on (and PRs whose checks are running) are green, and
inactive informational rows are dim. Attention-only rows with no failure,
block, or active agent state use normal text. Each group is ordered most recent
first.

Related rows form a tree. An agent PR (branch `kelos/vikunja-<id>`) sits
under its Vikunja task, and a Kelos Task sits under the PR it produced or
follows up, else under its Vikunja task. A row whose parent is not shown
stays at the top level. Each level is sorted by each row's own state and
time; an urgent child does not make its parent rank as needing you. A source
that cannot be read (no kubeconfig, no GitHub token, Vikunja down) shows as
one `error` row that needs you; the other sources still render.

## Install

```bash
go install github.com/sperano/vigie@latest
```

## Requirements

- macOS or Linux.
- Access to the cluster: in a pod, its service account; elsewhere a
  kubeconfig (`KUBECONFIG`, else `~/.kube/config`, current context), as
  `kubectl` would use it. It needs `get` and `list` on Kelos Sessions, Tasks
  and pods in the Kelos namespace, `get` on the Vikunja token Secret
  unless `VIKUNJA_API_TOKEN` is set, and `get` on the account Secrets of the
  `usage` source unless those flags are empty. `kubectl` itself is not needed.
- A GitHub token or a GitHub App installation (see Configuration). `gh` is
  needed only to supply a token on a laptop.
- `tmux`, to jump to a local Claude Code session with enter.

## Keys

| Key | Action |
| --- | --- |
| ↑/↓, k/j | move |
| pgup/pgdn, home/end | move by a page, to the first or last row |
| enter | open the row's target (see below) |
| h | hide the selected row; with hidden rows shown, unhide it |
| H | show or stop showing hidden rows |
| d | hide or stop hiding done Kelos Task rows |
| r | refresh now |
| q, ctrl+c | quit |

The table refreshes every `--interval`. While a refresh runs, the status line
says so and the previous rows stay. The selection follows its row across
refreshes. `vigie --once` prints one plain-text snapshot, without the hidden
rows, and exits. Colour is off when `NO_COLOR` is set or stdout is not a
terminal.

## Hiding rows

`h` hides the selected row: an abandoned PR, a task you are not going to
look at today. It stays hidden across refreshes and restarts until you
unhide it, whatever its state, so a hidden row that starts needing you
stays hidden. Hidden rows are left out of the header counts, which end with
`N hidden`, then `N done` when any done rows are counted (see Done tasks
below). `H` lists them again, dim and marked `-`, and `h` on one unhides it.

Only the row itself is hidden. Rows nested under it (its PR, the Kelos Task
working on it) move to the top level. A source's `error` row cannot be
hidden, since that would also hide the next failure.

A row is remembered by its source and name in `--hidden-file`, a JSON list
you may edit by hand. `vigie` re-reads the file on every refresh and every `h`,
so several processes share it and edits show up at the next refresh. Give a
`vigie` run with other settings (another `--github-owner`, another kubeconfig
context) its own `--hidden-file`: it would prune the entries it cannot see. An entry is
forgotten once its source is read in full without it (the PR was merged, the
task is done), so a later row with the same name is not hidden by mistake; a
source that failed, or a PR search (`pr` or `dependabot`) that hit its 50-PR limit, forgets nothing.
While the file cannot be parsed, vigie leaves it alone, says so in the footer
and keeps hidden rows for the current run only; `--once` warns and hides
nothing.

The default file is `<user config dir>/vigie/hidden.json`. If it does not yet
exist, `vigie` reads the former `atop/hidden.json` and writes the migrated set
to the new path on the first change.

## Done tasks

A Kelos Task shows `done` for an hour after it succeeds (see Sources below):
long enough that you see the confirmation it finished, rather than its row
vanishing the moment it does; after that hour, or for as long as `d` is on,
only the PR it produced carries on being shown. `d` leaves done rows out of
the listing right away, for a run where that grace window is just noise. It
resets to off on every run, and the header counts them (`N done`) whether or
not it is on.

## Server

`vigie serve` runs an HTTP server instead of the TUI. It refreshes every
`--interval` in the background, keeps the last snapshot, and serves it as
JSON, already nested, sorted and counted as the TUI draws it:

| Endpoint | Does |
| --- | --- |
| `GET /api/v1/snapshot` | the snapshot: `rows` (source, name (with source, the row's identity), label (the name as shown), origin, depth, guides, mark, state, since, age, detail, target URL, severity, needs you, busy, hidden, hideable: false for a source's error row), `counts`, `fetched_at` (null before the first refresh), `refreshing`, `error`, the last hidden-row update's error, and `features` (`builds`: whether the builds routes relay fonderie) |
| `GET /api/v1/events` | Server-Sent Events: a `snapshot` event with the whole snapshot on connection, when a refresh starts or ends, and when a row is hidden or unhidden; a `: keepalive` comment every 15 s. A client that falls behind gets the latest snapshot, not every one |
| `POST /api/v1/refresh` | starts a refresh, or joins the running one (never two at once); answers `202` with the snapshot at once, and the new one arrives on the event stream. Within 10 s of the last refresh's end it starts none and answers `429` with `Retry-After` |
| `PUT /api/v1/hidden/{source}/{name}` | hides a row of the last refresh: `204`; `404` for an unknown row, `409` for a source's error row, `500` when the hidden file cannot be read or written |
| `DELETE /api/v1/hidden/{source}/{name}` | unhides a row: `204` |
| `GET /api/v1/builds` | fonderie's build queue snapshot (below), as fonderie sent it, `builders` included: the latest the server's stream delivered, served from memory; `503` until the first one arrived, `502` with fonderie's error once the stream has been down for more than a minute |
| `GET /api/v1/builds/events` | Server-Sent Events: a `snapshot` event with fonderie's latest snapshot on connection (none before the first), then each one fonderie sends; a `: keepalive` comment every 15 s. A client that falls behind gets the latest, not every one |
| `DELETE /api/v1/builds/{id}` | cancels a build: forwarded to fonderie with the `X-Authentik-Username` header the proxy sets as `X-Fonderie-Actor` (none when absent); fonderie's `200`, `400`, `404` or `409` and its JSON body are relayed as they are, anything else (fonderie unreachable, a refused token) is a `502` |
| `GET /healthz` | `200` while the process is up |
| `GET /readyz` | `200` once the first refresh is done, else `503` |

`show_hidden=true` on the snapshot, events and refresh lists the hidden rows
too, marked `-` with `hidden` set, as `H` does; `hide_done=true` leaves done
Kelos Task rows out, as `d` does. The two combine freely. Path segments are
URL-encoded (`/api/v1/hidden/pr/vigie%233`). Each refresh is cut off after a
minute. SIGTERM or an interrupt ends the event streams and shuts down
gracefully.

#### Image builds

With `--fonderie-url` and `--fonderie-token-file` set, the server relays
[fonderie](https://github.com/sperano/fonderie), the image build queue: it
keeps one connection to fonderie's event stream for its whole life
(reconnecting after 1 s, doubling to 30 s), keeps the latest snapshot in
memory, and serves it on the `/api/v1/builds` routes above. The token file
holds fonderie's API bearer token; it is read at start (an unreadable or
empty file stops `vigie serve`) and again on every call, so a rotated token
is picked up. Setting one of the two flags without the other stops `vigie
serve` at start. With neither, the builds routes answer `404`
`{"error": "builds not configured"}`; the snapshot's `features.builds`
says which, so the web UI shows its Builds tab only when it is `true`.
The token never leaves the server: no answer, error or log carries it.
Every caller of the builds routes can see every build and cancel any of
them: the forward-auth in front of `vigie.spe.quebec` is the only gate.

The server leaves out local Claude sessions: a pod has no
`~/.claude/sessions`, and a browser cannot switch tmux panes. It keeps its
own `--hidden-file`, with the same rules as the TUI's, except that it never
forgets hidden local sessions, which it does not read; in a container, point
it at a writable volume.

### Web UI

The server also serves a web UI at `/`, live from the event stream: an app
bar with the counts, when the server last refreshed, and **Show hidden**,
**Hide done** and **Refresh** buttons; the rows on a card, each with a red
dot when it needs you, its name over its detail (nested rows indented under
their parent), its type and origin, its state as a coloured pill, its age
and, except on a source's error row, a **Hide** (or **Unhide**) button; a
status line and the key help at the bottom. Clicking the need you, busy or
idle badge filters the rows to only those it counts (the counts themselves
stay the totals); clicking the same badge again, or a different one, changes
or clears the filter. Light or dark, as the system says. The tab's title
counts the rows that need you, as
`(2) vigie`. The TUI's keys work too (`↑/↓`, `k/j`, `pgup/pgdn`,
`home/end`, `enter`, `r`, `h`, `H`, `d`; no `q`). Every name with a target is a
link, so a middle-click opens it in a new tab; enter opens the selected
row's target in a new tab too. A lost stream is said in the status line and
reconnected, with the previous rows kept. Any path that is not an API path
or a file of the UI loads the UI, except a missing file with an extension
(an asset an old page names), which is a 404. Only `http` and `https`
targets become links or open on enter.

With the builds routes on, the header's tab bar adds a **Builds** tab
(`/builds`; the board is **Agents**, `/`), live from
`/api/v1/builds/events` with the stream's state in its header (connected,
reconnecting, or fonderie down when the server answers `502`): a chip per
builder (platform, fonderie's state, since when, the workers when healthy,
the probe's error on hover), then a card per queue, those with a running or
pending build first, then by image and environment. A card lists its running
and pending builds (ref, short SHA, source and requester, ages, attempt,
Task, and for a pending one its state, due time, reason and merged
requests), each with a **Cancel** button that asks to confirm before the
`DELETE`; a refused cancel's message stays in the card for 5 s. Its last
finished builds are folded under **Recent**, with a failure's step and
error and the pin pull request's link; an empty queue says `idle` and its
last completion. The page only draws what fonderie sends: it starts,
reruns or submits no build. The board's keys do nothing there.

`go build` and `go install` embed a placeholder page that says the UI was
not built. To embed the UI, build it first, then build with the `webdist`
tag:

```bash
(cd web && npm ci && npm run build)
go build -tags webdist .
```

For work on the UI, `npm run dev` in `web/` serves it with Vite and proxies
`/api` to a `vigie serve` on `localhost:8080`. Its checks are `npm run lint`,
`npm run check` and `npm test` (the component tests run in Chromium:
`npx playwright install chromium` once).

**The server has no authentication.** Anyone who reaches it can read every
row and hide any of them. Bind it with `--listen` (default `:8080`, every
interface) to an address only an authenticating proxy reaches, such as
`127.0.0.1:8080` behind a forward-auth proxy; an empty address is refused. Its event streams stay open:
give the proxy's route no request timeout. The web UI has no login of its
own either: the proxy's is the only one.

### Image

The `Dockerfile` builds an image of `vigie serve` with the UI embedded, for
`linux/amd64` and `linux/arm64`, without emulation (Node and Go run on the
build platform, Go cross-compiles):

```bash
docker buildx build --platform linux/amd64,linux/arm64 .
```

It is `scratch` with the binary, the CA bundle (GitHub and Vikunja are
reached over HTTPS) and the licenses of everything it ships under
`/licenses`. It runs as `65532:65532`, listens on `8080`, and keeps its hidden
rows in `/data/hidden.json` (`VIGIE_HIDDEN_FILE`): mount a writable volume on
`/data` to keep them across restarts. Probe `GET /healthz` and
`GET /readyz`. In a pod it reads Kelos, the account usage Secrets
(`--claude-secrets`, `--claude-active-secret`, `--codex-secret`: its Role needs
`get` on them, or set those flags empty) and the Vikunja token Secret (unless
`VIKUNJA_API_TOKEN` is set) with its service account, and mints GitHub
tokens from the `VIGIE_GITHUB_APP_*` variables, else takes one from `GH_TOKEN`
or `GITHUB_TOKEN` (there is no `gh` in the image).

## Types and origins

TYPE says what a row represents. ORIGIN says where its work began: `local`
for local Claude sessions, `kelos` for Kelos Sessions,
`github` for PRs (Dependabot's included),
and `vikunja` for Vikunja tasks. Kelos Tasks use the explicit
`kelos.dev/origin` label, whose supported values are `github`, `vikunja`,
and `wiki`; a missing or unrecognized value is shown as `unknown` rather
than inferred from a Task name or prompt.

## Sources

| Type | Shows | Needs you when | Enter opens |
| --- | --- | --- | --- |
| `local claude` | Claude Code sessions on this machine: `busy`, `idle`, or another raw status | the status is neither busy nor idle | `tmux switch-client` to its pane, when vigie runs inside tmux |
| `kelos session` | Kelos Sessions: `busy`/`idle` from the `Active` condition, else the lowercased phase | the phase is `Failed` | the Kelos console |
| `kelos task` | Kelos Tasks. While one runs, its state is what it does: `implementing`, `discussing`, `conflict fix`, `cubic fix` (a review bot's findings; the bot's name comes from the Task), `pr follow-up`, `task follow-up`; a plumbing Task shows its Kelos role (`merge-close`, `pr-open`, `conflict-reconcile`). Otherwise `blocked` (waiting on its blockers), `waiting` (queued behind the branch lock), `pending`, `done` for an hour after completion, then hidden; `capped` (stopped on purpose by one of `--capped-exits`, such as the review round limit) while its pod still exists; else `failed`, DETAIL naming the container that failed and its exit code (`kelos-agent exit 1`), or Kelos's message when no container exited non-zero (the pod gone, or none failed), or its Vikunja task and PR when that message is empty too; the activity then starts DETAIL | the Task failed, unless capped | its run in Lucarne; with `--lucarne-url` empty or no Task UID, its PR, else its Vikunja task, else its logs in the console |
| `pr` | open PRs of the owner's non-archived repos (first 50), Dependabot's left out: `draft`, `conflicts`, `checks failing`, `checks running`, `changes requested`, `awaiting your review`; a `kelos:<variant>` label prefixes the title with `[variant]` | conflicts, failing checks, or awaiting review | the PR |
| `dependabot` | Dependabot's open PRs, by a search of their own (first 50), in the same states as `pr` | as `pr` | the PR |
| `usage` (in the header, not the table) | one reading per Kelos agent account, shown as `claude1`/`claude2`/`codex` (by position in `--claude-secrets`, then the Codex account; the Secret name stays the row's identity): the Claude subscription tokens (`--claude-secrets`, a missing Secret has no row) and the Codex ChatGPT login (`--codex-secret`), DETAIL each window's use and reset (`5h 12% resets 2h · 7d 34% resets 3d`), the ChatGPT plan first and `[active]` before the Claude account whose token is in `--claude-active-secret`: `ok`, `warning` (Claude warns, or a window is 80% used), `limited`, or `error` when the provider refuses the token | an account is `limited` (a spare Claude account is not flagged while `--claude-active-secret` is readable and holds another token), or in `error` (a spare account too) | the provider's usage page, from the web app bar (the TUI cannot select a header reading) |
| `vikunja` | tasks labelled in progress and not done, NAME the task id then its project and number in that project (`#1647 - Hollingsworth #577`), the title prefixed with the agent user they are assigned to: `PR open` (the task carries the `pr open` label Kelos adds while its PR is open), `agent started` (Kelos's newest notice says an agent was started or queued for it; DETAIL ends with the Kelos Task it names), `agent stopped`, `merged`, `ready`, `discuss` (Kelos's newest notice reports one of these), `reply from <user>` (someone else spoke last, Kelos included for any other notice), `idle` (you spoke last, or nobody did, and no agent is running) | the newest comment is neither yours nor a Kelos notice that needs nothing of you, and the PR is not open | the task |

An agent working on a row speaks for it: while a Kelos Task runs on a Vikunja
task or on a PR, that row takes the Task's state (`conflict fix`, `cubic fix`,
`implementing`, ...) and is not flagged, since nothing is waiting on you. A
Task that is `blocked`, `waiting` or `pending` does the same without being
busy. A row no Task links to is spoken for by the Task its `agent started`
notice names. Enter still opens the row's own target. When the Kelos Task source
fails, rows keep their own state. The header's busy count is agents only
(local sessions, Kelos Sessions and Tasks), so a Task speaking for its PR
and its Vikunja task counts once.

The account usage readings are shown on a line of their own under the header
counts (wrapped onto further lines when the terminal is too narrow; in the web
UI, in the app bar), each account coloured by its state and
marked `●` when it needs you, rather than as table rows. They are left out of
the counts and cannot be hidden.

A PR or agent reply that would need you but has been untouched for
`--stale-days` shows as `stale` and is not flagged, so abandoned experiments do
not stay at the top forever. So does a Kelos start notice that old: its agent
failed or vanished without a word.

Account usage is read once per `--usage-interval`, and a refresh in between
shows the last reading, its AGE the reading's. A Claude token from
`claude setup-token` may only make model requests, so vigie sends the smallest
one (one output token from Claude Haiku) and reads the
`anthropic-ratelimit-unified-*` headers of the answer; each reading spends that
much of the subscription. ChatGPT is asked at
`https://chatgpt.com/backend-api/wham/usage`, the endpoint the Codex CLI reads
its limits from, with the access token in the Secret's `auth.json`; vigie
never refreshes it (the Kelos controller does), so a stale token shows as
`error`. Neither endpoint is a documented interface.

Local sessions are read from `~/.claude/sessions/<pid>.json`, skipping those
whose process has exited. That directory is a Claude Code internal, not a
documented interface, and may change without notice.

## Configuration

Every flag defaults to an environment variable, then to a built-in value.
The former `ATOP_*` name remains a fallback for each renamed `VIGIE_*`
variable when the new name is unset.

| Flag | Environment | Default |
| --- | --- | --- |
| `--namespace` | `VIGIE_NAMESPACE` | `kelos-agents` |
| `--github-owner` | `VIGIE_GITHUB_OWNER` | `sperano` |
| `--vikunja-url` | `VIKUNJA_URL` | `https://vikunja.spe.quebec/api/v1` |
| `--token-namespace` | `VIGIE_TOKEN_NAMESPACE` | `vikunja` |
| `--token-secret` | `VIGIE_TOKEN_SECRET` | `agent-claude` |
| `--token-key` | `VIGIE_TOKEN_KEY` | `token` |
| `--operator` | `VIGIE_OPERATOR` | `eric` |
| `--kelos-user` (`--kelos-user=` makes Kelos notices replies; an empty `VIGIE_KELOS_USER` keeps the default) | `VIGIE_KELOS_USER` | `gordon` |
| `--in-progress-label` | `VIGIE_IN_PROGRESS_LABEL` | `1` |
| `--pr-open-label` | `VIGIE_PR_OPEN_LABEL` | `pr open` |
| `--console-url` | `VIGIE_CONSOLE_URL` | `https://kelos.spe.quebec` |
| `--lucarne-url` (empty: no run links) | `VIGIE_LUCARNE_URL` | `https://lucarne.spe.quebec` |
| `--lucarne-cluster` (not empty while `--lucarne-url` is set) | `VIGIE_LUCARNE_CLUSTER` | `hollingsworth` |
| `--capped-exits` (`<container>:<exit code>`, comma-separated; empty: every failure is `failed`) | `VIGIE_CAPPED_EXITS` | `review-round-cap:4` |
| `--stale-days` | `VIGIE_STALE_DAYS` | `30` |
| `--interval` | `VIGIE_INTERVAL` | `2m` |
| `--claude-secrets` (comma-separated Secrets in `--namespace`, key `CLAUDE_CODE_OAUTH_TOKEN`; `--claude-secrets=` shows none, an empty variable keeps the default) | `VIGIE_CLAUDE_SECRETS` | `claude-oauth-primary,claude-oauth-secondary` |
| `--claude-active-secret` (the copy Kelos uses now) | `VIGIE_CLAUDE_ACTIVE_SECRET` | `claude-oauth` |
| `--codex-secret` (key `CODEX_AUTH_JSON`; `--codex-secret=` shows none) | `VIGIE_CODEX_SECRET` | `codex-oauth` |
| `--usage-interval` | `VIGIE_USAGE_INTERVAL` | `10m` |
| `--hidden-file` | `VIGIE_HIDDEN_FILE` | `<user config dir>/vigie/hidden.json` (`~/.config` on Linux, `~/Library/Application Support` on macOS) |
| `--once` | | off |
| `--listen` (`vigie serve` only) | `VIGIE_LISTEN` | `:8080` |
| `--fonderie-url` (`vigie serve` only; with `--fonderie-token-file`, or neither) | `FONDERIE_URL` | empty: no builds |
| `--fonderie-token-file` (`vigie serve` only) | `FONDERIE_TOKEN_FILE` | empty |

The Vikunja token comes from `VIKUNJA_API_TOKEN`, else from the
`token-namespace`/`token-secret` Secret's `token-key`, read through the
Kubernetes API. Kelos is reached in-cluster when `KUBERNETES_SERVICE_HOST` is
set, else through the kubeconfig.

PRs are read from `https://api.github.com/graphql`. To read check states on
private repositories the token must be a GitHub App installation token or a
classic PAT: a fine-grained PAT cannot read them. An installation token
expires after an hour, so vigie mints its own when these three are set:

| Environment variable | Value |
| --- | --- |
| `VIGIE_GITHUB_APP_ID` | the App's numeric ID |
| `VIGIE_GITHUB_APP_INSTALLATION_ID` | the numeric ID of its installation on the owner |
| `VIGIE_GITHUB_APP_PRIVATE_KEY` | the App's private key, the PEM itself (PKCS#1 or PKCS#8; literal `\n` stand for newlines in a one-line value) |

vigie signs an RS256 JWT with the key (`iss` the App ID, `iat` a minute in
the past, `exp` 9 minutes ahead), exchanges it at
`POST /app/installations/{id}/access_tokens` for a token limited to
`checks`, `contents`, `metadata` and `pull_requests` read, even when the App
can write, refuses a token that grants more, and mints a new one 5 minutes
before the current one expires. Setting only some of the three stops vigie
at start-up with an error naming the missing ones; the key and the tokens are
never printed.

With none of them set, the token is the first found: `GH_TOKEN`, else
`GITHUB_TOKEN`, else the output of `gh auth token`.
`--operator` is your Vikunja username: a newest comment by anyone else is a
reply waiting on you. `--kelos-user` is the Vikunja user Kelos posts its
notices as. Each notice ends with a hidden `<!-- kelos:<kind> -->` marker
(Hollingsworth's `helm/kelos/README.md`, "Gordon Cole's voice"), and vigie
reads the kind: `start`, `restart`, `queued`, `branch-locked` and
`chain-started` show `agent started`; `stop` shows `agent stopped`;
`merged`, `ready`, `discuss` and `pr-open` show their kind (`pr-open` as
`PR open`); any other kind, or a comment without a marker, is a reply that
needs you. Comments are ordered by creation time, the higher id breaking a
same-second tie. `--pr-open-label` is the title of the label Kelos adds
to a task while its PR is open; empty turns `PR open` off.

Kelos Task activities come from the Task itself: its
`vikunja.spe.quebec/role` label (`pr-conflict`, `pr-followup`,
`task-followup`), its name (`vikunja-discuss-*`), and, for a PR follow-up,
the `Review bot:` line and the `<request>` of its prompt, which also names
the PR it works on (`PR: <url>`). A Task vigie does not know shows `running`.

## License

GPL-3.0. See [LICENSE](LICENSE).
