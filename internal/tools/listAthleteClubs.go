package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/format"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

func (d *Deps) registerListAthleteClubs(s *mcp.Server) {
	mcp.AddTool(s, newTool("list-athlete-clubs", "List Athlete Clubs",
		"Lists the clubs the authenticated athlete is a member of.",
		Object(), true, true), d.listAthleteClubs)
}

func (d *Deps) listAthleteClubs(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingTokenPlaceholder); res != nil {
		return res, nil, nil
	}
	clubs, err := d.Client.ListAthleteClubs(ctx)
	if err != nil {
		d.Logger.Error("list-athlete-clubs failed", "error", err)
		return fail("❌ API Error: " + err.Error()), nil, nil
	}
	d.Logger.Info("fetched clubs", "count", len(clubs))
	if len(clubs) == 0 {
		return text("No clubs found for the athlete."), nil, nil
	}
	blocks := make([]string, 0, len(clubs))
	for _, club := range clubs {
		blocks = append(blocks, formatClub(&club))
	}
	return text("**Your Strava Clubs:**\n\n" + strings.Join(blocks, "\n---\n")), nil, nil
}

func formatClub(c *strava.Club) string {
	return strings.TrimSpace(fmt.Sprintf(`
👥 **%s** (ID: %d)
   - Sport: %s
   - Members: %d
   - Location: %s, %s, %s
   - Private: %s
   - URL: %s`,
		c.Name, c.ID, c.SportType, c.MemberCount, c.City, c.State, c.Country,
		format.YesNo(c.Private), orNA(str(c.URL))))
}
