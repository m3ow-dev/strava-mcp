package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/m3ow-dev/strava-mcp/internal/format"
)

func (d *Deps) registerGetAthleteShoes(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-athlete-shoes", "Get Athlete Shoes",
		"Fetches the authenticated athlete's shoes from Strava, including usage distance and primary flag.",
		Object(), true, true), d.getAthleteShoes)
}

func (d *Deps) getAthleteShoes(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingTokenPlaceholder); res != nil {
		return res, nil, nil
	}
	athlete, err := d.Client.GetAuthenticatedAthlete(ctx)
	if err != nil {
		d.Logger.Error("get-athlete-shoes failed", "error", err)
		return fail("❌ API Error: " + err.Error()), nil, nil
	}
	if len(athlete.Shoes) == 0 {
		return text("No shoes found in your Strava profile."), nil, nil
	}

	lines := make([]string, 0, len(athlete.Shoes))
	for i, shoe := range athlete.Shoes {
		distance := "N/A"
		if shoe.Distance != nil {
			distance = format.Fixed(*shoe.Distance/1000, 2)
		}
		lines = append(lines, fmt.Sprintf("%d. %s (ID: %s)\n   - Distance: %s km\n   - Primary: %s",
			i+1, shoe.Name, shoe.ID, distance, format.YesNo(shoe.Primary)))
	}
	return text(fmt.Sprintf("👟 **Your Strava Shoes** (Total: %d)\n\n%s", len(athlete.Shoes), strings.Join(lines, "\n\n"))), nil, nil
}
