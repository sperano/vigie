// Command vigie is a top for coding agents: which one needs you, who is
// running what, who is idle.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"github.com/sperano/vigie/internal/config"
	"github.com/sperano/vigie/internal/hidden"
	"github.com/sperano/vigie/internal/source"
	"github.com/sperano/vigie/internal/ui"
)

const (
	appName = "vigie"
	// fallbackWidth is the --once width when stdout is not a terminal.
	fallbackWidth = 120
)

func main() {
	cfg, err := config.Parse(appName, os.Args[1:], os.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		if errors.Is(err, config.ErrInvalid) {
			fmt.Fprintln(os.Stderr, "vigie:", err)
		}
		os.Exit(2)
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "vigie:", err)
		os.Exit(1)
	}
}

func run(cfg config.Config) error {
	hiddenFile, err := hiddenStore(cfg.HiddenFile)
	if err != nil {
		return err
	}
	sources, err := buildSources(cfg)
	if err != nil {
		return err
	}
	fetch := func(ctx context.Context) []source.Row { return source.FetchAll(ctx, sources) }
	if cfg.Serve {
		return serve(cfg, fetch, sourceNames(sources), hiddenFile)
	}
	stdoutTTY := term.IsTerminal(os.Stdout.Fd())
	color := stdoutTTY && os.Getenv("NO_COLOR") == ""
	if cfg.Once {
		return printOnce(fetch, loadHidden(hiddenFile), stdoutTTY, color)
	}
	model := ui.New(ui.Options{
		Fetch:        fetch,
		Now:          time.Now,
		Opener:       ui.ExecOpener{},
		InTmux:       os.Getenv("TMUX") != "",
		Interval:     cfg.Interval,
		Color:        color,
		UpdateHidden: hiddenFile.Update,
	})
	_, err = tea.NewProgram(model).Run()
	return err
}

// hiddenStore is the file of hidden rows: path, else the default one.
func hiddenStore(path string) (hidden.File, error) {
	if path != "" {
		return hidden.File{Path: path}, nil
	}
	f, err := hidden.DefaultFile()
	if err != nil {
		return hidden.File{}, fmt.Errorf("hidden rows: %w (set --hidden-file)", err)
	}
	return f, nil
}

// loadHidden reads the hidden rows for --once. An unreadable file hides
// nothing: the snapshot matters more than the rows it would leave out.
func loadHidden(f hidden.File) hidden.Set {
	set, err := f.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "vigie: hidden rows ignored:", err)
	}
	return set
}

func printOnce(fetch func(context.Context) []source.Row, set hidden.Set, tty, color bool) error {
	rows := fetch(context.Background())
	width := fallbackWidth
	if tty {
		if w, _, err := term.GetSize(os.Stdout.Fd()); err == nil {
			width = w
		}
	}
	_, err := fmt.Print(ui.Snapshot(rows, set, time.Now(), width, color))
	return err
}

// buildSources lists the sources to fetch. The server leaves out the local
// Claude sessions: a pod has none, and a browser cannot switch tmux panes.
// A half-set GitHub App configuration is an error.
func buildSources(cfg config.Config) ([]source.Named, error) {
	kube := source.NewKubeClient(os.Getenv)
	httpClient := &http.Client{}
	githubToken, err := source.GitHubTokenSource(os.Getenv, source.ExecRunner, httpClient, time.Now)
	if err != nil {
		return nil, err
	}
	vikunjaWeb := source.VikunjaWebBase(cfg.VikunjaURL)
	kelos := source.Kelos{
		Namespace: cfg.Namespace, ConsoleURL: cfg.ConsoleURL, VikunjaWeb: vikunjaWeb,
		LucarneURL: cfg.LucarneURL, LucarneCluster: cfg.LucarneCluster,
		CappedExits: cfg.CappedExits, Client: kube, Now: time.Now,
	}
	github := source.GitHub{
		Owner: cfg.GitHubOwner, StaleDays: cfg.StaleDays, Client: httpClient,
		Token: githubToken, Now: time.Now,
	}
	vikunja := source.Vikunja{
		APIURL:          cfg.VikunjaURL,
		Token:           os.Getenv("VIKUNJA_API_TOKEN"),
		Secret:          source.TokenSecret{Namespace: cfg.TokenNamespace, Name: cfg.TokenSecret, Key: cfg.TokenKey},
		Operator:        cfg.Operator,
		KelosUser:       cfg.KelosUser,
		InProgressLabel: cfg.InProgressLabel,
		PROpenLabel:     cfg.PROpenLabel,
		StaleDays:       cfg.StaleDays,
		Client:          httpClient,
		Kube:            kube,
		Now:             time.Now,
	}
	sources := []source.Named{
		{Name: source.SourceKelosSession, Fetch: kelos.Sessions},
		{Name: source.SourceKelosTask, Fetch: kelos.Tasks},
	}
	sources = append(sources, githubSources(github)...)
	sources = append(sources, source.Named{Name: source.SourceVikunja, Fetch: vikunja.Fetch})
	if usage := usageSource(cfg, kube, httpClient); usage != nil {
		sources = append(sources, source.Named{Name: source.SourceUsage, Fetch: usage.Fetch})
	}
	if cfg.Serve {
		return sources, nil
	}
	return append([]source.Named{{Name: source.SourceLocal, Fetch: fetchLocal}}, sources...), nil
}

// githubSources lists the two PR sources: other PRs, then Dependabot's, each
// from its own search.
func githubSources(github source.GitHub) []source.Named {
	return []source.Named{
		{Name: source.SourcePR, Fetch: github.Fetch},
		{Name: source.SourceDependabot, Fetch: github.Dependabot},
	}
}

// usageSource reports the agents' account limits, or nil when no account
// Secret is configured.
func usageSource(cfg config.Config, kube source.KubeClient, client *http.Client) *source.Usage {
	if len(cfg.ClaudeSecrets) == 0 && cfg.CodexSecret == "" {
		return nil
	}
	return &source.Usage{
		Namespace: cfg.Namespace, ClaudeSecrets: cfg.ClaudeSecrets, ClaudeActive: cfg.ClaudeActive,
		CodexSecret: cfg.CodexSecret, Every: cfg.UsageInterval, Kube: kube, Client: client, Now: time.Now,
	}
}

// sourceNames lists the names of sources, in order.
func sourceNames(sources []source.Named) []string {
	names := make([]string, 0, len(sources))
	for _, s := range sources {
		names = append(names, s.Name)
	}
	return names
}

// fetchLocal lists local sessions; a missing home directory fails only this
// source.
func fetchLocal(context.Context) ([]source.Row, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return source.LocalSessions{Home: home, Alive: source.PIDAlive}.Fetch()
}
