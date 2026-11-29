package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/format"
	"github.com/r-huijts/strava-mcp/internal/jsonx"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

type getActivityLapsInput struct {
	ID jsonx.NumberOrString `json:"id"`
}

const lapsDescription = `
Retrieves detailed lap data for a specific Strava activity.

Use Cases:
- Get complete lap data including timestamps, speeds, and metrics
- Access raw values for detailed analysis or visualization
- Extract specific lap metrics for comparison or tracking

Parameters:
- id (required): The unique identifier of the Strava activity.

Output Format:
Returns both a human-readable summary and complete JSON data for each lap, including:
1. A text summary with formatted metrics
2. Raw lap data containing all fields from the Strava API:
    - Unique lap ID and indices
    - Timestamps (start_date, start_date_local)
    - Distance and timing metrics
    - Speed metrics (average and max)
    - Performance metrics (heart rate, cadence, power if available)
    - Elevation data
    - Resource state information
    - Activity and athlete references

Notes:
- Requires activity:read scope for public/followers activities, activity:read_all for private activities
- Returns complete data as received from Strava API without omissions
- All numeric values are preserved in their original precision
`

func (d *Deps) registerGetActivityLaps(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-activity-laps", "Get Activity Laps", lapsDescription,
		Object(Required("id", with(OneOf(Number(), String()), Desc("The identifier of the activity to fetch laps for.")))),
		true, true), d.getActivityLaps)
}

func (d *Deps) getActivityLaps(ctx context.Context, _ *mcp.CallToolRequest, in getActivityLapsInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingToken); res != nil {
		return res, nil, nil
	}
	id, ok := in.ID.Digits()
	if !ok {
		return fail(fmt.Sprintf("❌ Invalid activity ID: %s (expected the numeric Strava activity identifier)", in.ID.String())), nil, nil
	}
	laps, raw, err := d.Client.GetActivityLaps(ctx, id)
	if err != nil {
		d.Logger.Error("get-activity-laps failed", "activity_id", id, "error", err)
		return fail("❌ " + notFoundOr(err,
			fmt.Sprintf("Activity with ID %s not found.", id),
			fmt.Sprintf("fetching laps for activity %s", id))), nil, nil
	}
	if len(laps) == 0 {
		return text(fmt.Sprintf("✅ No laps found for activity ID: %s", id)), nil, nil
	}
	d.Logger.Info("fetched laps", "activity_id", id, "count", len(laps))

	summaries := make([]string, 0, len(laps))
	for i := range laps {
		summaries = append(summaries, formatLap(&laps[i]))
	}
	summary := fmt.Sprintf("Activity Laps Summary (ID: %s):\n\n%s", id, strings.Join(summaries, "\n\n"))
	// The raw block is the complete API response, re-indented for reading.
	rawData, err := jsonx.Indent(raw)
	if err != nil {
		rawData = string(raw)
	}
	return texts(summary, "\n\nComplete Lap Data:\n"+rawData), nil, nil
}

// formatLap renders the readable summary of one lap.
func formatLap(l *strava.Lap) string {
	name := l.Name
	if name == "" {
		name = "Unnamed Lap"
	}
	lines := []string{
		fmt.Sprintf("Lap %d: %s", l.LapIndex, name),
		fmt.Sprintf("  Time: %s (Moving: %s)", format.Duration(l.ElapsedTime.Int64()), format.Duration(l.MovingTime.Int64())),
		"  Distance: " + km(l.Distance),
		"  Avg Speed: " + speed2Ptr(l.AverageSpeed),
		"  Max Speed: " + speed2Ptr(l.MaxSpeed),
	}
	if l.TotalElevationGain != nil && *l.TotalElevationGain != 0 {
		lines = append(lines, "  Elevation Gain: "+format.Fixed(*l.TotalElevationGain, 1)+" m")
	}
	if l.AverageHeartrate != nil && *l.AverageHeartrate != 0 {
		lines = append(lines, "  Avg HR: "+format.Fixed(*l.AverageHeartrate, 1)+" bpm")
	}
	if l.MaxHeartrate != nil && *l.MaxHeartrate != 0 {
		lines = append(lines, "  Max HR: "+format.Number(*l.MaxHeartrate)+" bpm")
	}
	if l.AverageCadence != nil && *l.AverageCadence != 0 {
		lines = append(lines, "  Avg Cadence: "+format.Fixed(*l.AverageCadence, 1)+" rpm")
	}
	if l.AverageWatts != nil && *l.AverageWatts != 0 {
		power := "  Avg Power: " + format.Fixed(*l.AverageWatts, 1) + " W"
		if l.DeviceWatts {
			power += " (Sensor)"
		}
		lines = append(lines, power)
	}
	return strings.Join(lines, "\n")
}

// speed2Ptr formats an optional speed in km/h with two decimals ("N/A" when
// absent or zero, as the laps summary did).
func speed2Ptr(mps *float64) string {
	if mps == nil || *mps == 0 {
		return "N/A"
	}
	return format.Fixed(*mps*3.6, 2) + " km/h"
}
