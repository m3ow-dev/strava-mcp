package tools

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/format"
	"github.com/r-huijts/strava-mcp/internal/jsonx"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

type getSegmentInput struct {
	SegmentID jsonx.Int `json:"segmentId"`
}

func (d *Deps) registerGetSegment(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-segment", "Get Segment",
		"Fetches detailed information about a specific segment using its ID.",
		Object(Required("segmentId", Integer(ExclusiveMin(0), Desc("The unique identifier of the segment to fetch.")))),
		true, true), d.getSegment)
}

func (d *Deps) getSegment(ctx context.Context, _ *mcp.CallToolRequest, in getSegmentInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingToken); res != nil {
		return res, nil, nil
	}
	segmentID := in.SegmentID.Int64()
	segment, err := d.Client.GetSegmentByID(ctx, segmentID)
	if err != nil {
		d.Logger.Error("get-segment failed", "segment_id", segmentID, "error", err)
		return fail("❌ " + notFoundOr(err,
			fmt.Sprintf("Segment with ID %d not found.", segmentID),
			fmt.Sprintf("fetching segment details for ID %d", segmentID))), nil, nil
	}
	d.Logger.Info("fetched segment", "segment_id", segmentID)
	return text(formatSegmentDetails(segment, d.loc())), nil, nil
}

// intOrNA renders an optional integer, "N/A" when absent.
func intOrNA(n *jsonx.Int) string {
	if n == nil {
		return "N/A"
	}
	return fmt.Sprintf("%d", *n)
}

// formatSegmentDetails renders one segment in metric units.
func formatSegmentDetails(s *strava.DetailedSegment, loc *time.Location) string {
	lines := []string{
		fmt.Sprintf("🗺️ **Segment: %s** (ID: %d)", s.Name, s.ID),
		"   - Activity Type: " + s.ActivityType,
		fmt.Sprintf("   - Location: %s, %s, %s", orNA(str(s.City)), orNA(str(s.State)), orNA(str(s.Country))),
		"   - Distance: " + km(s.Distance),
		fmt.Sprintf("   - Avg Grade: %s%%, Max Grade: %s%%", format.Fixed(s.AverageGrade, 1), format.Fixed(s.MaximumGrade, 1)),
		fmt.Sprintf("   - Elevation: Gain %s, High %s, Low %s", elevationPtr(s.TotalElevationGain), elevationPtr(s.ElevationHigh), elevationPtr(s.ElevationLow)),
		"   - Climb Category: " + intOrNA(s.ClimbCategory),
		"   - Private: " + format.YesNo(s.Private),
		"   - Starred by You: " + format.YesNo(s.Starred),
		fmt.Sprintf("   - Total Efforts: %d, Athletes: %d", s.EffortCount, s.AthleteCount),
		fmt.Sprintf("   - Star Count: %d", s.StarCount),
		"   - Created: " + format.LocaleDateIn(s.CreatedAt, loc) + "\n",
	}
	return joinLines(lines)
}
