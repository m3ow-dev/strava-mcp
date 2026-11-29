package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/m3ow-dev/strava-mcp/internal/format"
)

func (d *Deps) registerListStarredSegments(s *mcp.Server) {
	mcp.AddTool(s, newTool("list-starred-segments", "List Starred Segments",
		"Lists the segments starred by the authenticated athlete.",
		Object(), true, true), d.listStarredSegments)
}

func (d *Deps) listStarredSegments(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingTokenPlaceholder); res != nil {
		return res, nil, nil
	}
	athlete, err := d.Client.GetAuthenticatedAthlete(ctx)
	if err != nil {
		d.Logger.Error("list-starred-segments: fetching athlete failed", "error", err)
		return fail("❌ API Error: " + err.Error()), nil, nil
	}
	segments, err := d.Client.ListStarredSegments(ctx)
	if err != nil {
		d.Logger.Error("list-starred-segments failed", "error", err)
		return fail("❌ API Error: " + err.Error()), nil, nil
	}
	d.Logger.Info("fetched starred segments", "count", len(segments))
	if len(segments) == 0 {
		return text("No starred segments found."), nil, nil
	}

	u := athleteUnits(athlete)
	blocks := make([]string, 0, len(segments))
	for _, seg := range segments {
		blocks = append(blocks, strings.TrimSpace(fmt.Sprintf(`
⭐ **%s** (ID: %d)
   - Activity Type: %s
   - Distance: %s
   - Avg Grade: %s%%
   - Location: %s
   - Private: %s`,
			seg.Name, seg.ID, seg.ActivityType, u.distance(seg.Distance), format.Number(seg.AverageGrade),
			location(str(seg.City), str(seg.State), str(seg.Country)), format.YesNo(seg.Private))))
	}
	return text("**Your Starred Segments:**\n\n" + strings.Join(blocks, "\n---\n")), nil, nil
}
