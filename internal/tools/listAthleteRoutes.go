package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/format"
	"github.com/r-huijts/strava-mcp/internal/jsonx"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

type listAthleteRoutesInput struct {
	Page    jsonx.Int `json:"page"`
	PerPage jsonx.Int `json:"perPage"`
}

func (d *Deps) registerListAthleteRoutes(s *mcp.Server) {
	mcp.AddTool(s, newTool("list-athlete-routes", "List Athlete Routes",
		"Lists the routes created by the authenticated athlete, with pagination.",
		Object(
			Optional("page", Integer(ExclusiveMin(0), Default(1), Desc("Page number for pagination"))),
			Optional("perPage", Integer(Min(1), Max(50), Default(20), Desc("Number of routes per page (max 50)"))),
		),
		true, true), d.listAthleteRoutes)
}

func (d *Deps) listAthleteRoutes(ctx context.Context, _ *mcp.CallToolRequest, in listAthleteRoutesInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingTokenPlaceholder); res != nil {
		return res, nil, nil
	}
	page, perPage := in.Page.Int64(), in.PerPage.Int64()
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 {
		perPage = 20
	}
	routes, err := d.Client.ListAthleteRoutes(ctx, int(page), int(perPage))
	if err != nil {
		d.Logger.Error("list-athlete-routes failed", "page", page, "error", err)
		return fail("❌ An unexpected error occurred while listing athlete routes. Details: " + err.Error()), nil, nil
	}
	if len(routes) == 0 {
		return text("No routes found for the athlete."), nil, nil
	}
	d.Logger.Info("fetched routes", "page", page, "count", len(routes))

	summaries := make([]string, 0, len(routes))
	for _, r := range routes {
		summaries = append(summaries, formatRouteSummary(&r, d.loc()))
	}
	return text(fmt.Sprintf("**Athlete Routes (Page %d):**\n\n%s", page, strings.Join(summaries, "\n"))), nil, nil
}

// formatRouteSummary is the compact route listing used by list-athlete-routes.
func formatRouteSummary(r *strava.Route, loc *time.Location) string {
	distance := "N/A"
	if r.Distance != 0 {
		distance = format.Fixed(r.Distance/1000, 1) + " km"
	}
	gain := "N/A"
	if r.ElevationGain != nil && *r.ElevationGain != 0 {
		gain = format.Fixed(*r.ElevationGain, 0) + " m"
	}
	kind := "Other"
	switch r.Type {
	case 1:
		kind = "Ride"
	case 2:
		kind = "Run"
	}
	return fmt.Sprintf(`🗺️ **%s** (ID: %d)
   - Distance: %s
   - Elevation: %s
   - Created: %s
   - Type: %s`,
		r.Name, r.ID, distance, gain, format.LocaleDateIn(r.CreatedAt, loc), kind)
}
