package tools

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/format"
	"github.com/r-huijts/strava-mcp/internal/jsonx"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

type getActivityDetailsInput struct {
	ActivityID jsonx.Int `json:"activityId"`
}

func (d *Deps) registerGetActivityDetails(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-activity-details", "Get Activity Details",
		"Fetches detailed information about a specific activity using its ID.",
		Object(Required("activityId", Integer(ExclusiveMin(0), Desc("The unique identifier of the activity to fetch details for.")))),
		true, true), d.getActivityDetails)
}

func (d *Deps) getActivityDetails(ctx context.Context, _ *mcp.CallToolRequest, in getActivityDetailsInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingToken); res != nil {
		return res, nil, nil
	}
	activityID := in.ActivityID.Int64()
	activity, err := d.Client.GetActivityByID(ctx, activityID)
	if err != nil {
		d.Logger.Error("get-activity-details failed", "activity_id", activityID, "error", err)
		return fail("❌ " + notFoundOr(err,
			fmt.Sprintf("Activity with ID %d not found.", activityID),
			fmt.Sprintf("fetching activity details for ID %d", activityID))), nil, nil
	}
	d.Logger.Info("fetched activity", "activity_id", activityID)
	return text(formatActivityDetails(activity)), nil, nil
}

func durationPtr(seconds *jsonx.Int) string {
	if seconds == nil {
		return "N/A"
	}
	return format.Duration(seconds.Int64())
}

// formatActivityDetails renders one activity in metric units.
func formatActivityDetails(a *strava.DetailedActivity) string {
	lines := []string{
		fmt.Sprintf("🏃 **%s** (ID: %d)", a.Name, a.ID),
		fmt.Sprintf("   - Type: %s (%s)", a.Type, a.SportType),
		"   - Date: " + format.LocalDateTime(a.StartDateLocal),
		fmt.Sprintf("   - Moving Time: %s, Elapsed Time: %s", durationPtr(a.MovingTime), format.Duration(a.ElapsedTime.Int64())),
	}
	if a.Distance != nil {
		lines = append(lines, "   - Distance: "+km(*a.Distance))
	}
	if a.TotalElevationGain != nil {
		lines = append(lines, "   - Elevation Gain: "+elevation(*a.TotalElevationGain))
	}
	if a.AverageSpeed != nil {
		line := "   - Average Speed: " + speed(*a.AverageSpeed)
		if a.Type == "Run" {
			line += " (Pace: " + pace(*a.AverageSpeed) + ")"
		}
		lines = append(lines, line)
	}
	if a.MaxSpeed != nil {
		lines = append(lines, "   - Max Speed: "+speed(*a.MaxSpeed))
	}
	if a.AverageCadence != nil {
		lines = append(lines, "   - Avg Cadence: "+format.Fixed(*a.AverageCadence, 1))
	}
	if a.AverageWatts != nil {
		lines = append(lines, "   - Avg Watts: "+format.Fixed(*a.AverageWatts, 1))
	}
	if a.AverageHeartrate != nil {
		lines = append(lines, "   - Avg Heart Rate: "+format.Fixed(*a.AverageHeartrate, 1)+" bpm")
	}
	if a.MaxHeartrate != nil {
		lines = append(lines, "   - Max Heart Rate: "+format.Fixed(*a.MaxHeartrate, 0)+" bpm")
	}
	if a.Calories != nil {
		lines = append(lines, "   - Calories: "+format.Fixed(*a.Calories, 0))
	}
	if a.Description != nil && *a.Description != "" {
		lines = append(lines, "   - Description: "+*a.Description)
	}
	if a.Gear != nil {
		lines = append(lines, "   - Gear: "+a.Gear.Name)
	}
	if a.PerceivedExertion != nil && *a.PerceivedExertion != 0 {
		lines = append(lines, "   - perceived exertion: "+format.Number(*a.PerceivedExertion))
	}
	if a.SufferScore != nil && *a.SufferScore != 0 {
		lines = append(lines, "   - Relative effort (Training Impulse): "+format.Number(*a.SufferScore))
	}
	// Every line of the original template ended with a newline, the last one included.
	return joinLines(lines) + "\n"
}
