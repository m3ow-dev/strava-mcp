package tools

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/format"
	"github.com/r-huijts/strava-mcp/internal/jsonx"
)

type getRecentActivitiesInput struct {
	PerPage jsonx.Int `json:"perPage"`
}

func (d *Deps) registerGetRecentActivities(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-recent-activities", "Get Recent Activities",
		"Fetches the most recent activities for the authenticated athlete.",
		Object(Optional("perPage", Integer(ExclusiveMin(0), Default(30),
			Desc("Number of activities to retrieve (default: 30)")))),
		true, true), d.getRecentActivities)
}

func (d *Deps) getRecentActivities(ctx context.Context, _ *mcp.CallToolRequest, in getRecentActivitiesInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingTokenPlaceholder); res != nil {
		return res, nil, nil
	}
	perPage := in.PerPage.Int64()
	if perPage <= 0 {
		perPage = 30
	}

	// The athlete's measurement preference decides the distance unit.
	athlete, err := d.Client.GetAuthenticatedAthlete(ctx)
	if err != nil {
		d.Logger.Error("get-recent-activities: fetching athlete failed", "error", err)
		return fail("❌ API Error: " + err.Error()), nil, nil
	}
	activities, err := d.Client.GetRecentActivities(ctx, int(perPage))
	if err != nil {
		d.Logger.Error("get-recent-activities failed", "error", err)
		return fail("❌ API Error: " + err.Error()), nil, nil
	}
	d.Logger.Info("fetched recent activities", "count", len(activities))
	if len(activities) == 0 {
		return text("No recent activities found."), nil, nil
	}

	u := athleteUnits(athlete)
	res := &mcp.CallToolResult{}
	for i := range activities {
		a := &activities[i]
		distance := "N/A"
		if a.Distance != 0 {
			distance = u.distance(a.Distance)
		}
		kind := a.Type
		if kind == "" {
			kind = a.SportType
		}
		res.Content = append(res.Content, &mcp.TextContent{Text: fmt.Sprintf(
			"%s %s (ID: %d) — %s on %s", kind, a.Name, a.ID, distance, format.LocaleDateIn(a.StartDate, d.loc()))})
	}
	return res, nil, nil
}
