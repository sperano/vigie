// Package config parses vigie's flags, each defaulting to an environment
// variable and then to a built-in value.
package config

import (
	"errors"
	"flag"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// ErrInvalid marks a bad environment value or setting; flag syntax errors
// are reported by the flag package itself.
var ErrInvalid = errors.New("invalid configuration")

// Built-in defaults, used when neither a flag nor its environment variable is set.
const (
	DefaultNamespace       = "kelos-agents"
	DefaultGitHubOwner     = "sperano"
	DefaultVikunjaURL      = "https://vikunja.spe.quebec/api/v1"
	DefaultTokenNamespace  = "vikunja"
	DefaultTokenSecret     = "agent-claude"
	DefaultTokenKey        = "token"
	DefaultOperator        = "eric"
	DefaultKelosUser       = "gordon"
	DefaultInProgressLabel = 1
	DefaultPROpenLabel     = "pr open"
	DefaultConsoleURL      = "https://kelos.spe.quebec"
	DefaultLucarneURL      = "https://lucarne.spe.quebec"
	DefaultLucarneCluster  = "hollingsworth"
	// DefaultCappedExits is the Kelos chart's review round cap: its
	// review-round-cap init container exits 4 once a PR used up its rounds.
	DefaultCappedExits = "review-round-cap:4"
	DefaultStaleDays   = 30
	DefaultInterval    = 2 * time.Minute
	DefaultListen      = ":8080"
	// DefaultClaudeSecrets are the Kelos chart's stored Claude subscription
	// tokens; DefaultClaudeActive is the copy the agents use now.
	DefaultClaudeSecrets = "claude-oauth-primary,claude-oauth-secondary"
	DefaultClaudeActive  = "claude-oauth"
	DefaultCodexSecret   = "codex-oauth"
	// DefaultUsageInterval is how long an account's usage reading is kept:
	// each Claude reading is a (one-token) request on the subscription.
	DefaultUsageInterval = 10 * time.Minute
	currentEnvPrefix     = "VIGIE_"
	legacyEnvPrefix      = "ATOP_"
)

// ServeCommand is the subcommand that starts the HTTP server.
const ServeCommand = "serve"

// Config holds every setting vigie reads at start-up.
type Config struct {
	Namespace       string
	GitHubOwner     string
	VikunjaURL      string
	TokenNamespace  string
	TokenSecret     string
	TokenKey        string
	Operator        string
	KelosUser       string
	InProgressLabel int
	PROpenLabel     string
	ConsoleURL      string
	LucarneURL      string
	LucarneCluster  string
	// CappedExits are the container exits (init or main) that stop a Kelos
	// Task on purpose; such a Task shows as capped, not failed.
	CappedExits ExitList
	StaleDays   int
	Interval    time.Duration
	// ClaudeSecrets and CodexSecret name the Secrets in Namespace of the
	// accounts whose usage is shown; empty ones are off. ClaudeActive is
	// the Secret of the token Kelos uses now; empty (or missing), no
	// Claude account is marked active and every limited one needs you.
	ClaudeSecrets NameList
	ClaudeActive  string
	CodexSecret   string
	// UsageInterval is how long an account's usage reading is reused.
	UsageInterval time.Duration
	// HiddenFile is where hidden rows are kept; empty means
	// hidden.DefaultFile.
	HiddenFile string
	Once       bool
	// Serve runs the HTTP server (vigie serve) instead of the TUI.
	Serve bool
	// Listen is the server's bind address; set only with Serve.
	Listen string
	// FonderieURL and FonderieTokenFile turn the build queue relay on
	// (vigie serve only): both set, or neither.
	FonderieURL       string
	FonderieTokenFile string
}

// Parse reads flags from args, taking each default from getenv when set.
// A first argument of ServeCommand selects the server, whose flags are the
// same plus --listen and minus --once.
func Parse(name string, args []string, getenv func(string) string) (Config, error) {
	var c Config
	if len(args) > 0 && args[0] == ServeCommand {
		c.Serve = true
		name += " " + ServeCommand
		args = args[1:]
	}
	env := envDefaults{getenv: getenv}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	c.register(fs, &env)
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if env.err != nil {
		return Config{}, env.err
	}
	if fs.NArg() > 0 {
		return Config{}, fmt.Errorf("%w: unexpected argument %q", ErrInvalid, fs.Arg(0))
	}
	if c.Serve && c.Listen == "" {
		return Config{}, fmt.Errorf("%w: listen address must not be empty", ErrInvalid)
	}
	if err := c.checkFonderie(); err != nil {
		return Config{}, err
	}
	if c.LucarneURL != "" && c.LucarneCluster == "" {
		return Config{}, fmt.Errorf("%w: lucarne cluster must not be empty while the Lucarne URL is set", ErrInvalid)
	}
	if c.Interval <= 0 {
		return Config{}, fmt.Errorf("%w: interval must be positive, got %s", ErrInvalid, c.Interval)
	}
	if c.UsageInterval <= 0 {
		return Config{}, fmt.Errorf("%w: usage interval must be positive, got %s", ErrInvalid, c.UsageInterval)
	}
	return c, nil
}

// checkFonderie refuses half the fonderie settings, and a URL that is not
// http(s)://host.
func (c *Config) checkFonderie() error {
	if (c.FonderieURL == "") != (c.FonderieTokenFile == "") {
		return fmt.Errorf("%w: set both --fonderie-url and --fonderie-token-file, or neither", ErrInvalid)
	}
	if c.FonderieURL == "" {
		return nil
	}
	u, err := url.Parse(c.FonderieURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%w: fonderie URL %q: want http(s)://host", ErrInvalid, c.FonderieURL)
	}
	return nil
}

// register defines c's flags on fs, those of the server when c.Serve is set.
func (c *Config) register(fs *flag.FlagSet, env *envDefaults) {
	fs.StringVar(&c.Namespace, "namespace", env.renamedStr("NAMESPACE", DefaultNamespace), "Kelos namespace (VIGIE_NAMESPACE)")
	fs.StringVar(&c.GitHubOwner, "github-owner", env.renamedStr("GITHUB_OWNER", DefaultGitHubOwner), "GitHub owner whose open PRs are listed (VIGIE_GITHUB_OWNER)")
	fs.StringVar(&c.VikunjaURL, "vikunja-url", env.str("VIKUNJA_URL", "", DefaultVikunjaURL), "Vikunja API URL (VIKUNJA_URL)")
	fs.StringVar(&c.TokenNamespace, "token-namespace", env.renamedStr("TOKEN_NAMESPACE", DefaultTokenNamespace), "namespace of the Vikunja token Secret (VIGIE_TOKEN_NAMESPACE)")
	fs.StringVar(&c.TokenSecret, "token-secret", env.renamedStr("TOKEN_SECRET", DefaultTokenSecret), "name of the Vikunja token Secret (VIGIE_TOKEN_SECRET)")
	fs.StringVar(&c.TokenKey, "token-key", env.renamedStr("TOKEN_KEY", DefaultTokenKey), "key of the Vikunja token in the Secret (VIGIE_TOKEN_KEY)")
	fs.StringVar(&c.Operator, "operator", env.renamedStr("OPERATOR", DefaultOperator), "your Vikunja username (VIGIE_OPERATOR)")
	fs.StringVar(&c.KelosUser, "kelos-user", env.str(currentEnvPrefix+"KELOS_USER", "", DefaultKelosUser), "Vikunja username Kelos posts its notices as; its start and report notices do not need you (VIGIE_KELOS_USER)")
	fs.IntVar(&c.InProgressLabel, "in-progress-label", env.renamedInteger("IN_PROGRESS_LABEL", DefaultInProgressLabel), "id of the Vikunja \"in progress\" label (VIGIE_IN_PROGRESS_LABEL)")
	fs.StringVar(&c.PROpenLabel, "pr-open-label", env.renamedStr("PR_OPEN_LABEL", DefaultPROpenLabel), "title of the Vikunja label on tasks whose PR is open (VIGIE_PR_OPEN_LABEL)")
	fs.StringVar(&c.ConsoleURL, "console-url", env.renamedStr("CONSOLE_URL", DefaultConsoleURL), "Kelos console URL (VIGIE_CONSOLE_URL)")
	fs.StringVar(&c.LucarneURL, "lucarne-url", env.str(currentEnvPrefix+"LUCARNE_URL", "", DefaultLucarneURL), "Lucarne URL, where enter opens a Kelos Task's run; empty opens its PR, Vikunja task or console logs (VIGIE_LUCARNE_URL)")
	fs.StringVar(&c.LucarneCluster, "lucarne-cluster", env.str(currentEnvPrefix+"LUCARNE_CLUSTER", "", DefaultLucarneCluster), "cluster name in Lucarne run links; not empty while -lucarne-url is set (VIGIE_LUCARNE_CLUSTER)")
	env.exits(&c.CappedExits, currentEnvPrefix+"CAPPED_EXITS", DefaultCappedExits)
	fs.Var(&c.CappedExits, "capped-exits", "comma-separated <container>:<exit code> stops of a Kelos Task shown as capped, not failed; empty shows every failure as failed (VIGIE_CAPPED_EXITS)")
	fs.IntVar(&c.StaleDays, "stale-days", env.renamedInteger("STALE_DAYS", DefaultStaleDays), "days after which an untouched PR or reply is stale (VIGIE_STALE_DAYS)")
	fs.DurationVar(&c.Interval, "interval", env.renamedDuration("INTERVAL", DefaultInterval), "refresh interval (VIGIE_INTERVAL)")
	c.registerUsage(fs, env)
	fs.StringVar(&c.HiddenFile, "hidden-file", env.renamedStr("HIDDEN_FILE", ""), "file of the hidden rows (VIGIE_HIDDEN_FILE; default <user config dir>/vigie/hidden.json)")
	if c.Serve {
		fs.StringVar(&c.Listen, "listen", env.str(currentEnvPrefix+"LISTEN", "", DefaultListen), "address the server listens on (VIGIE_LISTEN)")
		fs.StringVar(&c.FonderieURL, "fonderie-url", env.str("FONDERIE_URL", "", ""), "fonderie's URL, whose build queues the server relays; set both it and -fonderie-token-file, or neither to turn builds off (FONDERIE_URL)")
		fs.StringVar(&c.FonderieTokenFile, "fonderie-token-file", env.str("FONDERIE_TOKEN_FILE", "", ""), "file holding fonderie's API bearer token (FONDERIE_TOKEN_FILE)")
		return
	}
	fs.BoolVar(&c.Once, "once", false, "print one plain-text snapshot and exit")
}

// registerUsage defines the flags of the account usage source.
func (c *Config) registerUsage(fs *flag.FlagSet, env *envDefaults) {
	key := currentEnvPrefix + "CLAUDE_SECRETS"
	if err := c.ClaudeSecrets.Set(env.str(key, "", DefaultClaudeSecrets)); err != nil {
		env.fail(key, err)
	}
	fs.Var(&c.ClaudeSecrets, "claude-secrets", "comma-separated Secrets in the Kelos namespace holding the Claude subscription tokens whose usage is shown; empty shows none (VIGIE_CLAUDE_SECRETS)")
	fs.StringVar(&c.ClaudeActive, "claude-active-secret", env.str(currentEnvPrefix+"CLAUDE_ACTIVE_SECRET", "", DefaultClaudeActive), "Secret holding the Claude token Kelos uses now; the account matching it is marked active (VIGIE_CLAUDE_ACTIVE_SECRET)")
	fs.StringVar(&c.CodexSecret, "codex-secret", env.str(currentEnvPrefix+"CODEX_SECRET", "", DefaultCodexSecret), "Secret holding the Codex (ChatGPT) login whose usage is shown; empty shows none (VIGIE_CODEX_SECRET)")
	fs.DurationVar(&c.UsageInterval, "usage-interval", env.duration(currentEnvPrefix+"USAGE_INTERVAL", "", DefaultUsageInterval), "how long an account's usage reading is reused (VIGIE_USAGE_INTERVAL)")
}

// envDefaults reads defaults from the environment, keeping the first parse error.
type envDefaults struct {
	getenv func(string) string
	err    error
}

func (e *envDefaults) renamedStr(suffix, fallback string) string {
	return e.str(currentEnvPrefix+suffix, legacyEnvPrefix+suffix, fallback)
}

func (e *envDefaults) renamedInteger(suffix string, fallback int) int {
	key, v := e.value(currentEnvPrefix+suffix, legacyEnvPrefix+suffix)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		e.fail(key, err)
		return fallback
	}
	return n
}

func (e *envDefaults) renamedDuration(suffix string, fallback time.Duration) time.Duration {
	return e.duration(currentEnvPrefix+suffix, legacyEnvPrefix+suffix, fallback)
}

func (e *envDefaults) duration(primary, legacy string, fallback time.Duration) time.Duration {
	key, v := e.value(primary, legacy)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		e.fail(key, err)
		return fallback
	}
	return d
}

func (e *envDefaults) str(primary, legacy, fallback string) string {
	_, v := e.value(primary, legacy)
	if v == "" {
		return fallback
	}
	return v
}

func (e *envDefaults) value(primary, legacy string) (string, string) {
	if v := e.getenv(primary); v != "" {
		return primary, v
	}
	if legacy != "" {
		if v := e.getenv(legacy); v != "" {
			return legacy, v
		}
	}
	return "", ""
}

func (e *envDefaults) fail(key string, err error) {
	if e.err == nil {
		e.err = fmt.Errorf("%w: %s: %w", ErrInvalid, key, err)
	}
}
