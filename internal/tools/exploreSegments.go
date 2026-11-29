package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/m3ow-dev/strava-mcp/internal/format"
	"github.com/m3ow-dev/strava-mcp/internal/jsonx"
	"github.com/m3ow-dev/strava-mcp/internal/strava"
)

const boundsPattern = `^-?\d+(\.\d+)?,-?\d+(\.\d+)?,-?\d+(\.\d+)?,-?\d+(\.\d+)?$`

// msgExploreRestricted explains the failure every application on Strava's
// Standard Tier sees. The wording tells the model not to reconnect or retry:
// neither can change the answer.
const msgExploreRestricted = "🔒 Strava does not let this API application search segments. Since 1 September 2026 the Segment Explore endpoint is restricted to applications in Strava's Extended Access Tier; an application on the Standard Tier gets \"Authorization Error\" (401) for it, whatever account is connected.\n\nYou can still find segments on strava.com and star them there, then use list-starred-segments and get-segment here."

type exploreSegmentsInput struct {
	Bounds       string     `json:"bounds"`
	ActivityType *string    `json:"activityType"`
	MinCat       *jsonx.Int `json:"minCat"`
	MaxCat       *jsonx.Int `json:"maxCat"`
}

func (d *Deps) registerExploreSegments(s *mcp.Server) {
	mcp.AddTool(s, newTool("explore-segments", "Explore Segments",
		"Searches for popular segments within a given geographical area.",
		Object(
			Required("bounds", String(Pattern(boundsPattern),
				Desc("The geographical area to search, specified as a comma-separated string: south_west_lat,south_west_lng,north_east_lat,north_east_lng"))),
			Optional("activityType", String(Enum("running", "riding"),
				Desc("Filter segments by activity type (optional: 'running' or 'riding')."))),
			Optional("minCat", Integer(Min(0), Max(5),
				Desc("Filter by minimum climb category (optional, 0-5). Requires riding activityType."))),
			Optional("maxCat", Integer(Min(0), Max(5),
				Desc("Filter by maximum climb category (optional, 0-5). Requires riding activityType."))),
		),
		true, true), d.exploreSegments)
}

func (d *Deps) exploreSegments(ctx context.Context, _ *mcp.CallToolRequest, in exploreSegmentsInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingTokenPlaceholder); res != nil {
		return res, nil, nil
	}
	activityType := str(in.ActivityType)
	if (in.MinCat != nil || in.MaxCat != nil) && activityType != "riding" {
		return fail("❌ Input Error: Climb category filters (minCat, maxCat) require activityType to be 'riding'."), nil, nil
	}

	athlete, err := d.Client.GetAuthenticatedAthlete(ctx)
	if err != nil {
		d.Logger.Error("explore-segments: fetching athlete failed", "error", err)
		return fail("❌ API Error: " + err.Error()), nil, nil
	}
	resp, err := d.Client.ExploreSegments(ctx, in.Bounds, activityType, intPtr(in.MinCat), intPtr(in.MaxCat))
	if err != nil {
		d.Logger.Error("explore-segments failed", "error", err)
		if strava.IsAccessRestricted(err) {
			return fail(msgExploreRestricted), nil, nil
		}
		return fail("❌ API Error: " + err.Error()), nil, nil
	}
	d.Logger.Info("explored segments", "bounds", in.Bounds, "count", len(resp.Segments))
	if len(resp.Segments) == 0 {
		return text("No segments found in the specified area with the given filters."), nil, nil
	}

	u := athleteUnits(athlete)
	blocks := make([]string, 0, len(resp.Segments))
	for _, seg := range resp.Segments {
		blocks = append(blocks, strings.TrimSpace(fmt.Sprintf(`
🗺️ **%s** (ID: %d)
   - Climb: Cat %s (%d)
   - Distance: %s
   - Avg Grade: %s%%
   - Elev Difference: %s
   - Starred: %s`,
			seg.Name, seg.ID, seg.ClimbCategoryDesc, seg.ClimbCategory, u.distance(seg.Distance),
			format.Number(seg.AvgGrade), u.elevation(seg.ElevDifference), format.YesNo(seg.Starred))))
	}
	return text("**Found Segments:**\n\n" + strings.Join(blocks, "\n---\n")), nil, nil
}

// elevation formats an elevation difference in the athlete's preferred unit.
func (u units) elevation(meters float64) string {
	return format.Fixed(meters*u.elevationFactor(), 0) + " " + u.elevationName()
}

func intPtr(n *jsonx.Int) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}
