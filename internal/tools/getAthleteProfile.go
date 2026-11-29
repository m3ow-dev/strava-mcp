package tools

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/format"
)

func (d *Deps) registerGetAthleteProfile(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-athlete-profile", "Get Athlete Profile",
		"Fetches the profile information for the authenticated athlete, including their unique numeric ID needed for other tools like get-athlete-stats.",
		Object(), true, true), d.getAthleteProfile)
}

func (d *Deps) getAthleteProfile(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingTokenPlaceholder); res != nil {
		return res, nil, nil
	}
	athlete, err := d.Client.GetAuthenticatedAthlete(ctx)
	if err != nil {
		d.Logger.Error("get-athlete-profile failed", "error", err)
		return fail("❌ API Error: " + err.Error()), nil, nil
	}
	d.Logger.Info("fetched athlete profile", "athlete_id", athlete.ID)

	weight := "N/A"
	if athlete.Weight != nil && *athlete.Weight != 0 {
		weight = format.Number(*athlete.Weight) + " kg"
	}
	lines := []string{
		fmt.Sprintf("👤 **Profile for %s %s** (ID: %d)", athlete.FirstName, athlete.LastName, athlete.ID),
		"   - Username: " + orNA(str(athlete.Username)),
		"   - Location: " + location(str(athlete.City), str(athlete.State), str(athlete.Country)),
		"   - Sex: " + orNA(str(athlete.Sex)),
		"   - Weight: " + weight,
		"   - Measurement Units: " + orNA(str(athlete.MeasurementPreference)),
		"   - Strava Summit Member: " + format.YesNo(athlete.Summit),
		"   - Profile Image (Medium): " + athlete.ProfileMedium,
		"   - Joined Strava: " + localeDateOrNA(athlete.CreatedAt, d.loc()),
		"   - Last Updated: " + localeDateOrNA(athlete.UpdatedAt, d.loc()),
	}
	return text(joinLines(lines)), nil, nil
}
