// Package config stores the Strava credentials the server authenticates with.
//
// Credentials are resolved from three sources, highest priority first:
//
//  1. environment variables,
//  2. a .env file in the working directory (loaded into the environment at
//     start-up, without overriding variables that are already set),
//  3. the config file at ~/.config/strava-mcp/config.json, which the
//     connect-strava tool writes.
//
// The file location and JSON layout are shared with the TypeScript server, so
// an existing installation keeps working after switching to this one.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Environment variable names.
const (
	EnvClientID        = "STRAVA_CLIENT_ID"
	EnvClientSecret    = "STRAVA_CLIENT_SECRET"
	EnvAccessToken     = "STRAVA_ACCESS_TOKEN"
	EnvRefreshToken    = "STRAVA_REFRESH_TOKEN"
	EnvRouteExportPath = "ROUTE_EXPORT_PATH"
)

// PlaceholderToken is the value .env.example ships with; it is treated as
// "not configured".
const PlaceholderToken = "YOUR_STRAVA_ACCESS_TOKEN_HERE"

// ConfigDir is the configuration directory under the user's home directory.
const ConfigDir = ".config/strava-mcp"

// ConfigFile is the file name of the JSON config inside ConfigDir.
const ConfigFile = "config.json"

// Config holds the credentials for one Strava application and athlete.
type Config struct {
	ClientID     string `json:"clientId,omitempty"`
	ClientSecret string `json:"clientSecret,omitempty"`
	AccessToken  string `json:"accessToken,omitempty"`
	RefreshToken string `json:"refreshToken,omitempty"`
	ExpiresAt    int64  `json:"expiresAt,omitempty"`
}

// HasClientCredentials reports whether an application is configured.
func (c Config) HasClientCredentials() bool {
	return c.ClientID != "" && c.ClientSecret != ""
}

// HasValidTokens reports whether both an access and a refresh token exist.
func (c Config) HasValidTokens() bool {
	return c.AccessToken != "" && c.RefreshToken != ""
}

// Store reads and writes the config file.
//
// Reads consult the environment first, so a Store is safe to use as soon as
// the environment is populated, even when the file does not exist.
type Store struct {
	mu   sync.Mutex
	path string
}

// DefaultPath returns ~/.config/strava-mcp/config.json.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "strava-mcp", ConfigFile), nil
}

// NewStore returns a Store backed by path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// DefaultStore returns a Store at DefaultPath.
func DefaultStore() (*Store, error) {
	path, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	return NewStore(path), nil
}

// Path returns the config file location.
func (s *Store) Path() string {
	return s.path
}

// Load resolves the current configuration: environment variables win over the
// config file. A missing or unreadable file yields an empty file config, as it
// did in the TypeScript server.
func (s *Store) Load() Config {
	fileCfg := s.readFile()
	applyEnvironment(&fileCfg)
	return fileCfg
}

// applyEnvironment overlays the process environment onto cfg.
func applyEnvironment(cfg *Config) {
	if v := os.Getenv(EnvClientID); v != "" {
		cfg.ClientID = v
	}
	if v := os.Getenv(EnvClientSecret); v != "" {
		cfg.ClientSecret = v
	}
	if v := os.Getenv(EnvAccessToken); v != "" {
		cfg.AccessToken = v
	}
	if v := os.Getenv(EnvRefreshToken); v != "" {
		cfg.RefreshToken = v
	}
}

// AccessToken returns the access token from the environment, falling back to
// the config file, or "" when none is configured.
func (s *Store) AccessToken() string {
	if v := os.Getenv(EnvAccessToken); v != "" {
		return v
	}
	return s.readFile().AccessToken
}

// ExportPath returns the directory route exports are written to, or "".
func (s *Store) ExportPath() string {
	return os.Getenv(EnvRouteExportPath)
}

// Save merges the non-empty fields of cfg into the config file, creating it
// (and its directory) if needed. Fields that are empty in cfg keep the value
// already stored in the file.
func (s *Store) Save(cfg Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	merged := s.readFile()
	if cfg.ClientID != "" {
		merged.ClientID = cfg.ClientID
	}
	if cfg.ClientSecret != "" {
		merged.ClientSecret = cfg.ClientSecret
	}
	if cfg.AccessToken != "" {
		merged.AccessToken = cfg.AccessToken
	}
	if cfg.RefreshToken != "" {
		merged.RefreshToken = cfg.RefreshToken
	}
	if cfg.ExpiresAt != 0 {
		merged.ExpiresAt = cfg.ExpiresAt
	}
	return s.writeFile(merged)
}

// SaveClientCredentials stores the Strava application credentials.
func (s *Store) SaveClientCredentials(clientID, clientSecret string) error {
	return s.Save(Config{ClientID: clientID, ClientSecret: clientSecret})
}

// UpdateTokens stores new tokens for the current session and persists them,
// so that later sessions start with them too.
func (s *Store) UpdateTokens(accessToken, refreshToken string, expiresAt int64) error {
	if err := os.Setenv(EnvAccessToken, accessToken); err != nil {
		return err
	}
	if err := os.Setenv(EnvRefreshToken, refreshToken); err != nil {
		return err
	}
	return s.Save(Config{AccessToken: accessToken, RefreshToken: refreshToken, ExpiresAt: expiresAt})
}

// Clear removes the config file. A missing file is not an error.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// ClearClientCredentials removes the application credentials from the config
// file while preserving any stored tokens.
func (s *Store) ClearClientCredentials() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg := s.readFile()
	cfg.ClientID, cfg.ClientSecret = "", ""
	return s.writeFile(cfg)
}

// ClearSessionTokens forgets the tokens of the current process, without
// touching the config file.
func ClearSessionTokens() {
	_ = os.Unsetenv(EnvAccessToken)
	_ = os.Unsetenv(EnvRefreshToken)
}

// readFile reads and parses the config file. Any problem yields an empty Config.
func (s *Store) readFile() Config {
	var cfg Config
	data, err := os.ReadFile(s.path)
	if err != nil {
		return cfg
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}
	}
	return cfg
}

// writeFile atomically writes cfg with owner-only permissions, since the file
// holds the client secret and the tokens. Callers must hold s.mu.
func (s *Store) writeFile(cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once the rename below succeeded
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}
