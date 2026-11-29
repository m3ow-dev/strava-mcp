package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDotEnv(t *testing.T) {
	in := `
# comment
STRAVA_CLIENT_ID=12345
  export STRAVA_CLIENT_SECRET="s3cr3t # not a comment"
SINGLE='literal \n value'
EMPTY=
ROUTE_EXPORT_PATH=./exports   # trailing comment
PLAIN=value with spaces
ESCAPED="line1\nline2 \"quoted\""
`
	vars, err := parseDotEnv(strings.NewReader(in))
	if err != nil {
		t.Fatalf("parseDotEnv: %v", err)
	}
	want := map[string]string{
		"STRAVA_CLIENT_ID":     "12345",
		"STRAVA_CLIENT_SECRET": "s3cr3t # not a comment",
		"SINGLE":               `literal \n value`,
		"EMPTY":                "",
		"ROUTE_EXPORT_PATH":    "./exports",
		"PLAIN":                "value with spaces",
		"ESCAPED":              "line1\nline2 \"quoted\"",
	}
	for k, w := range want {
		if vars[k] != w {
			t.Errorf("%s = %q, want %q", k, vars[k], w)
		}
	}
	if len(vars) != len(want) {
		t.Errorf("parsed %d variables, want %d: %v", len(vars), len(want), vars)
	}
	if _, err := parseDotEnv(strings.NewReader("NO_EQUALS_SIGN\n")); err == nil {
		t.Errorf("a line without '=' should be rejected")
	}
}

func TestLoadDotEnv(t *testing.T) {
	n, err := LoadDotEnv(filepath.Join(t.TempDir(), "missing.env"))
	if err != nil || n != 0 {
		t.Fatalf("missing file: got (%d, %v), want (0, nil)", n, err)
	}

	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("STRAVA_TEST_DOTENV_A=from-file\nSTRAVA_TEST_DOTENV_B=from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STRAVA_TEST_DOTENV_A", "from-environment")
	n, err = LoadDotEnv(path)
	if err != nil {
		t.Fatalf("LoadDotEnv: %v", err)
	}
	if n != 1 {
		t.Errorf("set %d variables, want 1 (the pre-set one must be kept)", n)
	}
	if got := os.Getenv("STRAVA_TEST_DOTENV_A"); got != "from-environment" {
		t.Errorf("existing variable was overridden: %q", got)
	}
	if got := os.Getenv("STRAVA_TEST_DOTENV_B"); got != "from-file" {
		t.Errorf("file variable not loaded: %q", got)
	}
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	for _, k := range []string{EnvClientID, EnvClientSecret, EnvAccessToken, EnvRefreshToken} {
		t.Setenv(k, "") // ensures restored after the test
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	return NewStore(filepath.Join(t.TempDir(), "strava-mcp", "config.json"))
}

func TestStoreSaveAndLoad(t *testing.T) {
	s := newTestStore(t)
	if cfg := s.Load(); cfg != (Config{}) {
		t.Fatalf("empty store loaded %#v", cfg)
	}

	if err := s.SaveClientCredentials("client-id", "client-secret"); err != nil {
		t.Fatalf("SaveClientCredentials: %v", err)
	}
	if err := s.UpdateTokens("access-1", "refresh-1", 1900000000); err != nil {
		t.Fatalf("UpdateTokens: %v", err)
	}

	cfg := s.Load()
	want := Config{ClientID: "client-id", ClientSecret: "client-secret", AccessToken: "access-1", RefreshToken: "refresh-1", ExpiresAt: 1900000000}
	if cfg != want {
		t.Errorf("Load() = %#v, want %#v", cfg, want)
	}

	// UpdateTokens also feeds the running process, like assigning to process.env.
	if os.Getenv(EnvAccessToken) != "access-1" || os.Getenv(EnvRefreshToken) != "refresh-1" {
		t.Errorf("UpdateTokens did not export the tokens to the environment")
	}
	if s.AccessToken() != "access-1" {
		t.Errorf("AccessToken() = %q", s.AccessToken())
	}

	// The file layout is shared with the TypeScript server.
	data, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := "{\n  \"clientId\": \"client-id\",\n  \"clientSecret\": \"client-secret\",\n  \"accessToken\": \"access-1\",\n  \"refreshToken\": \"refresh-1\",\n  \"expiresAt\": 1900000000\n}"
	if string(data) != wantJSON {
		t.Errorf("config file =\n%s\nwant\n%s", data, wantJSON)
	}
	info, err := os.Stat(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("config file mode = %o, want 600 (it holds secrets)", perm)
	}

	// Tokens keep flowing through the environment even if the file goes away.
	if err := s.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if s.AccessToken() != "access-1" {
		t.Errorf("AccessToken() after Clear = %q, want the environment value", s.AccessToken())
	}
	ClearSessionTokens()
	if s.AccessToken() != "" {
		t.Errorf("AccessToken() after ClearSessionTokens = %q", s.AccessToken())
	}
}

func TestEnvironmentOverridesFile(t *testing.T) {
	s := newTestStore(t)
	if err := s.Save(Config{ClientID: "file-id", AccessToken: "file-access", RefreshToken: "file-refresh"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvAccessToken, "env-access")

	cfg := s.Load()
	if cfg.AccessToken != "env-access" {
		t.Errorf("environment should win: AccessToken = %q", cfg.AccessToken)
	}
	if cfg.ClientID != "file-id" || cfg.RefreshToken != "file-refresh" {
		t.Errorf("file values should fill the gaps: %#v", cfg)
	}
}

func TestSaveMergesWithExistingFile(t *testing.T) {
	s := newTestStore(t)
	if err := s.Save(Config{ClientID: "id", ClientSecret: "secret", ExpiresAt: 5}); err != nil {
		t.Fatal(err)
	}
	// Empty fields must not wipe what is already stored.
	if err := s.Save(Config{AccessToken: "access"}); err != nil {
		t.Fatal(err)
	}
	var onDisk map[string]any
	data, _ := os.ReadFile(s.Path())
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatalf("config file is not JSON: %v", err)
	}
	for _, k := range []string{"clientId", "clientSecret", "accessToken", "expiresAt"} {
		if _, ok := onDisk[k]; !ok {
			t.Errorf("key %q was dropped by the merge: %s", k, data)
		}
	}
}

func TestClearClientCredentialsKeepsTokens(t *testing.T) {
	s := newTestStore(t)
	if err := s.Save(Config{ClientID: "id", ClientSecret: "secret", AccessToken: "a", RefreshToken: "r"}); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearClientCredentials(); err != nil {
		t.Fatalf("ClearClientCredentials: %v", err)
	}
	cfg := s.Load()
	if cfg.HasClientCredentials() {
		t.Errorf("credentials should be gone: %#v", cfg)
	}
	if !cfg.HasValidTokens() {
		t.Errorf("tokens should be kept: %#v", cfg)
	}
}

func TestUnreadableFileYieldsEmptyConfig(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(filepath.Join(dir, "config.json"))
	if err := os.WriteFile(s.Path(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg := s.Load(); cfg != (Config{}) {
		t.Errorf("corrupt file loaded %#v", cfg)
	}
	if err := s.Save(Config{ClientID: "id"}); err != nil {
		t.Errorf("Save over a corrupt file: %v", err)
	}
	if cfg := s.Load(); cfg.ClientID != "id" {
		t.Errorf("Save should replace a corrupt file, got %#v", cfg)
	}
}

func TestClearMissingFile(t *testing.T) {
	s := newTestStore(t)
	for i := 0; i < 2; i++ {
		if err := s.Clear(); err != nil {
			t.Fatalf("Clear #%d: %v", i+1, err)
		}
	}
}

func TestHasCredentialsHelpers(t *testing.T) {
	cases := []struct {
		cfg            Config
		client, tokens bool
	}{
		{Config{}, false, false},
		{Config{ClientID: "id"}, false, false},
		{Config{ClientID: "id", ClientSecret: "s"}, true, false},
		{Config{AccessToken: "a"}, false, false},
		{Config{AccessToken: "a", RefreshToken: "r"}, false, true},
	}
	for _, c := range cases {
		if c.cfg.HasClientCredentials() != c.client || c.cfg.HasValidTokens() != c.tokens {
			t.Errorf("%#v: got (client=%v, tokens=%v), want (%v, %v)", c.cfg, c.cfg.HasClientCredentials(), c.cfg.HasValidTokens(), c.client, c.tokens)
		}
	}
}
