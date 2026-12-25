package ops

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/pkg/browser"
	webui "github.com/romankreisel/decision-forge/apps/cli/web-ui"
	"github.com/romankreisel/decision-forge/pkg/api"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/romankreisel/decision-forge/pkg/secrets"
	"github.com/romankreisel/decision-forge/pkg/watch"
	"github.com/romankreisel/decision-forge/pkg/webprotocol"
)

// WebOptions configures RunWeb.
type WebOptions struct {
	NoBrowser bool
	OpenDocs  bool
	Port      int
	// Stdio selects the session control channel: "" and "human" keep the
	// interactive banner and Q/ENTER stdin contract, "jsonl" turns stdout into
	// the launcher's newline-delimited JSON protocol.
	Stdio string
	// Lifecycle allows tests to inject a preconfigured session manager.
	Lifecycle *api.SessionManager
	// SecureCookies forces the Secure attribute on the session cookie. Loopback
	// HTTP is the only supported transport in v1, so production always passes
	// false; the flag exists for a future HTTPS path.
	SecureCookies bool

	// OpenURL opens a URL in the user's browser. Defaults to browser.OpenURL;
	// tests inject a recording stub.
	OpenURL func(string) error
	// CLIHelp renders the same help text as `dfcli ... --help`; the chat's
	// cli_help tool uses it. Nil disables the tool.
	CLIHelp func(...string) (string, error)
}

// secretStoreFromEnv returns the secret store for the web server, selected by
// the DF_SECRET_STORE environment variable: "keyring" (the default) uses the
// OS keychain, "memory" uses a volatile in-memory store intended for automated
// tests and sandboxed runs where the real keychain must not be touched. Any
// other value fails loudly so a typo cannot silently downgrade secret storage.
func secretStoreFromEnv(getenv func(string) string) (secrets.Store, error) {
	switch value := getenv("DF_SECRET_STORE"); value {
	case "", "keyring":
		return secrets.NewKeyringStore("decisionforge"), nil
	case "memory":
		return secrets.NewMemoryStore(), nil
	default:
		return nil, fmt.Errorf("invalid DF_SECRET_STORE %q (valid: keyring, memory)", value)
	}
}

// RunWeb starts the local web server exposing the API and embedded web UI,
// optionally opening a browser. In jsonl mode the return value is reported as
// the final log/exit events so the launcher sees a structured failure instead
// of a silent dead process.
func RunWeb(env Env, opts WebOptions) error {
	jsonMode := opts.Stdio == "jsonl"
	out := newWebOutput(env, opts.Stdio)

	err := runWeb(env, opts, out)
	if !jsonMode {
		return err
	}
	if err != nil {
		out.Log(webprotocol.LevelError, err.Error())
		out.Exit(1)
		return err
	}
	out.Exit(0)
	return nil
}

func runWeb(env Env, opts WebOptions, out webOutput) error {
	jsonMode := opts.Stdio == "jsonl"

	proj, err := env.Project()
	if err != nil {
		return fmt.Errorf("resolve project: %w", err)
	}

	store, err := secretStoreFromEnv(os.Getenv)
	if err != nil {
		return err
	}

	lifecycle := opts.Lifecycle
	if lifecycle == nil {
		lifecycle = api.NewSessionManager()
	}
	openURL := opts.OpenURL
	if openURL == nil {
		openURL = browser.OpenURL
	}
	handler := NewAPIHandler(proj.Repo,
		WithProjectConfig(proj.Root),
		WithSecretStore(store),
		WithCLIHelp(opts.CLIHelp),
	)
	var sidecarLog func(string)
	if env.Stderr != nil {
		sidecarLog = func(message string) {
			fmt.Fprintf(env.Stderr, "%s sidecar: %s\n", time.Now().Format("15:04:05"), message)
		}
	}
	updater := newSidecarUpdater(handler, sidecarLog)
	handler.setSidecarUpdater(updater)
	defer updater.Stop()
	updater.Trigger()
	addr := "127.0.0.1:" + strconv.Itoa(opts.Port)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		// An occupied port is a startup error. With the default Port 0 the OS
		// assigns a free port, so this can only happen for an explicit port.
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	// Release the socket on every early return (router build, token mint) and
	// after the server drains. Server.Shutdown already closes it; the duplicate
	// close is a harmless no-op.
	defer func() { _ = listener.Close() }()

	addr = listener.Addr().String()
	// addr is host:port
	_, portStr, _ := net.SplitHostPort(addr)
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return fmt.Errorf("parse listener port %q: %w", portStr, err)
	}
	uiURL := "http://" + addr
	docsURL := uiURL + "/docs"

	secureCookies := opts.SecureCookies
	// Loopback HTTP is the only supported transport in v1, so the cookie is
	// never marked Secure unless a caller explicitly opts in.

	router, _, err := api.NewRouterWithLifecycle(handler, lifecycle, secureCookies)
	if err != nil {
		return fmt.Errorf("build API router: %w", err)
	}

	// The corpus watcher turns external writes into one corpus.changed event
	// and wakes the background sidecar updater. It always polls while the web
	// server runs; the saved config decides whether events and automatic
	// sidecar updates are emitted on each change.
	initialCfg, cfgErr := handler.loadConfig()
	watchDebounce := 250 * time.Millisecond
	watchDirsList := []string{proj.AdrDir}
	if cfgErr == nil {
		watchDebounce = initialCfg.WatcherDebounce()
		watchDirsList = watchDirs(proj.Root, proj.AdrDir, initialCfg)
	}
	var watcher *watch.Watcher
	extraFiles := []string{config.ConfigPath(proj.Root)}
	if aiSettingsPath, aiPathErr := config.AISettingsPath(proj.Root); aiPathErr == nil {
		extraFiles = append(extraFiles, aiSettingsPath)
	}
	watcher = watch.New(watch.Options{
		Dirs:       watchDirsList,
		ExtraFiles: extraFiles,
		Debounce:   watchDebounce,
		OnChange: func(changes watch.ChangeSet) {
			handler.applyCorpusChanges(changes)
			cfg, err := handler.loadConfig()
			if err != nil {
				lifecycle.Broadcast(api.LifecycleEvent{Type: "corpus.changed"})
				updater.Trigger()
				return
			}
			// A manual config edit can move adr_dir or change templates; keep
			// the watcher directory set in sync with the loaded configuration.
			setWatcherDirsIfChanged(watcher, watchDirs(proj.Root, cfg.AdrDirAbs(proj.Root), cfg))
			if cfg.WatcherOn() {
				lifecycle.Broadcast(api.LifecycleEvent{Type: "corpus.changed"})
			}
			if cfg.SidecarAutoUpdateOn() {
				updater.Trigger()
			}
		},
	})
	handler.setWatcherDirs(watcher)
	watcher.Start()
	defer watcher.Stop()
	// Abandoned temp files from a killed writer are harmless but noisy; the
	// age threshold keeps a live writer's temp file untouched.
	_, _ = fsutil.CleanStaleTemp(proj.AdrDir)

	settings := webui.Settings{APIBaseURL: uiURL}

	mux := http.NewServeMux()
	mux.Handle("/api/", router)
	mux.Handle("/docs", api.DocsHandler())
	mux.Handle("/swagger-ui-bundle.js", api.SwaggerBundleHandler())
	mux.Handle("/swagger-ui.css", api.SwaggerCSSHandler())
	mux.Handle("/swagger-init.js", api.SwaggerInitHandler())
	mux.Handle("/favicon.ico", api.FaviconHandler())
	mux.Handle("/assets/settings.json", webui.SettingsHandler(settings))
	mux.Handle("/", webui.Handler())

	allowedHosts := []string{
		"127.0.0.1:" + portStr,
		"localhost:" + portStr,
		"[::1]:" + portStr,
	}
	allowedOrigins := []string{
		"http://127.0.0.1:" + portStr,
		"http://localhost:" + portStr,
	}

	// Security middleware chain.
	var inner http.Handler = mux
	inner = api.BootstrapRateLimit(inner)
	inner = api.OriginCheck(allowedOrigins, inner)
	inner = api.HostAllowlist(allowedHosts, inner)
	inner = api.SecurityHeaders(inner)

	token, err := lifecycle.NewBootstrapToken()
	if err != nil {
		return err
	}
	bootstrapURL := uiURL + "/#bootstrap=" + token

	// ready is the startup log event: it carries the chosen port, both URLs,
	// the initial token, its link, and the active session count. It is written
	// before the browser opens and before server.Serve starts the accept loop.
	out.Ready(webprotocol.Ready{
		Type:     webprotocol.EventReady,
		Version:  webprotocol.Version,
		Port:     port,
		URL:      uiURL,
		Docs:     docsURL,
		Token:    token,
		Link:     bootstrapURL,
		Sessions: lifecycle.SessionCount(),
	})

	if !opts.NoBrowser {
		// --open-docs opens the docs in an additional tab, then the UI last so
		// it has focus. The docs tab never opens /api/events and therefore does
		// not count as a lifecycle subscriber.
		if opts.OpenDocs {
			if err := openURL(docsURL); err != nil {
				out.Log(webprotocol.LevelWarn, "could not open API docs in browser: "+err.Error())
			}
		}
		if err := openURL(bootstrapURL); err != nil {
			out.Log(webprotocol.LevelWarn, "could not open browser: "+err.Error())
		}
	}

	server := &http.Server{
		Handler:           inner,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- server.Serve(listener)
	}()

	inputCh := make(chan string, 1)
	go readCommands(env.Stdin, inputCh)

	shutdown := func(reason string) error {
		// The shutdown event must precede the SSE broadcast and the drain so a
		// launcher sees it while the connection is still alive.
		out.Shutdown(reason)
		lifecycle.BroadcastShutdown()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// Stop background writers before draining HTTP: watcher events and
		// sidecar/export work must not start or continue while the server is
		// exiting or leave temporary artifacts behind.
		updater.CancelRunning(ctx)
		updater.Stop()
		watcher.Stop()
		apiExportJobManager().Shutdown()
		apiSidecarJobManager().Shutdown()
		if err := server.Shutdown(ctx); err != nil {
			// A drain timeout is a human diagnostic in both modes; stderr is
			// the diagnostic channel even when stdout is JSONL.
			fmt.Fprintf(env.Stderr, "graceful shutdown timed out: %v; forcing close\n", err)
			_ = server.Close()
		}
		err := <-errCh
		if err == nil || errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}

	// Signal handling.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	// The server runs until Q, Ctrl+C/SIGTERM, a lifecycle shutdown request,
	// or a serve error. The lifecycle logger stays installed so the
	// per-session launcher log records the bootstrap/auth/subscriber sequence;
	// lines are timestamped so that sequence can be correlated.
	if env.Stderr != nil {
		lifecycle.SetLogger(func(format string, args ...any) {
			fmt.Fprintf(env.Stderr, "%s lifecycle: "+format+"\n", append([]any{time.Now().Format("15:04:05")}, args...)...)
		})
	}

	for {
		select {
		case err := <-errCh:
			if err == nil || errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		case sig := <-sigCh:
			return shutdown(sig.String())
		case <-lifecycle.ShutdownSignal():
			return shutdown("shutdown requested")
		case ev := <-lifecycle.BootstrapConsumed():
			out.TokenConsumed(webprotocol.TokenConsumed{
				Type:     webprotocol.EventTokenConsumed,
				Token:    ev.ReplacementToken,
				Link:     uiURL + "/#bootstrap=" + ev.ReplacementToken,
				Sessions: ev.ActiveSessions,
			})
		case line, ok := <-inputCh:
			if !ok {
				// stdin closed; keep serving until the server exits.
				inputCh = nil
				continue
			}
			if jsonMode {
				if reason, shutdownNow := handleProtocolLine(line, lifecycle, out, uiURL); shutdownNow {
					return shutdown(reason)
				}
				continue
			}
			switch strings.TrimSpace(strings.ToUpper(line)) {
			case "Q":
				return shutdown("Q")
			case "":
				mintToken(lifecycle, out, uiURL)
			}
		}
	}
}

// watchDirs returns the directories whose changes clients must see: the ADR
// directory plus any template directory configured outside it.
func watchDirs(projectRoot, adrDir string, cfg *config.Config) []string {
	dirs := []string{adrDir}
	seen := map[string]bool{adrDir: true}
	for _, template := range cfg.Templates {
		dir := filepath.Dir(filepath.Join(adrDir, filepath.FromSlash(template.Path)))
		if seen[dir] {
			continue
		}
		seen[dir] = true
		dirs = append(dirs, dir)
	}
	_ = projectRoot
	return dirs
}

// handleProtocolLine parses one JSONL command. The shutdown flag is true when
// the command asks the server to stop; a malformed or unknown line emits a log
// warning and leaves the server serving.
func handleProtocolLine(line string, lifecycle *api.SessionManager, out webOutput, uiURL string) (reason string, shutdownNow bool) {
	cmd, err := webprotocol.ParseCommand([]byte(line))
	if err != nil {
		out.Log(webprotocol.LevelWarn, err.Error())
		return "", false
	}

	switch cmd.Type {
	case webprotocol.CommandOpen:
		mintToken(lifecycle, out, uiURL)
		return "", false
	case webprotocol.CommandShutdown:
		reason = cmd.Reason
		if reason == "" {
			reason = "stdio"
		}
		return reason, true
	default:
		// ParseCommand rejects every other type, so this is unreachable. Keep
		// the default defensive instead of silently shutting down.
		out.Log(webprotocol.LevelWarn, "unknown command type: "+cmd.Type)
		return "", false
	}
}

// mintToken creates a fresh single-use bootstrap token and reports it through
// the selected output channel.
func mintToken(lifecycle *api.SessionManager, out webOutput, uiURL string) {
	newToken, err := lifecycle.NewBootstrapToken()
	if err != nil {
		out.Log(webprotocol.LevelError, err.Error())
		return
	}
	out.TokenMinted(webprotocol.TokenMinted{
		Type:     webprotocol.EventTokenMinted,
		Token:    newToken,
		Link:     uiURL + "/#bootstrap=" + newToken,
		Sessions: lifecycle.SessionCount(),
	})
}

func readCommands(stdin io.Reader, out chan<- string) {
	if stdin == nil {
		close(out)
		return
	}
	r := bufio.NewReader(stdin)
	for {
		line, err := r.ReadString('\n')
		if len(line) > 0 || err == nil {
			out <- strings.TrimRight(line, "\r\n")
		}
		if err != nil {
			close(out)
			return
		}
	}
}
