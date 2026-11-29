package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newHome gives the command an empty HOME, so it never reads or writes the
// developer's real config, and clears any credentials from the environment.
func newHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, k := range []string{"STRAVA_CLIENT_ID", "STRAVA_CLIENT_SECRET", "STRAVA_ACCESS_TOKEN", "STRAVA_REFRESH_TOKEN", "ROUTE_EXPORT_PATH", "STRAVA_API_URL"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestVersionAndHelp(t *testing.T) {
	newHome(t)
	var out bytes.Buffer
	if err := run(context.Background(), []string{"version"}, strings.NewReader(""), &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "Strava MCP Server ") || !strings.Contains(out.String(), "(github.com/m3ow-dev/strava-mcp)") {
		t.Errorf("version = %q", out.String())
	}
	out.Reset()
	if err := run(context.Background(), []string{"help"}, strings.NewReader(""), &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"strava-mcp version", "strava-mcp check", "strava-mcp setup-auth"} {
		if !strings.Contains(out.String(), cmd) {
			t.Errorf("usage lacks %q", cmd)
		}
	}
	var errOut bytes.Buffer
	if err := run(context.Background(), []string{"bogus"}, strings.NewReader(""), &out, &errOut); err == nil || !strings.Contains(err.Error(), `unknown command "bogus"`) {
		t.Errorf("unknown command: err=%v", err)
	}
}

// fakeAPI answers the two requests `check` makes.
func fakeAPI(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Authorization Error"}`))
			return
		}
		switch r.URL.Path {
		case "/athlete":
			_, _ = w.Write([]byte(`{"id":42,"resource_state":3,"firstname":"Jane","lastname":"Doe","summit":true}`))
		case "/athlete/activities":
			_, _ = w.Write([]byte(`[{"id":7,"name":"Morning Run"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Record Not Found"}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCheckReadsLegacyConfigFile(t *testing.T) {
	home := newHome(t)
	api := fakeAPI(t)
	t.Setenv("STRAVA_API_URL", api.URL)

	// A config file in exactly the layout the TypeScript server wrote, via
	// its connect-strava tool or setup script: the migration path.
	cfgDir := filepath.Join(home, ".config", "strava-mcp")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := `{
  "clientId": "12345",
  "clientSecret": "secret-from-old-server",
  "accessToken": "good-token",
  "refreshToken": "refresh-from-old-server",
  "expiresAt": 1900000000
}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	if err := run(context.Background(), []string{"check"}, strings.NewReader(""), &out, &errOut); err != nil {
		t.Fatalf("check failed: %v\n%s", err, out.String())
	}
	got := out.String()
	for _, want := range []string{
		"Config file: " + filepath.Join(cfgDir, "config.json") + " (found)",
		"STRAVA_CLIENT_ID: set (config file)", "STRAVA_CLIENT_SECRET: set (config file)",
		"STRAVA_ACCESS_TOKEN: set (config file)", "STRAVA_REFRESH_TOKEN: set (config file)",
		"ROUTE_EXPORT_PATH: missing",
		"✅ GET /athlete: connected as Jane Doe (ID: 42), Strava Summit: yes",
		"✅ GET /athlete/activities: 1 recent activities, most recent: \"Morning Run\"",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("check output lacks %q:\n%s", want, got)
		}
	}
	// Secrets never appear in the report.
	if strings.Contains(got, "good-token") || strings.Contains(got, "secret-from-old-server") {
		t.Errorf("check output leaks credentials:\n%s", got)
	}
}

func TestCheckReportsBadCredentials(t *testing.T) {
	newHome(t)
	api := fakeAPI(t)
	t.Setenv("STRAVA_API_URL", api.URL)
	t.Setenv("STRAVA_ACCESS_TOKEN", "bad-token")

	// The environment wins over the file, and the report says so.
	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{"check"}, strings.NewReader(""), &out, &errOut)
	if err == nil {
		t.Fatalf("check should fail with rejected credentials:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "❌ GET /athlete: Strava API Error in getAuthenticatedAthlete (401): Authorization Error") {
		t.Errorf("check output =\n%s", out.String())
	}
	if !strings.Contains(out.String(), "STRAVA_ACCESS_TOKEN: set (environment)") {
		t.Errorf("check output =\n%s", out.String())
	}
}

func fakeOAuth(t *testing.T, want map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		for k, v := range want {
			if body[k] != v {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"message":"Bad Request"}`))
				return
			}
		}
		_, _ = w.Write([]byte(`{"access_token":"at","refresh_token":"rt","expires_at":1900000000,"athlete":{"firstname":"Jane","lastname":"Doe"}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runSetupAuth(t *testing.T, input string) (string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{"setup-auth"}, strings.NewReader(input), &out, &errOut)
	return out.String(), err
}

func TestSetupAuthSavesConfig(t *testing.T) {
	home := newHome(t)
	oauth := fakeOAuth(t, map[string]string{"grant_type": "authorization_code", "code": "the-code", "client_id": "12345", "client_secret": "s3cret"})
	t.Setenv("STRAVA_OAUTH_URL", oauth.URL)

	out, err := runSetupAuth(t, "12345\ns3cret\nthe-code\nyes\n")
	if err != nil {
		t.Fatalf("setup-auth: %v\n%s", err, out)
	}
	if !strings.Contains(out, "https://www.strava.com/oauth/authorize?") || !strings.Contains(out, "client_id=12345") ||
		!strings.Contains(out, "redirect_uri=http%3A%2F%2Flocalhost&") || !strings.Contains(out, "✅ Successfully obtained tokens!") {
		t.Errorf("setup-auth output =\n%s", out)
	}
	cfgPath := filepath.Join(home, ".config", "strava-mcp", "config.json")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("config not written: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["clientId"] != "12345" || cfg["clientSecret"] != "s3cret" || cfg["accessToken"] != "at" || cfg["refreshToken"] != "rt" || cfg["expiresAt"] != float64(1900000000) {
		t.Errorf("config = %s", data)
	}
	if os.Getenv("STRAVA_ACCESS_TOKEN") != "at" {
		t.Errorf("tokens should be live for the process after saving")
	}
}

func TestSetupAuthDeclinedAndNonInteractive(t *testing.T) {
	home := newHome(t)
	oauth := fakeOAuth(t, map[string]string{"code": "c"})
	t.Setenv("STRAVA_OAUTH_URL", oauth.URL)

	// Declining the save prints the tokens for the user to store elsewhere
	// and leaves the config alone.
	out, err := runSetupAuth(t, "12345\ns\nc\nno\n")
	if err != nil {
		t.Fatalf("setup-auth: %v", err)
	}
	if !strings.Contains(out, "STRAVA_ACCESS_TOKEN=at") || !strings.Contains(out, "STRAVA_REFRESH_TOKEN=rt") {
		t.Errorf("declined output =\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "strava-mcp", "config.json")); !os.IsNotExist(err) {
		t.Errorf("config should not have been written")
	}

	// A closed stdin ends the interview with a clear error instead of hanging
	// or silently proceeding.
	if out, err = runSetupAuth(t, ""); err == nil || !strings.Contains(err.Error(), "interactive terminal") {
		t.Errorf("non-interactive: err=%v out=%q", err, out)
	}
	// The same for a Ctrl-D part-way through.
	if out, err = runSetupAuth(t, "12345\n"); err == nil || !strings.Contains(err.Error(), "interactive terminal") {
		t.Errorf("EOF mid-interview: err=%v out=%q", err, out)
	}
}
