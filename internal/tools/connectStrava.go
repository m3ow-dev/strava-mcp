package tools

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/auth"
	"github.com/r-huijts/strava-mcp/internal/config"
)

type connectStravaInput struct {
	Force bool `json:"force"`
}

const connectRetryHints = "Please try again. If the issue persists, make sure:\n" +
	"1. You have a Strava API application (create one at https://www.strava.com/settings/api)\n" +
	"2. The Authorization Callback Domain is set to \"localhost\"\n" +
	"3. You're using the correct Client ID and Client Secret"

func (d *Deps) registerConnectStrava(s *mcp.Server) {
	mcp.AddTool(s, newTool("connect-strava", "Connect Strava",
		"Connect your Strava account to enable activity tracking. This will open a browser window for secure authentication. Use this when the user asks to connect, link, or authenticate their Strava account.",
		Object(Optional("force", Boolean(Desc("Force re-authentication even if already connected")))),
		false, true), d.connectStrava)
}

func (d *Deps) connectStrava(ctx context.Context, _ *mcp.CallToolRequest, in connectStravaInput) (*mcp.CallToolResult, any, error) {
	// Unless forced, an existing working connection is kept.
	if !in.Force {
		if cfg := d.Store.Load(); cfg.HasValidTokens() {
			if athlete, err := d.Client.GetAuthenticatedAthlete(ctx); err == nil {
				return text(fmt.Sprintf("✅ Already connected to Strava as %s.\n\n"+
					"You can ask me about your activities, stats, routes, and more!\n\n"+
					"If you want to connect a different account, use the force option.", athlete.Name())), nil, nil
			}
		}
	}

	flow, err := d.Auth.Start()
	if err != nil {
		return fail(fmt.Sprintf("❌ %s\n\n%s", err, connectRetryHints)), nil, nil
	}
	if !flow.BrowserOpened {
		return text(headlessMessage(flow)), nil, nil
	}

	result, ok := flow.Wait(ctx)
	if !ok {
		// The call was cancelled: stop waiting for the browser too.
		d.Auth.Cancel()
		return fail("❌ The connection attempt was cancelled. Say \"Connect my Strava account\" to try again."), nil, nil
	}
	if !result.Success {
		return fail(fmt.Sprintf("❌ %s\n\n%s", result.Message, connectRetryHints)), nil, nil
	}

	greeting := "Successfully connected! 🎉"
	if result.AthleteName != "" {
		greeting = fmt.Sprintf("Welcome, %s! 🎉", result.AthleteName)
	}
	return text(fmt.Sprintf("✅ %s\n\n"+
		"Your Strava account is now connected. You can ask me about:\n"+
		"• Your recent activities\n• Training statistics\n• Routes and segments\n• And much more!\n\n"+
		"Try asking: \"Show me my recent activities\" or \"What are my stats for this year?\"", greeting)), nil, nil
}

// headlessMessage tells a user whose machine could not open a browser where to
// complete the flow by hand while the attempt is still waiting.
func headlessMessage(flow *auth.Flow) string {
	minutes := int(flow.TimeLeft().Round(time.Minute) / time.Minute)
	if minutes < 1 {
		minutes = 1
	}
	return fmt.Sprintf("⚠️ Strava needs to be authorized in a browser, but none could be opened automatically "+
		"on the machine running the MCP server.\n\n"+
		"Open this page there within the next %d minute(s) and follow the steps:\n%s\n\n"+
		"Running the server remotely? Forward the port first (ssh -L %d:localhost:%d <host>), then open the page locally; "+
		"or run \"strava-mcp setup-auth\" in a terminal on that machine instead.\n\n"+
		"Once the page confirms the connection, ask me to check the connection.",
		minutes, flow.URL, flow.Port, flow.Port)
}

// pendingHint mentions a connection attempt that is still waiting for the
// user, so the model can point them at it.
func pendingHint(flow *auth.Flow) string {
	if flow == nil {
		return ""
	}
	minutes := int(flow.TimeLeft().Round(time.Minute) / time.Minute)
	if minutes < 1 {
		minutes = 1
	}
	return fmt.Sprintf("\n\n⏳ A connection attempt is waiting for you at %s (%d minute(s) left).", flow.URL, minutes)
}

func (d *Deps) registerDisconnectStrava(s *mcp.Server) {
	mcp.AddTool(s, newTool("disconnect-strava", "Disconnect Strava",
		"Disconnect your Strava account and remove stored credentials. Use this when the user wants to logout, disconnect, or remove their Strava connection.",
		Object(), false, true), d.disconnectStrava)
}

func (d *Deps) disconnectStrava(context.Context, *mcp.CallToolRequest, noInput) (*mcp.CallToolResult, any, error) {
	d.Auth.Cancel()
	if err := d.Store.Clear(); err != nil {
		return fail("❌ Error disconnecting: " + err.Error()), nil, nil
	}
	config.ClearSessionTokens()
	return text("✅ Disconnected from Strava. Your credentials have been removed.\n\nTo reconnect, just say \"Connect my Strava account\"."), nil, nil
}

func (d *Deps) registerCheckStravaConnection(s *mcp.Server) {
	mcp.AddTool(s, newTool("check-strava-connection", "Check Strava Connection",
		"Check if Strava is connected and show the current connection status. Use this when the user asks about their connection status.",
		Object(), true, true), d.checkStravaConnection)
}

func (d *Deps) checkStravaConnection(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	cfg := d.Store.Load()
	pending := pendingHint(d.Auth.Current())
	switch {
	case !cfg.HasClientCredentials() && !cfg.HasValidTokens():
		return fail("❌ Not connected to Strava.\n\nSay \"Connect my Strava account\" to get started!" + pending), nil, nil
	case !cfg.HasValidTokens():
		return text("⚠️ Strava credentials found but not fully authenticated.\n\nSay \"Connect my Strava account\" to complete the connection." + pending), nil, nil
	}
	athlete, err := d.Client.GetAuthenticatedAthlete(ctx)
	if err != nil {
		d.Logger.Warn("connection check failed", "error", err)
		return text("⚠️ Connection may have expired.\n\nSay \"Connect my Strava account\" to refresh the connection." + pending), nil, nil
	}
	city := str(athlete.City)
	if city == "" {
		city = "Location not set"
	}
	return text(fmt.Sprintf("✅ Connected to Strava as %s\n\n📍 %s, %s\n🏅 %s account\n\nConfig stored at: %s",
		athlete.Name(), city, str(athlete.Country), premiumLabel(athlete.Premium), d.Store.Path())), nil, nil
}

func premiumLabel(premium bool) string {
	if premium {
		return "Premium"
	}
	return "Free"
}
