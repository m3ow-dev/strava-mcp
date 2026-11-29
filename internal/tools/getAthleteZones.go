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

func (d *Deps) registerGetAthleteZones(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-athlete-zones", "Get Athlete Zones",
		"Retrieves the authenticated athlete's configured heart rate and power zones.\n\nOutput includes both a formatted summary and the raw JSON data.",
		Object(), true, true), d.getAthleteZones)
}

func (d *Deps) getAthleteZones(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingToken); res != nil {
		return res, nil, nil
	}
	zones, raw, err := d.Client.GetAthleteZones(ctx)
	if err != nil {
		d.Logger.Error("get-athlete-zones failed", "error", err)
		var msg string
		switch {
		case strava.IsForbidden(err):
			// The endpoint needs profile:read_all.
			msg = "🔒 Access denied. This tool requires 'profile:read_all' permission. Please re-authorize with the correct scope."
		case strava.IsSubscriptionRequired(err):
			msg = fmt.Sprintf("🔒 Accessing zones might require a Strava subscription. Details: %s", err)
		default:
			msg = fmt.Sprintf("An unexpected error occurred while fetching athlete zones. Details: %s", err)
		}
		return fail("❌ " + msg), nil, nil
	}
	d.Logger.Info("fetched athlete zones")

	rawData, err := jsonx.Indent(raw)
	if err != nil {
		rawData = string(raw)
	}
	return texts(formatAthleteZones(zones), "\n\nRaw Athlete Zone Data:\n"+rawData), nil, nil
}

// formatZoneRange renders "min - max" or "min+" when the zone is open-ended.
func formatZoneRange(z strava.Zone) string {
	if z.Max != nil && *z.Max != 0 {
		return fmt.Sprintf("%s - %s", format.Number(z.Min), format.Number(*z.Max))
	}
	return format.Number(z.Min) + "+"
}

// formatDistribution renders the time spent in each zone of a set.
func formatDistribution(buckets []strava.DistributionBucket) string {
	if len(buckets) == 0 {
		return "  Distribution data not available."
	}
	lines := make([]string, 0, len(buckets))
	for _, b := range buckets {
		max := format.Number(b.Max)
		if b.Max == -1 {
			max = "∞"
		}
		lines = append(lines, fmt.Sprintf("  - %s-%s: %s", format.Number(b.Min), max, format.Duration(b.Time.Int64())))
	}
	return strings.Join(lines, "\n")
}

// formatAthleteZones renders the heart-rate and power zones of an athlete.
func formatAthleteZones(z *strava.Zones) string {
	var b strings.Builder
	b.WriteString("**Athlete Zones:**\n")

	if hr := z.HeartRate; hr != nil {
		b.WriteString("\n❤️ **Heart Rate Zones**\n")
		fmt.Fprintf(&b, "   Custom Zones: %s\n", format.YesNo(hr.CustomZones))
		for i, zone := range hr.Zones {
			fmt.Fprintf(&b, "   Zone %d: %s bpm\n", i+1, formatZoneRange(zone))
		}
		if hr.DistributionBuckets != nil {
			b.WriteString("   Time Distribution:\n" + formatDistribution(*hr.DistributionBuckets) + "\n")
		}
	} else {
		b.WriteString("\n❤️ Heart Rate Zones: Not configured\n")
	}

	if p := z.Power; p != nil {
		b.WriteString("\n⚡ **Power Zones**\n")
		for i, zone := range p.Zones {
			fmt.Fprintf(&b, "   Zone %d: %s W\n", i+1, formatZoneRange(zone))
		}
		if p.DistributionBuckets != nil {
			b.WriteString("   Time Distribution:\n" + formatDistribution(*p.DistributionBuckets) + "\n")
		}
	} else {
		b.WriteString("\n⚡ Power Zones: Not configured\n")
	}
	return b.String()
}
