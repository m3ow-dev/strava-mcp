package tools

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/auth"
	"github.com/r-huijts/strava-mcp/internal/config"
	"github.com/r-huijts/strava-mcp/internal/serverinfo"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

// testEnv is an in-process MCP server whose Strava client talks to a fake
// API. Tool calls go through the real SDK pipeline, so argument validation,
// defaults and result encoding are exercised.
type testEnv struct {
	t       *testing.T
	ctx     context.Context
	session *mcp.ClientSession
	store   *config.Store
	deps    *Deps

	api *httptest.Server
	// exchange replaces the OAuth code exchange of the auth flow.
	exchange func() (*strava.TokenResponse, error)

	mu      sync.Mutex
	handler http.Handler
}

const testToken = "test-token"

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	env := &testEnv{t: t, ctx: context.Background()}
	for _, k := range []string{config.EnvClientID, config.EnvClientSecret, config.EnvAccessToken, config.EnvRefreshToken, config.EnvRouteExportPath} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(config.EnvAccessToken, testToken)
	t.Setenv(config.EnvClientID, "client-id")
	t.Setenv(config.EnvClientSecret, "client-secret")
	t.Setenv(config.EnvRefreshToken, "refresh-token")

	env.api = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.mu.Lock()
		h := env.handler
		env.mu.Unlock()
		if h == nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"message": "Record Not Found", "errors": []any{}})
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(env.api.Close)

	env.store = config.NewStore(t.TempDir() + "/strava-mcp/config.json")
	// Record a future expiry for the token: a 401 in a test is then an access
	// restriction to report, never a reason to refresh (which would call the
	// real token endpoint, as the fake API has none).
	if err := env.store.Save(config.Config{ExpiresAt: time.Now().Add(6 * time.Hour).Unix()}); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	client := strava.NewClient(env.store, logger)
	client.BaseURL = env.api.URL
	client.PageDelay = 0
	mgr := auth.NewManager(env.store, func(context.Context, string, string, string) (*strava.TokenResponse, error) {
		if env.exchange != nil {
			return env.exchange()
		}
		t.Fatalf("the auth flow must not run in this test")
		return nil, nil
	}, logger)
	mgr.SetOpener(func(string) (bool, error) { return true, nil })
	env.deps = &Deps{
		Client:   client,
		Store:    env.store,
		Auth:     mgr,
		Logger:   logger,
		Info:     serverinfo.Get(),
		Location: time.UTC, // dates in tool output are rendered in UTC, so expectations hold everywhere
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	RegisterAll(server, env.deps)
	ct, st := mcp.NewInMemoryTransports()
	go func() { _ = server.Run(context.Background(), st) }()
	clientSession, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatalf("connecting to the test server: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	env.session = clientSession
	return env
}

// serve installs a handler for the fake Strava API. Paths are relative to the
// API root. Requests must carry the test token.
func (e *testEnv) serve(handlers map[string]http.HandlerFunc) {
	e.mu.Lock()
	defer e.mu.Unlock()
	mux := http.NewServeMux()
	for pattern, h := range handlers {
		mux.HandleFunc(pattern, h)
	}
	e.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"message": "Authorization Error"})
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// call invokes a tool and returns its text blocks.
func (e *testEnv) call(name string, args map[string]any) callResult {
	e.t.Helper()
	res, err := e.session.CallTool(e.ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		e.t.Fatalf("calling %s: %v", name, err)
	}
	var out callResult
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			out.texts = append(out.texts, tc.Text)
		}
	}
	out.isError = res.IsError
	return out
}

type callResult struct {
	texts   []string
	isError bool
}

// text is the first (and usually only) text block.
func (r callResult) text(t *testing.T) string {
	t.Helper()
	if len(r.texts) != 1 {
		t.Fatalf("got %d text blocks, want 1: %q", len(r.texts), r.texts)
	}
	return r.texts[0]
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONString(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

// decodeJSON parses a tool's text as JSON, failing the test otherwise.
func decodeJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("result is not JSON: %v\n%s", err, s)
	}
	return v
}

// mockStream builds a stream of the given type and values.
func mockStream(streamType string, data []any) strava.Stream {
	return strava.Stream{Type: streamType, Data: data, SeriesType: "time", OriginalSize: len(data), Resolution: "medium"}
}

// rangeFloats returns 0, 1, ..., n-1 as float64 values.
func rangeFloats(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = float64(i)
	}
	return out
}

// streamPayload encodes streams as the Strava API would.
func streamPayload(streams []strava.Stream) string {
	b, _ := json.Marshal(streams)
	return string(b)
}

func containsAll(t *testing.T, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Errorf("output lacks %q:\n%s", sub, s)
		}
	}
}

func lacksAll(t *testing.T, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			t.Errorf("output unexpectedly contains %q:\n%s", sub, s)
		}
	}
}
