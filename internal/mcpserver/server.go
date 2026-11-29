// Package mcpserver wires the Strava tools into an MCP server.
package mcpserver

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/serverinfo"
	"github.com/r-huijts/strava-mcp/internal/tools"
)

// Instructions is the guidance the server hands to clients during
// initialization; clients add it to the model's system prompt.
const Instructions = "This server gives access to the authenticated athlete's Strava account.\n" +
	"\n" +
	"Getting started:\n" +
	"1. Call check-strava-connection before anything else. If it reports that Strava is not connected, call connect-strava and tell the user to finish the authorization in the browser (http://localhost:8111/setup).\n" +
	"2. get-athlete-profile returns the athleteId that get-athlete-stats needs.\n" +
	"3. Activity, segment and route IDs come from get-recent-activities, get-all-activities, list-starred-segments, explore-segments and list-athlete-routes.\n" +
	"\n" +
	"Tips:\n" +
	"- For a quick overview of a workout, call get-activity-streams with summary_only=true. It returns about 100 points per stream by default; ask for points_per_page=-1 or a higher resolution only when the complete series is really needed.\n" +
	"- get-all-activities pages through the whole history. Keep maxApiCalls small to stay well within Strava's rate limit (100 requests per 15 minutes, 1000 per day).\n" +
	"- explore-segments and get-segment-leaderboard answer only for applications in Strava's Extended Access Tier. A personal application gets a 🔒 message for them instead of data: do not retry or reconnect, use list-starred-segments, get-segment and list-segment-efforts.\n" +
	"- An error mentioning SUBSCRIPTION_REQUIRED or a missing scope means the athlete's Strava account or the connection lacks it; reconnecting requests every scope. Access tokens are renewed automatically, so a 401 on its own is not a reason to reconnect.\n" +
	"- Distances are metric, unless the athlete's Strava profile prefers feet (then miles and feet)."

// New returns an MCP server exposing every Strava tool over the given
// dependencies. Logs go to logger, which must not write to stdout.
func New(d *tools.Deps, logger *slog.Logger) *mcp.Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := mcp.NewServer(&mcp.Implementation{
		Name:        serverinfo.Name,
		Title:       "Strava",
		Description: "MCP server for the Strava API",
		Version:     d.Info.Version,
		WebsiteURL:  serverinfo.WebsiteURL,
	}, &mcp.ServerOptions{
		Instructions: Instructions,
		Logger:       logger,
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{ListChanged: true}},
		InitializedHandler: func(context.Context, *mcp.InitializedRequest) {
			logger.Info(fmt.Sprintf("%s v%s connected via stdio. Tools registered.", serverinfo.Name, d.Info.Version))
		},
	})
	tools.RegisterAll(s, d)
	return s
}

// ServeStdio runs the server over stdin/stdout until the client disconnects
// or ctx is done. stdout carries the protocol, so nothing else may write to
// it while ServeStdio runs.
func ServeStdio(ctx context.Context, d *tools.Deps, logger *slog.Logger) error {
	s := New(d, logger)
	logger.Info(fmt.Sprintf("Starting %s v%s...", serverinfo.Name, d.Info.Version))
	if err := s.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}
