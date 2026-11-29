// Package tools implements the MCP tools of the Strava server, one file per
// tool. Each tool returns its result as text content, in the same format the
// original TypeScript server used, and reports failures as an error result
// rather than a protocol error so that the model can read and act on them.
package tools

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/auth"
	"github.com/r-huijts/strava-mcp/internal/config"
	"github.com/r-huijts/strava-mcp/internal/serverinfo"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

// noInput is the argument type of tools that take none.
type noInput struct{}

// Deps are the services the tools run against.
type Deps struct {
	// Client is the Strava API client.
	Client *strava.Client
	// Store holds the credentials.
	Store *config.Store
	// Auth runs the browser-based connection flow.
	Auth *auth.Manager
	// Logger receives diagnostics; it must write to stderr or a discard
	// writer, never to stdout, which carries the MCP protocol.
	Logger *slog.Logger
	// Info describes the server.
	Info serverinfo.Info
	// Location is the timezone dates are rendered in (the server's local
	// time when nil).
	Location *time.Location
}

// loc is the timezone the tools render dates in.
func (d *Deps) loc() *time.Location {
	if d.Location != nil {
		return d.Location
	}
	return time.Local
}

// RegisterAll adds every tool to s, in a stable order.
func RegisterAll(s *mcp.Server, d *Deps) {
	d.registerGetAthleteProfile(s)
	d.registerGetAthleteStats(s)
	d.registerGetActivityDetails(s)
	d.registerGetRecentActivities(s)
	d.registerListAthleteClubs(s)
	d.registerListStarredSegments(s)
	d.registerGetSegment(s)
	d.registerExploreSegments(s)
	d.registerStarSegment(s)
	d.registerGetSegmentEffort(s)
	d.registerListSegmentEfforts(s)
	d.registerListAthleteRoutes(s)
	d.registerGetRoute(s)
	d.registerExportRouteGpx(s)
	d.registerExportRouteTcx(s)
	d.registerGetActivityStreams(s)
	d.registerGetActivityLaps(s)
	d.registerGetAthleteZones(s)
	d.registerGetAthleteShoes(s)
	d.registerGetAllActivities(s)
	d.registerGetActivityPhotos(s)
	d.registerGetServerVersion(s)
	d.registerConnectStrava(s)
	d.registerDisconnectStrava(s)
	d.registerCheckStravaConnection(s)
	d.registerGetSegmentLeaderboard(s)
	d.registerFormatWorkoutFile(s)
}

// newTool describes a tool. readOnly and openWorld feed the MCP tool
// annotations that clients use to decide whether a call needs confirmation.
func newTool(name, title, description string, schema *jsonschema.Schema, readOnly, openWorld bool) *mcp.Tool {
	destructive := !readOnly
	return &mcp.Tool{
		Name:        name,
		Title:       title,
		Description: description,
		InputSchema: schema,
		Annotations: &mcp.ToolAnnotations{
			Title:           title,
			ReadOnlyHint:    readOnly,
			DestructiveHint: &destructive,
			OpenWorldHint:   &openWorld,
		},
	}
}

// --- results ---------------------------------------------------------------

// text is a successful result with one text block.
func text(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}

// texts is a successful result with several text blocks.
func texts(msgs ...string) *mcp.CallToolResult {
	res := &mcp.CallToolResult{}
	for _, m := range msgs {
		res.Content = append(res.Content, &mcp.TextContent{Text: m})
	}
	return res
}

// fail is an error result carrying msg.
func fail(msg string) *mcp.CallToolResult {
	res := text(msg)
	res.IsError = true
	return res
}

// --- credentials -----------------------------------------------------------

const (
	msgMissingTokenPlaceholder = "❌ Configuration Error: STRAVA_ACCESS_TOKEN is missing or not set in the .env file."
	msgMissingToken            = "Configuration error: Missing Strava access token."
	msgMissingTokenStreams     = "❌ Missing STRAVA_ACCESS_TOKEN in .env"
	msgMissingTokenExport      = "❌ Error: Missing STRAVA_ACCESS_TOKEN in .env file."
)

// accessToken returns the access token, or an error result (with missing as
// the message) when none is configured.
func (d *Deps) accessToken(missing string) (string, *mcp.CallToolResult) {
	token := d.Store.AccessToken()
	if token == "" || token == config.PlaceholderToken {
		d.Logger.Warn("missing STRAVA_ACCESS_TOKEN")
		return "", fail(missing)
	}
	return token, nil
}

// --- errors ----------------------------------------------------------------

// notFoundOr maps err to notFound when it is a 404, and otherwise to the
// generic failure text the tools use, with what completing the sentence
// "An unexpected error occurred while ...".
func notFoundOr(err error, notFound, what string) string {
	if strava.IsNotFound(err) {
		return notFound
	}
	return fmt.Sprintf("An unexpected error occurred while %s. Details: %s", what, err)
}

// --- small value helpers ---------------------------------------------------

// str dereferences a string pointer, yielding "" for nil.
func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// orNA replaces an empty string with "N/A".
func orNA(s string) string {
	if s == "" {
		return "N/A"
	}
	return s
}

// digits validates that an identifier is a run of decimal digits, as Strava
// identifiers are. It guards against path fragments reaching the API URL.
func digits(value string) (string, bool) {
	if value == "" {
		return "", false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return "", false
		}
	}
	return value, true
}

// joinLines joins text lines with newlines.
func joinLines(lines []string) string { return strings.Join(lines, "\n") }
