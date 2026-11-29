package tools

import (
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/m3ow-dev/strava-mcp/internal/auth"
	"github.com/m3ow-dev/strava-mcp/internal/config"
	"github.com/m3ow-dev/strava-mcp/internal/strava"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

// clearCredentials removes every credential from the environment, so the
// tools see a machine that was never connected.
func clearCredentials(t *testing.T) {
	for _, key := range []string{config.EnvClientID, config.EnvClientSecret, config.EnvAccessToken, config.EnvRefreshToken} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCheckStravaConnection(t *testing.T) {
	env := newTestEnv(t)
	clearCredentials(t)

	res := env.call("check-strava-connection", map[string]any{})
	if !res.isError || !strings.HasPrefix(res.text(t), "❌ Not connected to Strava.") {
		t.Errorf("not connected = %q", res.texts)
	}

	if err := env.store.SaveClientCredentials("id", "secret"); err != nil {
		t.Fatal(err)
	}
	res = env.call("check-strava-connection", map[string]any{})
	if res.isError || !strings.HasPrefix(res.text(t), "⚠️ Strava credentials found but not fully authenticated.") {
		t.Errorf("no tokens = %q", res.texts)
	}

	t.Setenv(config.EnvAccessToken, testToken)
	t.Setenv(config.EnvRefreshToken, "refresh")
	env.serveAthlete(athleteJSON)
	want := "✅ Connected to Strava as Test User\n\n📍 Boulder, USA\n🏅 Free account\n\nConfig stored at: " + env.store.Path()
	if res = env.call("check-strava-connection", map[string]any{}); res.isError || res.text(t) != want {
		t.Errorf("connected =\n%s\nwant\n%s", res.texts, want)
	}

	env.serve(map[string]http.HandlerFunc{
		"GET /athlete": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"message": "Authorization Error"})
		},
	})
	res = env.call("check-strava-connection", map[string]any{})
	if res.isError || !strings.HasPrefix(res.text(t), "⚠️ Connection may have expired.") {
		t.Errorf("expired = %q", res.texts)
	}
}

func TestConnectStravaAlreadyConnected(t *testing.T) {
	env := newTestEnv(t)
	env.serveAthlete(athleteJSON)
	res := env.call("connect-strava", map[string]any{})
	want := "✅ Already connected to Strava as Test User.\n\nYou can ask me about your activities, stats, routes, and more!\n\nIf you want to connect a different account, use the force option."
	if res.isError || res.text(t) != want {
		t.Errorf("already connected =\n%s\nwant\n%s", res.texts, want)
	}
}

func TestDisconnectStrava(t *testing.T) {
	env := newTestEnv(t)
	if err := env.store.Save(config.Config{ClientID: "id", ClientSecret: "secret", AccessToken: "a", RefreshToken: "r"}); err != nil {
		t.Fatal(err)
	}
	res := env.call("disconnect-strava", map[string]any{})
	if res.isError || !strings.HasPrefix(res.text(t), "✅ Disconnected from Strava. Your credentials have been removed.") {
		t.Errorf("disconnect = %q", res.texts)
	}
	// The config file is gone and the session tokens with it. (Application
	// credentials that live in the environment stay, as before.)
	if _, err := os.Stat(env.store.Path()); !os.IsNotExist(err) {
		t.Errorf("config file should be removed, stat err = %v", err)
	}
	if os.Getenv(config.EnvAccessToken) != "" || os.Getenv(config.EnvRefreshToken) != "" {
		t.Errorf("session tokens not cleared")
	}
}

func TestConnectStravaHeadlessReturnsURL(t *testing.T) {
	env := newTestEnv(t)
	clearCredentials(t)
	port := freePort(t)
	t.Setenv(auth.EnvPort, strconv.Itoa(port))
	env.deps.Auth.SetOpener(func(string) (bool, error) { return false, nil })

	res := env.call("connect-strava", map[string]any{})
	out := res.text(t)
	containsAll(t, out, "none could be opened automatically", "http://localhost:"+strconv.Itoa(port)+"/setup", "ask me to check the connection")
	if res.isError {
		t.Errorf("a headless attempt is guidance, not an error")
	}
	// The flow keeps waiting for the user; the pending hint points at it.
	res = env.call("check-strava-connection", map[string]any{})
	containsAll(t, res.text(t), "Not connected", "A connection attempt is waiting for you at")
	env.deps.Auth.Cancel()
}

func TestConnectStravaCompletesFlow(t *testing.T) {
	env := newTestEnv(t)
	clearCredentials(t)
	port := freePort(t)
	t.Setenv(auth.EnvPort, strconv.Itoa(port))
	env.deps.Auth.SetOpener(func(string) (bool, error) { return true, nil })
	env.exchange = func() (*strava.TokenResponse, error) {
		return &strava.TokenResponse{
			AccessToken: "new-access", RefreshToken: "new-refresh", ExpiresAt: 1900000000,
			Athlete: &struct {
				FirstName string `json:"firstname"`
				LastName  string `json:"lastname"`
			}{FirstName: "Jane", LastName: "Doe"},
		}, nil
	}

	// Play the browser: once the callback server is up, hit the callback.
	go func() {
		addr := "127.0.0.1:" + strconv.Itoa(port)
		for i := 0; i < 500; i++ {
			if conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
				conn.Close()
				resp, err := http.Get("http://" + addr + "/callback?code=abc&scope=read")
				if err != nil {
					t.Errorf("callback request: %v", err)
					return
				}
				resp.Body.Close()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Errorf("callback server never came up")
	}()

	res := env.call("connect-strava", map[string]any{})
	if res.isError || !strings.HasPrefix(res.text(t), "✅ Welcome, Jane Doe! 🎉\n\nYour Strava account is now connected.") {
		t.Errorf("connect = %q", res.texts)
	}
	cfg := env.store.Load()
	if cfg.AccessToken != "new-access" || cfg.RefreshToken != "new-refresh" {
		t.Errorf("tokens not stored: %#v", cfg)
	}
	if os.Getenv(config.EnvAccessToken) != "new-access" {
		t.Errorf("tokens not exported to the session")
	}
}

func TestConnectStravaFailure(t *testing.T) {
	env := newTestEnv(t)
	clearCredentials(t)
	port := freePort(t)
	t.Setenv(auth.EnvPort, strconv.Itoa(port))
	env.deps.Auth.SetOpener(func(string) (bool, error) { return true, nil })

	go func() {
		addr := "127.0.0.1:" + strconv.Itoa(port)
		for i := 0; i < 500; i++ {
			if conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
				conn.Close()
				resp, _ := http.Get("http://" + addr + "/callback?error=access_denied")
				if resp != nil {
					resp.Body.Close()
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	res := env.call("connect-strava", map[string]any{})
	if !res.isError || !strings.HasPrefix(res.text(t), "❌ Authorization denied: access_denied\n\n") ||
		!strings.Contains(res.text(t), "The Authorization Callback Domain is set to \"localhost\"") {
		t.Errorf("denied = %q", res.texts)
	}
}
