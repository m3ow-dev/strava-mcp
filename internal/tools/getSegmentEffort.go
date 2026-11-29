package tools

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/m3ow-dev/strava-mcp/internal/format"
	"github.com/m3ow-dev/strava-mcp/internal/jsonx"
	"github.com/m3ow-dev/strava-mcp/internal/strava"
)

type getSegmentEffortInput struct {
	EffortID jsonx.Int `json:"effortId"`
}

func (d *Deps) registerGetSegmentEffort(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-segment-effort", "Get Segment Effort",
		"Fetches detailed information about a specific segment effort using its ID.",
		Object(Required("effortId", Integer(ExclusiveMin(0), Desc("The unique identifier of the segment effort to fetch.")))),
		true, true), d.getSegmentEffort)
}

func (d *Deps) getSegmentEffort(ctx context.Context, _ *mcp.CallToolRequest, in getSegmentEffortInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingToken); res != nil {
		return res, nil, nil
	}
	effortID := in.EffortID.Int64()
	effort, err := d.Client.GetSegmentEffort(ctx, effortID)
	if err != nil {
		d.Logger.Error("get-segment-effort failed", "effort_id", effortID, "error", err)
		var msg string
		switch {
		case strava.IsSubscriptionRequired(err):
			msg = fmt.Sprintf("🔒 Accessing this segment effort (ID: %d) requires a Strava subscription. Please check your subscription status.", effortID)
		default:
			msg = notFoundOr(err,
				fmt.Sprintf("Segment effort with ID %d not found.", effortID),
				fmt.Sprintf("fetching segment effort %d", effortID))
		}
		return fail("❌ " + msg), nil, nil
	}
	d.Logger.Info("fetched segment effort", "effort_id", effortID)
	return text(formatSegmentEffort(effort)), nil, nil
}

// formatSegmentEffort renders one effort in metric units.
func formatSegmentEffort(e *strava.SegmentEffort) string {
	lines := []string{
		fmt.Sprintf("⏱️ **Segment Effort: %s** (ID: %d)", e.Name, e.ID),
		fmt.Sprintf("   - Activity ID: %d, Athlete ID: %d", e.Activity.ID, e.Athlete.ID),
		fmt.Sprintf("   - Segment ID: %d", e.Segment.ID),
		"   - Date: " + format.LocalDateTime(e.StartDateLocal),
		fmt.Sprintf("   - Moving Time: %s, Elapsed Time: %s", format.Duration(e.MovingTime.Int64()), format.Duration(e.ElapsedTime.Int64())),
		"   - Distance: " + km(e.Distance),
	}
	if e.AverageCadence != nil {
		lines = append(lines, "   - Avg Cadence: "+format.Fixed(*e.AverageCadence, 1))
	}
	if e.AverageWatts != nil {
		lines = append(lines, "   - Avg Watts: "+format.Fixed(*e.AverageWatts, 1))
	}
	if e.AverageHeartrate != nil {
		lines = append(lines, "   - Avg Heart Rate: "+format.Fixed(*e.AverageHeartrate, 1)+" bpm")
	}
	if e.MaxHeartrate != nil {
		lines = append(lines, "   - Max Heart Rate: "+format.Fixed(*e.MaxHeartrate, 0)+" bpm")
	}
	if e.KOMRank != nil {
		lines = append(lines, fmt.Sprintf("   - KOM Rank: %d", *e.KOMRank))
	}
	if e.PRRank != nil {
		lines = append(lines, fmt.Sprintf("   - PR Rank: %d", *e.PRRank))
	}
	lines = append(lines, "   - Hidden: "+format.YesNo(e.Hidden)+"\n")
	return joinLines(lines)
}
