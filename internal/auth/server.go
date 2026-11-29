// Package auth implements the browser-based OAuth flow behind the
// connect-strava tool.
//
// A small web server on localhost (port 8111 by default) collects the Strava
// application credentials, redirects the browser to Strava for authorization
// and receives the callback that carries the authorization code. The flow
// finishes when the callback arrives, when it times out, or when it is
// cancelled.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/r-huijts/strava-mcp/internal/config"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

const (
	// DefaultPort is the local port the callback server listens on.
	DefaultPort = 8111
	// EnvPort overrides DefaultPort.
	EnvPort = "STRAVA_AUTH_PORT"
	// Scopes are the OAuth scopes the connection requests.
	Scopes = "profile:read_all,activity:read_all,activity:read,profile:write"
	// FlowTimeout bounds how long a flow waits for the authorization.
	FlowTimeout = 5 * time.Minute
	// TimeoutMessage is the failure reported when a flow times out.
	TimeoutMessage = "Authentication timed out. Please try again."
	// CancelledMessage is the failure reported when a flow is cancelled.
	CancelledMessage = "The connection attempt was cancelled."
)

// Port returns the port of the callback server: STRAVA_AUTH_PORT when it
// holds a valid port number, otherwise DefaultPort.
func Port() int {
	if v, err := strconv.Atoi(os.Getenv(EnvPort)); err == nil && v > 0 && v <= 65535 {
		return v
	}
	return DefaultPort
}

// ListenAddr is the loopback address the callback server binds to.
func ListenAddr() string { return fmt.Sprintf("127.0.0.1:%d", Port()) }

// RedirectURI is the callback URL registered with Strava.
func RedirectURI() string { return fmt.Sprintf("http://localhost:%d/callback", Port()) }

// AuthURL is the local setup page a user starts the flow from.
func AuthURL() string { return fmt.Sprintf("http://localhost:%d/setup", Port()) }

// AuthorizeURL is the Strava page that asks the athlete for consent.
func AuthorizeURL(clientID string) string {
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("response_type", "code")
	q.Set("redirect_uri", RedirectURI())
	q.Set("approval_prompt", "force")
	q.Set("scope", Scopes)
	return strava.AuthorizeURL + "?" + q.Encode()
}

// ExchangeFunc trades an authorization code for tokens.
type ExchangeFunc func(ctx context.Context, clientID, clientSecret, code string) (*strava.TokenResponse, error)

// Result is the outcome of a connection attempt.
type Result struct {
	Success     bool
	Message     string
	AthleteName string
}

// Flow is one running authorization attempt.
type Flow struct {
	// ID identifies the attempt.
	ID string
	// URL is the local page the user completes the flow at.
	URL string
	// Port is the local port the callback server listens on.
	Port int
	// BrowserOpened is false when no browser could be launched, in which
	// case the user has to open URL by hand.
	BrowserOpened bool
	// Deadline is when the attempt times out.
	Deadline time.Time

	startedAt time.Time
	done      chan struct{}
	cancel    context.CancelFunc

	mu     sync.Mutex
	result *Result
}

// Pending reports whether the flow is still waiting for the authorization.
func (f *Flow) Pending() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.result == nil
}

// Result returns the outcome, and whether the flow has finished.
func (f *Flow) Result() (Result, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.result == nil {
		return Result{}, false
	}
	return *f.result, true
}

// TimeLeft is how long the flow still accepts the authorization.
func (f *Flow) TimeLeft() time.Duration {
	if d := time.Until(f.Deadline); d > 0 {
		return d
	}
	return 0
}

// Wait blocks until the flow finishes or ctx is done. It reports false in the
// latter case.
func (f *Flow) Wait(ctx context.Context) (Result, bool) {
	select {
	case <-f.done:
		r, _ := f.Result()
		return r, true
	case <-ctx.Done():
		return Result{}, false
	}
}

func (f *Flow) finish(r Result) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.result != nil {
		return
	}
	f.result = &r
	close(f.done)
}

// Manager runs authorization flows. Only one flow runs at a time; starting a
// new one while another is pending joins it.
type Manager struct {
	store    *config.Store
	logger   *slog.Logger
	exchange ExchangeFunc
	// open launches the user's browser; replaceable in tests.
	open    func(url string) (bool, error)
	timeout time.Duration

	mu      sync.Mutex
	current *Flow
}

// NewManager returns a manager that persists credentials to store and
// exchanges codes through exchange.
func NewManager(store *config.Store, exchange ExchangeFunc, logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		store:    store,
		exchange: exchange,
		logger:   logger,
		open:     OpenBrowser,
		timeout:  FlowTimeout,
	}
}

// SetOpener replaces the function that launches the browser. Tests use it to
// avoid opening real windows.
func (m *Manager) SetOpener(open func(url string) (bool, error)) { m.open = open }

// ErrPortInUse is returned by Start when another process, typically a second
// server instance mid-connection, already listens on the callback port.
var ErrPortInUse = errors.New("port in use")

// Start begins an authorization flow, or joins a pending one. The returned
// flow keeps running on its own, so a flow whose browser could not be opened
// stays available for the user to complete by hand.
func (m *Manager) Start() (*Flow, error) {
	m.mu.Lock()
	if m.current != nil && m.current.Pending() {
		flow := m.current
		m.mu.Unlock()
		// Joining a flow the user is retrying: give the browser another chance.
		if opened, err := m.open(flow.URL); err != nil {
			m.logger.Warn("could not open browser", "error", err)
		} else if opened {
			flow.BrowserOpened = true
		}
		return flow, nil
	}
	m.mu.Unlock()

	ln, err := net.Listen("tcp", ListenAddr())
	if err != nil {
		if errors.Is(err, syscall.EADDRINUSE) || strings.Contains(err.Error(), "address already in use") {
			return nil, fmt.Errorf("%w: Port %d is already in use. Please close any other applications using this port and try again.", ErrPortInUse, Port())
		}
		return nil, fmt.Errorf("Failed to start auth server: %v", err)
	}

	flowCtx, cancel := context.WithTimeout(context.Background(), m.timeout)
	flow := &Flow{
		ID:        newFlowID(),
		URL:       AuthURL(),
		Port:      Port(),
		Deadline:  time.Now().Add(m.timeout),
		startedAt: time.Now(),
		done:      make(chan struct{}),
		cancel:    cancel,
	}
	h := &handler{store: m.store, logger: m.logger, exchange: m.exchange, finish: flow.finish}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}

	m.mu.Lock()
	m.current = flow
	m.mu.Unlock()
	m.logger.Info("auth server listening", "url", flow.URL, "flow", flow.ID)

	go func() {
		_ = srv.Serve(ln) // ErrServerClosed on shutdown
	}()
	go func() {
		select {
		case <-flow.done:
			// Give the browser a moment to render the response before closing.
			time.Sleep(time.Second)
		case <-flowCtx.Done():
			if errors.Is(flowCtx.Err(), context.DeadlineExceeded) {
				flow.finish(Result{Message: TimeoutMessage})
			} else {
				flow.finish(Result{Message: CancelledMessage})
			}
		}
		m.shutdown(srv, flow)
	}()

	opened, err := m.open(flow.URL)
	flow.BrowserOpened = opened
	if err != nil {
		m.logger.Warn("could not open browser", "error", err)
	}
	return flow, nil
}

// shutdown stops the callback server once a flow is over.
func (m *Manager) shutdown(srv *http.Server, flow *Flow) {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)

	m.mu.Lock()
	if m.current == flow {
		m.current = nil
	}
	m.mu.Unlock()
}

// Current returns the flow that is still waiting for the user, or nil. (A
// finished flow keeps its port for a moment while its server shuts down.)
func (m *Manager) Current() *Flow {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current != nil && m.current.Pending() {
		return m.current
	}
	return nil
}

// Cancel aborts a pending flow, for example when the user disconnects.
func (m *Manager) Cancel() {
	m.mu.Lock()
	flow := m.current
	m.mu.Unlock()
	if flow != nil {
		flow.cancel()
	}
}

func newFlowID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b)
}

// handler serves the pages of the OAuth flow.
type handler struct {
	store    *config.Store
	logger   *slog.Logger
	exchange ExchangeFunc
	finish   func(Result)
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path, method := r.URL.Path, r.Method
	switch {
	case path == "/setup" && method == http.MethodGet:
		h.setupForm(w, r)
	case path == "/setup" && method == http.MethodPost:
		h.setupSubmit(w, r)
	case path == "/auth":
		h.authRedirect(w, r)
	case path == "/callback":
		h.callback(w, r)
	case path == "/":
		http.Redirect(w, r, "/setup", http.StatusFound)
	default:
		http.Error(w, "Not Found", http.StatusNotFound)
	}
}

func writeHTML(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func (h *handler) serverError(w http.ResponseWriter, err error) {
	h.logger.Error("auth server error", "error", err)
	writeHTML(w, http.StatusInternalServerError, errorPage("Server error", err.Error()))
}

// setupForm shows the credential form, or the saved-credentials page when an
// application is already configured. ?reset=true forgets the saved one first.
func (h *handler) setupForm(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("reset") == "true" {
		if err := h.store.ClearClientCredentials(); err != nil {
			h.serverError(w, err)
			return
		}
	}
	cfg := h.store.Load()
	if cfg.HasClientCredentials() {
		writeHTML(w, http.StatusOK, credentialsExistPage(cfg.ClientID))
		return
	}
	writeHTML(w, http.StatusOK, setupPage(""))
}

// setupSubmit stores the entered credentials and sends the browser to Strava.
func (h *handler) setupSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.serverError(w, err)
		return
	}
	clientID := strings.TrimSpace(r.PostFormValue("clientId"))
	clientSecret := strings.TrimSpace(r.PostFormValue("clientSecret"))
	if clientID == "" || clientSecret == "" {
		writeHTML(w, http.StatusOK, setupPage("Please enter both Client ID and Client Secret."))
		return
	}
	if err := h.store.SaveClientCredentials(clientID, clientSecret); err != nil {
		h.serverError(w, err)
		return
	}
	http.Redirect(w, r, AuthorizeURL(clientID), http.StatusFound)
}

// authRedirect sends the browser to Strava using the saved credentials.
func (h *handler) authRedirect(w http.ResponseWriter, r *http.Request) {
	cfg := h.store.Load()
	if !cfg.HasClientCredentials() {
		http.Redirect(w, r, "/setup", http.StatusFound)
		return
	}
	http.Redirect(w, r, AuthorizeURL(cfg.ClientID), http.StatusFound)
}

// callback receives the authorization result from Strava.
func (h *handler) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if authErr := q.Get("error"); authErr != "" {
		_ = h.store.ClearClientCredentials()
		writeHTML(w, http.StatusOK, errorPage("Authorization denied", authErr))
		h.finish(Result{Message: "Authorization denied: " + authErr})
		return
	}
	code := q.Get("code")
	if code == "" {
		writeHTML(w, http.StatusOK, errorPage("No authorization code received", ""))
		h.finish(Result{Message: "No authorization code received from Strava."})
		return
	}

	cfg := h.store.Load()
	tok, err := h.exchange(r.Context(), cfg.ClientID, cfg.ClientSecret, code)
	if err != nil {
		_ = h.store.ClearClientCredentials()
		writeHTML(w, http.StatusOK, errorPage("Failed to exchange authorization code", err.Error()))
		h.finish(Result{Message: "Failed to complete authentication: " + err.Error()})
		return
	}
	if err := h.store.UpdateTokens(tok.AccessToken, tok.RefreshToken, tok.ExpiresAt); err != nil {
		// The tokens are live for this session; only persistence failed.
		h.logger.Warn("could not persist tokens", "error", err)
	}
	name := ""
	if tok.Athlete != nil {
		name = strings.TrimSpace(tok.Athlete.FirstName + " " + tok.Athlete.LastName)
	}
	writeHTML(w, http.StatusOK, successPage(name))
	h.finish(Result{Success: true, Message: "Successfully connected to Strava!", AthleteName: name})
}
