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

type getAthleteStatsInput struct {
	AthleteID jsonx.Int `json:"athleteId"`
}

func (d *Deps) registerGetAthleteStats(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-athlete-stats", "Get Athlete Stats",
		"Fetches the activity statistics (recent, YTD, all-time) for a specific athlete using their ID. Requires the athleteId obtained from the get-athlete-profile tool.",
		Object(Required("athleteId", Integer(ExclusiveMin(0),
			Desc("The unique identifier of the athlete to fetch stats for. Obtain this ID first by calling the get-athlete-profile tool.")))),
		true, true), d.getAthleteStats)
}

func (d *Deps) getAthleteStats(ctx context.Context, _ *mcp.CallToolRequest, in getAthleteStatsInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingToken); res != nil {
		return res, nil, nil
	}
	athleteID := in.AthleteID.Int64()
	stats, err := d.Client.GetAthleteStats(ctx, athleteID)
	if err != nil {
		d.Logger.Error("get-athlete-stats failed", "athlete_id", athleteID, "error", err)
		return fail("❌ " + notFoundOr(err,
			fmt.Sprintf("Athlete with ID %d not found (when fetching stats).", athleteID),
			fmt.Sprintf("fetching stats for athlete %d", athleteID))), nil, nil
	}
	return text(formatStats(stats)), nil, nil
}

// statUnit is the unit a stat is rendered in.
type statUnit string

const (
	unitKM  statUnit = "km"
	unitM   statUnit = "m"
	unitHrs statUnit = "hrs"
)

// formatStat renders one stat; nil renders as "N/A".
func formatStat(value *float64, unit statUnit) string {
	if value == nil {
		return "N/A"
	}
	switch unit {
	case unitKM:
		return format.Fixed(*value/1000, 2) + " km"
	case unitM:
		return format.Rounded(*value) + " m"
	case unitHrs:
		return format.Fixed(*value/3600, 1) + " hrs"
	}
	return format.Number(*value) + " " + string(unit)
}

// statLine renders "   - Label: value [ (N activities)] [ / X hours]".
func statLine(label string, total *float64, unit statUnit, count *jsonx.Int, movingSeconds *jsonx.Int) string {
	line := fmt.Sprintf("   - %s: %s", label, formatStat(total, unit))
	if count != nil {
		line += fmt.Sprintf(" (%d activities)", *count)
	}
	if movingSeconds != nil {
		moving := float64(*movingSeconds)
		line += fmt.Sprintf(" / %s hours", formatStat(&moving, unitHrs))
	}
	return line
}

func f(v float64) *float64     { return &v }
func i(v jsonx.Int) *jsonx.Int { return &v }

// formatStats renders the athlete's statistics, biggest feats first and then
// rides, runs and swims for the recent, year-to-date and all-time periods.
func formatStats(stats *strava.Stats) string {
	var b strings.Builder
	b.WriteString("📊 **Your Strava Stats:**\n")
	if stats.BiggestRideDistance != nil {
		b.WriteString(statLine("Biggest Ride Distance", stats.BiggestRideDistance, unitKM, nil, nil) + "\n")
	}
	if stats.BiggestClimbElevationGain != nil {
		b.WriteString(statLine("Biggest Climb Elevation Gain", stats.BiggestClimbElevationGain, unitM, nil, nil) + "\n")
	}

	periods := []struct{ prefix, label string }{
		{"recent", "*Recent %s (last 4 weeks):*"},
		{"ytd", "*Year-to-Date %s:*"},
		{"all", "*All-Time %s:*"},
	}
	types := []struct{ key, label string }{
		{"ride", "Rides"},
		{"run", "Runs"},
		{"swim", "Swims"},
	}
	for _, t := range types {
		fmt.Fprintf(&b, "\n**%s:**\n", t.label)
		for _, p := range periods {
			totals := stats.Totals(p.prefix, t.key)
			fmt.Fprintf(&b, p.label+"\n", t.label)
			b.WriteString(statLine("Distance", f(totals.Distance), unitKM, i(totals.Count), i(totals.MovingTime)) + "\n")
			b.WriteString(statLine("Elevation Gain", f(totals.ElevationGain), unitM, nil, nil) + "\n")
		}
	}
	return b.String()
}
