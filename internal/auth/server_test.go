package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/r-huijts/strava-mcp/internal/config"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

func TestPagesEscapeInterpolatedValues(t *testing.T) {
	if got := setupPage(""); !strings.Contains(got, `<title>Connect Strava - Setup</title>`) ||
		strings.Contains(got, `<div class="error-message">`) || !strings.Contains(got, `action="/setup"`) {
		t.Errorf("setupPage without error is malformed:\n%s", got)
	}
	if got := setupPage("<b>&'\""); !strings.Contains(got, `<div class="error-message">&lt;b&gt;&amp;&#039;&quot;</div>`) {
		t.Errorf("setupPage error is not escaped: %s", got)
	}
	if got := successPage("Jane <Doe>"); !strings.Contains(got, "<h1>Welcome, Jane &lt;Doe&gt;!</h1>") ||
		!strings.Contains(got, "setTimeout") {
		t.Errorf("successPage greeting is wrong: %s", got)
	}
	if got := successPage(""); !strings.Contains(got, "<h1>Authentication successful!</h1>") {
		t.Errorf("successPage without a name should use the generic greeting")
	}
	if got := errorPage("Boom", "x < y"); !strings.Contains(got, `<div class="error-message">Boom</div>`) ||
		!strings.Contains(got, `<p class="help-text">x &lt; y</p>`) || !strings.Contains(got, "/setup?reset=true") {
		t.Errorf("errorPage is malformed: %s", got)
	}
	if got := errorPage("Boom", ""); strings.Contains(got, "help-text\">") {
		t.Errorf("errorPage without details should not render a details block")
	}
	if got := credentialsExistPage("12<34"); !strings.Contains(got, "Client ID: 12&lt;34") || !strings.Contains(got, "'/auth'") {
		t.Errorf("credentialsExistPage is malformed: %s", got)
	}
}

func TestURLs(t *testing.T) {
	t.Setenv(EnvPort, "")
	if Port() != DefaultPort || ListenAddr() != "127.0.0.1:8111" || AuthURL() != "http://localhost:8111/setup" ||
		RedirectURI() != "http://localhost:8111/callback" {
		t.Errorf("default URLs: port=%d addr=%s auth=%s redirect=%s", Port(), ListenAddr(), AuthURL(), RedirectURI())
	}
	t.Setenv(EnvPort, "9999")
	if AuthURL() != "http://localhost:9999/setup" {
		t.Errorf("STRAVA_AUTH_PORT not honoured: %s", AuthURL())
	}
	t.Setenv(EnvPort, "not-a-port")
	if Port() != DefaultPort {
		t.Errorf("an invalid port should fall back to the default, got %d", Port())
	}

	raw := AuthorizeURL("my id")
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "www.strava.com" || u.Path != "/oauth/authorize" {
		t.Errorf("authorize URL = %s", raw)
	}
	q := u.Query()
	if q.Get("client_id") != "my id" || q.Get("response_type") != "code" || q.Get("approval_prompt") != "force" ||
		q.Get("scope") != Scopes || q.Get("redirect_uri") == "" {
		t.Errorf("authorize query = %v", q)
	}
}

func TestLaunchHeuristic(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on unix utilities")
	}
	// Exits cleanly right away: a handler that handed the URL over.
	if ok, err := launch(exec.Command("true"), time.Second); !ok || err != nil {
		t.Errorf("clean exit: ok=%v err=%v", ok, err)
	}
	// Fails right away: xdg-open without a display.
	if ok, err := launch(exec.Command("false"), time.Second); ok || err == nil {
		t.Errorf("failing exit: ok=%v err=%v", ok, err)
	}
	// Keeps running: the handler became the browser.
	if ok, err := launch(exec.Command("sleep", "5"), 100*time.Millisecond); !ok || err != nil {
		t.Errorf("still running: ok=%v err=%v", ok, err)
	}
	// Missing handler.
	if ok, err := launch(exec.Command("definitely-not-a-real-browser-xyz"), time.Second); ok || err == nil {
		t.Errorf("missing command: ok=%v err=%v", ok, err)
	}
}

// newTestManager returns a manager on a free port with a scripted exchange.
func newTestManager(t *testing.T, exchange ExchangeFunc) (*Manager, *config.Store, *int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	t.Setenv(EnvPort, strconv.Itoa(port))
	for _, k := range []string{config.EnvClientID, config.EnvClientSecret, config.EnvAccessToken, config.EnvRefreshToken} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	store := config.NewStore(t.TempDir() + "/config.json")
	m := NewManager(store, exchange, slog.New(slog.NewTextHandler(io.Discard, nil)))
	opened := 0
	m.SetOpener(func(string) (bool, error) { opened++; return true, nil })
	return m, store, &opened
}

func TestHandlerPages(t *testing.T) {
	m, store, _ := newTestManager(t, func(context.Context, string, string, string) (*strava.TokenResponse, error) {
		t.Fatalf("exchange must not be called")
		return nil, nil
	})
	h := &handler{store: store, logger: m.logger, exchange: m.exchange}

	get := func(target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		return rec
	}

	// No credentials yet: the form.
	if rec := get("/setup"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `name="clientId"`) {
		t.Errorf("GET /setup = %d", rec.Code)
	}
	// Credentials present: the intermediate page.
	if err := store.SaveClientCredentials("cid", "secret"); err != nil {
		t.Fatal(err)
	}
	if rec := get("/setup"); !strings.Contains(rec.Body.String(), "Client ID: cid") {
		t.Errorf("GET /setup with credentials should offer to continue")
	}
	if rec := get("/setup?reset=true"); !strings.Contains(rec.Body.String(), `name="clientId"`) {
		t.Errorf("GET /setup?reset=true should show the form again")
	}
	if store.Load().HasClientCredentials() {
		t.Errorf("reset should clear the credentials")
	}

	// POST without values re-renders the form with an error.
	postForm := func(form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/setup", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := postForm(url.Values{}); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Please enter both Client ID and Client Secret.") {
		t.Errorf("POST /setup (empty) = %d %s", rec.Code, rec.Body.String())
	}

	// POST with credentials stores them (trimmed) and redirects to Strava.
	rec := postForm(url.Values{"clientId": {" 12345 "}, "clientSecret": {" s "}})
	if rec.Code != 302 || !strings.HasPrefix(rec.Header().Get("Location"), "https://www.strava.com/oauth/authorize?") {
		t.Fatalf("POST /setup = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if cfg := store.Load(); cfg.ClientID != "12345" || cfg.ClientSecret != "s" {
		t.Errorf("credentials not trimmed/stored: %#v", cfg)
	}

	// /auth redirects to Strava with the saved client id.
	if rec := get("/auth"); rec.Code != 302 || !strings.Contains(rec.Header().Get("Location"), "client_id=12345") {
		t.Errorf("GET /auth = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	// Root and unknown paths.
	if rec := get("/"); rec.Code != 302 || rec.Header().Get("Location") != "/setup" {
		t.Errorf("GET / = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if rec := get("/nope"); rec.Code != 404 {
		t.Errorf("GET /nope = %d", rec.Code)
	}
}

func TestCallbackOutcomes(t *testing.T) {
	type outcome struct {
		Result
		finished bool
	}
	run := func(t *testing.T, target string, exchange ExchangeFunc, withCreds bool) outcome {
		t.Helper()
		m, store, _ := newTestManager(t, exchange)
		if withCreds {
			if err := store.SaveClientCredentials("cid", "secret"); err != nil {
				t.Fatal(err)
			}
		}
		var out outcome
		h := &handler{store: store, logger: m.logger, exchange: m.exchange,
			finish: func(r Result) { out.Result, out.finished = r, true }}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != 200 {
			t.Fatalf("%s = %d", target, rec.Code)
		}
		return out
	}

	// Denied: the flow ends in failure and the page explains why.
	out := run(t, "/callback?error=access_denied", nil, true)
	if !out.finished || out.Success || out.Message != "Authorization denied: access_denied" {
		t.Errorf("denied: %+v", out)
	}

	// No code.
	out = run(t, "/callback?state=&scope=read", nil, false)
	if !out.finished || out.Success || out.Message != "No authorization code received from Strava." {
		t.Errorf("no code: %+v", out)
	}

	// Exchange fails: credentials are cleared so the user can re-enter them.
	fail := func(context.Context, string, string, string) (*strava.TokenResponse, error) {
		return nil, errors.New("Bad Request")
	}
	m, store, _ := newTestManager(t, fail)
	_ = m
	if err := store.SaveClientCredentials("cid", "secret"); err != nil {
		t.Fatal(err)
	}
	var got Result
	h := &handler{store: store, logger: m.logger, exchange: fail, finish: func(r Result) { got = r }}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/callback?code=abc", nil))
	if !strings.Contains(rec.Body.String(), "Failed to exchange authorization code") ||
		got.Message != "Failed to complete authentication: Bad Request" || got.Success {
		t.Errorf("exchange failure: body=%q result=%+v", rec.Body.String(), got)
	}
	if store.Load().HasClientCredentials() {
		t.Errorf("credentials should be cleared after a failed exchange")
	}

	// Success.
	ok := func(_ context.Context, id, secret, code string) (*strava.TokenResponse, error) {
		if id != "cid" || secret != "secret" || code != "abc" {
			t.Errorf("exchange called with %q %q %q", id, secret, code)
		}
		return &strava.TokenResponse{AccessToken: "at", RefreshToken: "rt", ExpiresAt: 1900000000,
			Athlete: &struct {
				FirstName string `json:"firstname"`
				LastName  string `json:"lastname"`
			}{FirstName: "Jane", LastName: "Doe"}}, nil
	}
	m, store, _ = newTestManager(t, ok)
	if err := store.SaveClientCredentials("cid", "secret"); err != nil {
		t.Fatal(err)
	}
	got = Result{}
	h = &handler{store: store, logger: m.logger, exchange: ok, finish: func(r Result) { got = r }}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/callback?code=abc&scope=read", nil))
	if !strings.Contains(rec.Body.String(), "Welcome, Jane Doe!") {
		t.Errorf("success page = %s", rec.Body.String())
	}
	if !got.Success || got.AthleteName != "Jane Doe" || got.Message != "Successfully connected to Strava!" {
		t.Errorf("success result = %+v", got)
	}
	cfg := store.Load()
	if cfg.AccessToken != "at" || cfg.RefreshToken != "rt" || cfg.ExpiresAt != 1900000000 || !cfg.HasClientCredentials() {
		t.Errorf("tokens not stored: %#v", cfg)
	}
	if os.Getenv(config.EnvAccessToken) != "at" {
		t.Errorf("tokens not exported to the environment")
	}
}

func TestFlowSuccessAndJoining(t *testing.T) {
	exchange := func(context.Context, string, string, string) (*strava.TokenResponse, error) {
		return &strava.TokenResponse{AccessToken: "at", RefreshToken: "rt"}, nil
	}
	m, _, opened := newTestManager(t, exchange)
	flow, err := m.Start()
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !flow.Pending() || !flow.BrowserOpened || flow.URL != AuthURL() || *opened != 1 {
		t.Errorf("flow = %+v, opened=%d", flow, *opened)
	}
	if m.Current() != flow {
		t.Errorf("Current() should report the pending flow")
	}

	// A second Start joins the running flow instead of failing on the port.
	again, err := m.Start()
	if err != nil || again != flow {
		t.Fatalf("second Start = %v, %v (want the same flow)", again, err)
	}
	if *opened != 2 {
		t.Errorf("joining should retry opening the browser, opened=%d", *opened)
	}

	// A different manager on the same port is told the port is busy.
	other := NewManager(config.NewStore(t.TempDir()+"/config.json"), exchange, m.logger)
	other.SetOpener(func(string) (bool, error) { return true, nil })
	if _, err := other.Start(); !errors.Is(err, ErrPortInUse) || !strings.Contains(err.Error(), "already in use") {
		t.Errorf("Start on a busy port = %v", err)
	}

	resp, err := http.Get("http://" + ListenAddr() + "/callback?code=xyz")
	if err != nil {
		t.Fatalf("callback: %v", err)
	}
	resp.Body.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, ok := flow.Wait(ctx)
	if !ok || !res.Success || res.AthleteName != "" {
		t.Fatalf("Wait = %+v, %v", res, ok)
	}
	if flow.Pending() || m.Current() != nil {
		t.Errorf("finished flow should no longer be pending")
	}
	// Once the server has shut down the port is released, so a new flow can start.
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.current == nil
	})
	if _, err := m.Start(); err != nil {
		t.Fatalf("Start after completion: %v", err)
	}
	m.Cancel()
}

// waitFor polls cond for up to a few seconds.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFlowTimeoutAndCancel(t *testing.T) {
	m, _, _ := newTestManager(t, nil)
	m.timeout = 50 * time.Millisecond
	flow, err := m.Start()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if res, ok := flow.Wait(ctx); !ok || res.Success || res.Message != TimeoutMessage {
		t.Errorf("timeout: %+v %v", res, ok)
	}

	m, _, _ = newTestManager(t, nil)
	flow, err = m.Start()
	if err != nil {
		t.Fatal(err)
	}
	m.Cancel()
	if res, ok := flow.Wait(ctx); !ok || res.Message != CancelledMessage {
		t.Errorf("cancel: %+v %v", res, ok)
	}

	// A cancelled caller context makes Wait give up without finishing the flow.
	m, _, _ = newTestManager(t, nil)
	flow, err = m.Start()
	if err != nil {
		t.Fatal(err)
	}
	cctx, ccancel := context.WithCancel(context.Background())
	ccancel()
	if _, ok := flow.Wait(cctx); ok || !flow.Pending() {
		t.Errorf("Wait with a cancelled context should return early and leave the flow pending")
	}
	m.Cancel()
}
