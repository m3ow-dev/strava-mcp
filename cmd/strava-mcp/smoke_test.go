package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// buildBinary compiles the server into a temporary directory. The Go build
// cache makes this cheap after the first run.
func buildBinary(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("builds the real binary; skipped with -short")
	}
	bin := filepath.Join(t.TempDir(), "strava-mcp")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Method string `json:"method"`
}

// syncBuffer is a bytes.Buffer that os/exec's copier goroutine and the test
// goroutine may use at the same time.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *syncBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Len()
}

// stdioClient speaks raw JSON-RPC to the server binary over stdin/stdout,
// the way an MCP client such as OpenCode does.
type stdioClient struct {
	t      *testing.T
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	reader *bufio.Reader
	stderr *syncBuffer
	stdout *syncBuffer // every byte the server wrote to stdout
	nextID int
}

// startServer launches the binary with an isolated HOME (so it never touches
// the developer's real config) and the given extra environment.
func startServer(t *testing.T, bin string, env ...string) *stdioClient {
	t.Helper()
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "HOME="+t.TempDir(), "TZ=UTC", "STRAVA_CLIENT_ID=", "STRAVA_CLIENT_SECRET=", "STRAVA_REFRESH_TOKEN=")
	cmd.Env = append(cmd.Env, env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := &syncBuffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	c := &stdioClient{t: t, cmd: cmd, stdin: stdin, stderr: stderr, stdout: &syncBuffer{}}
	// Tee stdout so the test can both read messages and assert that nothing
	// but JSON-RPC was ever written there.
	c.reader = bufio.NewReader(io.TeeReader(stdout, c.stdout))
	t.Cleanup(func() {
		_ = stdin.Close()
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	})
	return c
}

func (c *stdioClient) send(method string, params any, id int) {
	c.t.Helper()
	req := rpcRequest{JSONRPC: "2.0", Method: method, Params: params, ID: id}
	b, err := json.Marshal(req)
	if err != nil {
		c.t.Fatal(err)
	}
	if _, err := c.stdin.Write(append(b, '\n')); err != nil {
		c.t.Fatalf("writing %s: %v", method, err)
	}
}

// call sends a request and waits for the response with the matching id.
func (c *stdioClient) call(method string, params any) rpcResponse {
	c.t.Helper()
	c.nextID++
	c.send(method, params, c.nextID)
	for {
		resp, err := c.read()
		if err != nil {
			c.t.Fatalf("reading response to %s: %v\nstderr:\n%s", method, err, c.stderr.String())
		}
		if resp.ID == c.nextID {
			return resp
		}
	}
}

func (c *stdioClient) read() (rpcResponse, error) {
	var resp rpcResponse
	line, err := c.reader.ReadString('\n')
	if err != nil {
		return resp, err
	}
	if err := json.Unmarshal([]byte(line), &resp); err != nil {
		return resp, fmt.Errorf("non-JSON line on stdout: %q", line)
	}
	return resp, nil
}

func (c *stdioClient) notify(method string) { c.send(method, nil, 0) }

type toolResult struct {
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

func decode[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decoding %s: %v", raw, err)
	}
	return v
}

func handshake(t *testing.T, c *stdioClient) {
	t.Helper()
	c.call("initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "opencode-test", "version": "0.0.0"},
	})
	c.notify("notifications/initialized")
}

// TestStdioSmoke drives the built binary the way an MCP client does, with the
// classic initialize handshake, and checks what OpenCode relies on: a clean
// stdout, the full tool catalog, instructions, and graceful errors.
func TestStdioSmoke(t *testing.T) {
	bin := buildBinary(t)
	c := startServer(t, bin)

	init := c.call("initialize", map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "opencode-test", "version": "0.0.0"},
	})
	type initResult struct {
		Capabilities struct {
			Tools map[string]any `json:"tools"`
		} `json:"capabilities"`
		ServerInfo   struct{ Name, Version string } `json:"serverInfo"`
		Instructions string                         `json:"instructions"`
	}
	ir := decode[initResult](t, init.Result)
	if ir.ServerInfo.Name != "Strava MCP Server" || ir.ServerInfo.Version == "" {
		t.Errorf("serverInfo = %+v", ir.ServerInfo)
	}
	if ir.Capabilities.Tools == nil {
		t.Errorf("tools capability not advertised: %s", init.Result)
	}
	if !strings.Contains(ir.Instructions, "connect-strava") {
		t.Errorf("instructions should guide the model to connect first: %q", ir.Instructions)
	}
	c.notify("notifications/initialized")

	list := c.call("tools/list", map[string]any{})
	type toolList struct {
		Tools []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
	}
	got := []string{}
	for _, tool := range decode[toolList](t, list.Result).Tools {
		got = append(got, tool.Name)
		if tool.Description == "" {
			t.Errorf("tool %s has no description", tool.Name)
		}
		var schema map[string]any
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil || schema["type"] != "object" {
			t.Errorf("tool %s inputSchema = %s (%v)", tool.Name, tool.InputSchema, err)
		}
	}
	want := []string{
		"get-athlete-profile", "get-athlete-stats", "get-activity-details", "get-recent-activities",
		"list-athlete-clubs", "list-starred-segments", "get-segment", "explore-segments", "star-segment",
		"get-segment-effort", "list-segment-efforts", "list-athlete-routes", "get-route", "export-route-gpx",
		"export-route-tcx", "get-activity-streams", "get-activity-laps", "get-athlete-zones", "get-athlete-shoes",
		"get-all-activities", "get-activity-photos", "get-server-version", "connect-strava", "disconnect-strava",
		"check-strava-connection", "get-segment-leaderboard", "format-workout-file",
	}
	// The SDK lists tools by name; order carries no meaning.
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("tool catalog =\n%v\nwant\n%v", got, want)
	}

	// A tool that needs no credentials answers with its JSON payload.
	version := decode[toolResult](t, c.call("tools/call", map[string]any{"name": "get-server-version", "arguments": map[string]any{}}).Result)
	if version.IsError || len(version.Content) != 1 || !strings.Contains(version.Content[0].Text, `"name": "Strava MCP Server"`) {
		t.Errorf("get-server-version = %+v", version)
	}

	// Invalid arguments are rejected before the handler runs; a missing token
	// is a readable tool error, not a protocol error.
	bad := decode[toolResult](t, c.call("tools/call", map[string]any{"name": "get-athlete-stats", "arguments": map[string]any{"athleteId": -1}}).Result)
	if !bad.IsError || !strings.Contains(bad.Content[0].Text, "validating") {
		t.Errorf("invalid arguments = %+v", bad)
	}
	notConnected := decode[toolResult](t, c.call("tools/call", map[string]any{"name": "check-strava-connection", "arguments": map[string]any{}}).Result)
	if !strings.Contains(notConnected.Content[0].Text, "Not connected") {
		t.Errorf("connection check = %+v", notConnected)
	}

	// Unknown tools and methods get protocol errors rather than silence.
	if unknownTool := c.call("tools/call", map[string]any{"name": "nope", "arguments": map[string]any{}}); unknownTool.Error == nil {
		t.Errorf("unknown tool should be a protocol error: %s", unknownTool.Result)
	}
	if unknownMethod := c.call("totally/unknown/method", map[string]any{}); unknownMethod.Error == nil || unknownMethod.Error.Code != -32601 {
		t.Errorf("unknown method should yield -32601, got %+v", unknownMethod.Error)
	}

	// stdout must only ever carry JSON-RPC frames: no logs, no banners.
	for _, line := range strings.Split(strings.TrimSpace(c.stdout.String()), "\n") {
		if !strings.HasPrefix(line, `{"jsonrpc":"2.0"`) {
			t.Fatalf("non-protocol output on stdout: %q", line)
		}
	}
	if c.stderr.Len() == 0 {
		t.Errorf("expected the startup message on stderr")
	}
	if !strings.Contains(c.stderr.String(), "Starting Strava MCP Server") {
		t.Errorf("startup log = %q", c.stderr.String())
	}
}

// TestStdioDiscoverProbe replicates OpenCode's `auto` protocol detection: a
// `server/discover` request carrying the 2026-07-28 revision in _meta must be
// answered, and a bare probe must fail fast so a client falls back to
// `initialize` without waiting.
func TestStdioDiscoverProbe(t *testing.T) {
	bin := buildBinary(t)
	c := startServer(t, bin)
	discover := c.call("server/discover", map[string]any{
		"_meta": map[string]any{
			"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
			"io.modelcontextprotocol/clientCapabilities": map[string]any{},
		},
	})
	type discoverResult struct {
		SupportedVersions []string `json:"supportedVersions"`
		Instructions      string   `json:"instructions"`
		// On this revision the server identity travels in the _meta triple.
		Meta struct {
			ServerInfo struct{ Name string } `json:"io.modelcontextprotocol/serverInfo"`
		} `json:"_meta"`
	}
	dr := decode[discoverResult](t, discover.Result)
	if len(dr.SupportedVersions) == 0 || dr.SupportedVersions[0] != "2026-07-28" ||
		dr.Meta.ServerInfo.Name != "Strava MCP Server" || !strings.Contains(dr.Instructions, "connect-strava") {
		t.Errorf("discover result = %s", discover.Result)
	}

	bare := startServer(t, bin)
	done := make(chan rpcResponse, 1)
	go func() { done <- bare.call("server/discover", map[string]any{}) }()
	select {
	case resp := <-done:
		if resp.Error == nil || resp.Error.Code != -32601 {
			t.Errorf("bare discover = %+v", resp)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("bare server/discover probe was not answered within 10s")
	}
}

// TestStdioEndToEnd talks to the real binary, which talks to a fake Strava
// API over real HTTP, then checks the server exits on its own once the client
// closes its stdin.
func TestStdioEndToEnd(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/athlete" && r.Header.Get("Authorization") == "Bearer tok" {
			_, _ = w.Write([]byte(`{"id":42,"resource_state":3,"firstname":"Jane","lastname":"Doe","premium":false,"measurement_preference":"meters"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Record Not Found"}`))
	}))
	defer api.Close()

	bin := buildBinary(t)
	c := startServer(t, bin, "STRAVA_API_URL="+api.URL, "STRAVA_ACCESS_TOKEN=tok")
	handshake(t, c)
	res := decode[toolResult](t, c.call("tools/call", map[string]any{"name": "get-athlete-profile", "arguments": map[string]any{}}).Result)
	if res.IsError || !strings.Contains(res.Content[0].Text, "👤 **Profile for Jane Doe** (ID: 42)") {
		t.Errorf("profile through stdio = %+v\nstderr:\n%s", res, c.stderr.String())
	}

	missing := decode[toolResult](t, c.call("tools/call", map[string]any{"name": "get-segment", "arguments": map[string]any{"segmentId": 1}}).Result)
	if !missing.IsError || !strings.Contains(missing.Content[0].Text, "Segment with ID 1 not found.") {
		t.Errorf("404 through stdio = %+v", missing)
	}

	// Close stdin: the server must exit on its own.
	_ = c.stdin.Close()
	done := make(chan error, 1)
	go func() { done <- c.cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("server did not exit after stdin closed")
	}
}
