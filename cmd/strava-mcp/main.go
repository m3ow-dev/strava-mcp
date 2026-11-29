// Command strava-mcp is a Model Context Protocol server for the Strava API.
//
// Without arguments it speaks MCP over stdin/stdout, which is how MCP clients
// such as OpenCode run it. The remaining sub-commands are helpers for the
// terminal: version, check (verify the credentials against Strava) and
// setup-auth (obtain tokens without the browser callback flow).
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/r-huijts/strava-mcp/internal/auth"
	"github.com/r-huijts/strava-mcp/internal/config"
	"github.com/r-huijts/strava-mcp/internal/mcpserver"
	"github.com/r-huijts/strava-mcp/internal/serverinfo"
	"github.com/r-huijts/strava-mcp/internal/strava"
	"github.com/r-huijts/strava-mcp/internal/tools"
)

const usage = `strava-mcp — Strava MCP server

Usage:
  strava-mcp                 Start the MCP server on stdio (the default).
  strava-mcp version         Print the server version.
  strava-mcp check           Verify the configured credentials against the Strava API.
  strava-mcp setup-auth      Obtain tokens interactively, without the browser callback flow.
  strava-mcp help            Show this help.

Environment:
  STRAVA_CLIENT_ID, STRAVA_CLIENT_SECRET     Strava application credentials
  STRAVA_ACCESS_TOKEN, STRAVA_REFRESH_TOKEN  Athlete tokens (refreshed automatically)
  ROUTE_EXPORT_PATH                          Directory for GPX/TCX exports
  STRAVA_AUTH_PORT                           Port of the connect-strava callback server (default 8111)
  STRAVA_API_URL, STRAVA_OAUTH_URL           Strava endpoints, for proxies (defaults: www.strava.com)
  LOG_LEVEL                                  debug, info, warn or error (default info)

Credentials are read from the environment, then from a .env file in the
working directory, then from ~/.config/strava-mcp/config.json.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	logger := newLogger(stderr)
	switch cmd {
	case "serve", "start":
		return serve(ctx, logger)
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "%s %s (%s)\n", serverinfo.Name, serverinfo.Get().Version, serverinfo.PackageName)
		return nil
	case "check":
		return check(ctx, stdout, logger)
	case "setup-auth":
		return setupAuth(ctx, stdin, stdout, stderr)
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return nil
	default:
		return fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
}

// newLogger writes diagnostics to stderr. stdout is never used: while the
// server runs it carries the MCP protocol.
func newLogger(w io.Writer) *slog.Logger {
	level := slog.LevelInfo
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		if err := level.UnmarshalText([]byte(v)); err != nil {
			level = slog.LevelInfo
		}
	}
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}

// Environment overrides for the Strava endpoints, for proxies and tests.
const (
	EnvAPIURL   = "STRAVA_API_URL"   // API root
	EnvOAuthURL = "STRAVA_OAUTH_URL" // OAuth token endpoint
)

// prepare loads the working directory's .env file and builds the tool
// dependencies.
func prepare(logger *slog.Logger) (*tools.Deps, error) {
	if n, err := config.LoadDotEnv(config.DotEnvFile); err != nil {
		logger.Warn("could not read .env file", "error", err)
	} else if n > 0 {
		logger.Info("loaded environment from .env", "variables", n)
	}
	store, err := config.DefaultStore()
	if err != nil {
		return nil, fmt.Errorf("locating the config file: %w", err)
	}
	client := strava.NewClient(store, logger)
	client.UserAgent = "strava-mcp/" + serverinfo.Get().Version + " (+" + serverinfo.WebsiteURL + ")"
	if u := strings.TrimSuffix(os.Getenv(EnvAPIURL), "/"); u != "" {
		client.BaseURL = u
	}
	if u := strings.TrimSuffix(os.Getenv(EnvOAuthURL), "/"); u != "" {
		client.TokenURL = u
	}
	return &tools.Deps{
		Client: client,
		Store:  store,
		Auth:   auth.NewManager(store, client.ExchangeAuthorizationCode, logger),
		Logger: logger,
		Info:   serverinfo.Get(),
	}, nil
}

func serve(ctx context.Context, logger *slog.Logger) error {
	deps, err := prepare(logger)
	if err != nil {
		return err
	}
	return mcpserver.ServeStdio(ctx, deps, logger)
}

// check verifies the configured credentials with two cheap API calls.
func check(ctx context.Context, stdout io.Writer, logger *slog.Logger) error {
	deps, err := prepare(logger)
	if err != nil {
		return err
	}
	info := deps.Info
	fmt.Fprintf(stdout, "%s %s\n", info.Name, info.Version)
	fmt.Fprintf(stdout, "Config file: %s (%s)\n", deps.Store.Path(), fileState(deps.Store.Path()))
	// Report the credentials the server will actually use, and where each
	// one comes from: the environment wins over the config file.
	cfg := deps.Store.Load()
	fromFile := map[string]string{
		config.EnvClientID:     cfg.ClientID,
		config.EnvClientSecret: cfg.ClientSecret,
		config.EnvAccessToken:  cfg.AccessToken,
		config.EnvRefreshToken: cfg.RefreshToken,
	}
	for _, key := range []string{config.EnvClientID, config.EnvClientSecret, config.EnvAccessToken, config.EnvRefreshToken, config.EnvRouteExportPath} {
		state := "missing"
		switch v := os.Getenv(key); {
		case v == config.PlaceholderToken:
			state = "placeholder"
		case v != "":
			state = "set (environment)"
		case fromFile[key] != "":
			state = "set (config file)"
		}
		fmt.Fprintf(stdout, "%s: %s\n", key, state)
	}
	fmt.Fprintln(stdout)

	athlete, err := deps.Client.GetAuthenticatedAthlete(ctx)
	if err != nil {
		fmt.Fprintf(stdout, "❌ GET /athlete: %s\n", err)
		return errors.New("credentials do not work")
	}
	fmt.Fprintf(stdout, "✅ GET /athlete: connected as %s (ID: %d), Strava Summit: %s\n",
		athlete.Name(), athlete.ID, yesNo(athlete.Summit))

	activities, err := deps.Client.GetRecentActivities(ctx, 5)
	if err != nil {
		fmt.Fprintf(stdout, "❌ GET /athlete/activities: %s\n", err)
		return errors.New("credentials do not work")
	}
	fmt.Fprintf(stdout, "✅ GET /athlete/activities: %d recent activities", len(activities))
	if len(activities) > 0 {
		fmt.Fprintf(stdout, ", most recent: %q", activities[0].Name)
	}
	fmt.Fprintln(stdout)
	return nil
}

func fileState(path string) string {
	if _, err := os.Stat(path); err == nil {
		return "found"
	}
	return "not found"
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// setupAuth obtains tokens without the local callback server: the user
// authorizes in any browser, copies the code from the address bar and pastes
// it here. The Strava application must use "localhost" as its callback domain.
func setupAuth(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) error {
	logger := newLogger(stderr)
	deps, err := prepare(logger)
	if err != nil {
		return err
	}
	// A closed stdin (no terminal, or a user pressing Ctrl-D) ends the
	// interview; the error names the command so the cause is obvious.
	in := bufio.NewScanner(stdin)
	ask := func(prompt string) (string, error) {
		fmt.Fprint(stdout, prompt)
		if !in.Scan() {
			if err := in.Err(); err != nil {
				return "", fmt.Errorf("reading setup-auth input: %w", err)
			}
			return "", errors.New("setup-auth needs an interactive terminal: its input was closed before all answers were given")
		}
		return strings.TrimSpace(in.Text()), nil
	}

	fmt.Fprintln(stdout, "--- Strava API Token Setup ---")
	cfg := deps.Store.Load()
	clientID := cfg.ClientID
	if clientID == "" {
		clientID, err = ask("Enter your Strava Application Client ID: ")
		if err != nil {
			return err
		}
	} else {
		fmt.Fprintf(stdout, "ℹ️ Using Client ID from the environment or config: %s\n", clientID)
	}
	if clientID == "" {
		return errors.New("Client ID is required")
	}
	clientSecret := cfg.ClientSecret
	if clientSecret == "" {
		clientSecret, err = ask("Enter your Strava Application Client Secret: ")
		if err != nil {
			return err
		}
	} else {
		fmt.Fprintln(stdout, "ℹ️ Using Client Secret from the environment or config.")
	}
	if clientSecret == "" {
		return errors.New("Client Secret is required")
	}

	const redirectURI = "http://localhost" // must match the application's callback domain
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("response_type", "code")
	q.Set("redirect_uri", redirectURI)
	q.Set("approval_prompt", "force")
	q.Set("scope", auth.Scopes)
	authURL := strava.AuthorizeURL + "?" + q.Encode()

	fmt.Fprintln(stdout, "\nStep 1: Authorize Application")
	fmt.Fprintln(stdout, "Please visit the following URL in your browser:")
	fmt.Fprintf(stdout, "\n%s\n\n", authURL)
	fmt.Fprintf(stdout, "After authorizing, Strava will redirect you to %s.\n", redirectURI)
	fmt.Fprintln(stdout, "The page may not load; copy the 'code' value from the browser's address bar")
	fmt.Fprintln(stdout, "(e.g. http://localhost/?state=&code=THIS_PART&scope=...).")
	code, err := ask("\nPaste the authorization code here: ")
	if err != nil {
		return err
	}
	if code == "" {
		return errors.New("authorization code is required")
	}

	fmt.Fprintln(stdout, "\nStep 2: Exchanging code for tokens...")
	tok, err := deps.Client.ExchangeAuthorizationCode(ctx, clientID, clientSecret, code)
	if err != nil {
		return fmt.Errorf("exchanging code for tokens: %w", err)
	}
	if tok.AccessToken == "" || tok.RefreshToken == "" {
		return errors.New("Strava did not return tokens")
	}
	fmt.Fprintln(stdout, "\n✅ Successfully obtained tokens!")
	fmt.Fprintf(stdout, "Access Token expires at: %s\n", time.Unix(tok.ExpiresAt, 0))

	answer, err := ask(fmt.Sprintf("\nSave them to %s (and use them for this machine)? [yes/no]: ", deps.Store.Path()))
	if err != nil {
		return err
	}
	switch strings.ToLower(answer) {
	case "", "y", "yes":
		if err := deps.Store.SaveClientCredentials(clientID, clientSecret); err != nil {
			return err
		}
		if err := deps.Store.UpdateTokens(tok.AccessToken, tok.RefreshToken, tok.ExpiresAt); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "✅ Tokens saved to %s\n", deps.Store.Path())
	default:
		fmt.Fprintln(stdout, "\nTokens not saved. Store them securely yourself:")
		fmt.Fprintf(stdout, "STRAVA_CLIENT_ID=%s\nSTRAVA_CLIENT_SECRET=%s\nSTRAVA_ACCESS_TOKEN=%s\nSTRAVA_REFRESH_TOKEN=%s\n",
			clientID, clientSecret, tok.AccessToken, tok.RefreshToken)
	}
	return nil
}
