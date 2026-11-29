package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/format"
	"github.com/r-huijts/strava-mcp/internal/jsonx"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

type listSegmentEffortsInput struct {
	SegmentID      jsonx.Int `json:"segmentId"`
	StartDateLocal *string   `json:"startDateLocal"`
	EndDateLocal   *string   `json:"endDateLocal"`
	PerPage        jsonx.Int `json:"perPage"`
}

func (d *Deps) registerListSegmentEfforts(s *mcp.Server) {
	mcp.AddTool(s, newTool("list-segment-efforts", "List Segment Efforts",
		"Lists the authenticated athlete's efforts on a specific segment, optionally filtering by date.",
		Object(
			Required("segmentId", Integer(ExclusiveMin(0), Desc("The ID of the segment for which to list efforts."))),
			Optional("startDateLocal", String(Desc("Filter efforts starting after this ISO 8601 date-time (optional)."))),
			Optional("endDateLocal", String(Desc("Filter efforts ending before this ISO 8601 date-time (optional)."))),
			Optional("perPage", Integer(Min(1), Max(200), Default(30),
				Desc("Number of efforts to return per page (default: 30, max: 200)."))),
		),
		true, true), d.listSegmentEfforts)
}

func (d *Deps) listSegmentEfforts(ctx context.Context, _ *mcp.CallToolRequest, in listSegmentEffortsInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingToken); res != nil {
		return res, nil, nil
	}
	segmentID := in.SegmentID.Int64()

	// z.string().datetime(): an ISO 8601 timestamp with a timezone.
	params := strava.SegmentEffortsParams{StartDateLocal: str(in.StartDateLocal), EndDateLocal: str(in.EndDateLocal), PerPage: int(in.PerPage)}
	for field, value := range map[string]string{"start date": params.StartDateLocal, "end date": params.EndDateLocal} {
		if value != "" && !isDateTime(value) {
			return fail(fmt.Sprintf("❌ Input Error: Invalid %s format. Use ISO 8601.", field)), nil, nil
		}
	}

	efforts, err := d.Client.ListSegmentEfforts(ctx, segmentID, params)
	if err != nil {
		d.Logger.Error("list-segment-efforts failed", "segment_id", segmentID, "error", err)
		var msg string
		switch {
		case strava.IsSubscriptionRequired(err):
			msg = "🔒 Accessing segment efforts requires a Strava subscription. Please check your subscription status."
		default:
			msg = notFoundOr(err,
				fmt.Sprintf("Segment with ID %d not found (when listing efforts).", segmentID),
				fmt.Sprintf("listing efforts for segment %d", segmentID))
		}
		return fail("❌ " + msg), nil, nil
	}
	if len(efforts) == 0 {
		return text(fmt.Sprintf("No efforts found for segment %d matching the criteria.", segmentID)), nil, nil
	}
	d.Logger.Info("fetched segment efforts", "segment_id", segmentID, "count", len(efforts))

	summaries := make([]string, 0, len(efforts))
	for _, e := range efforts {
		s := fmt.Sprintf("⏱️ Effort ID: %d (%s) | Time: %s (Moving), %s (Elapsed) | Dist: %s",
			e.ID, format.LocalDate(e.StartDateLocal),
			format.Duration(e.MovingTime.Int64()), format.Duration(e.ElapsedTime.Int64()), km(e.Distance))
		if e.PRRank != nil {
			s += fmt.Sprintf(" | PR Rank: %d", *e.PRRank)
		}
		if e.KOMRank != nil {
			s += fmt.Sprintf(" | KOM Rank: %d", *e.KOMRank)
		}
		summaries = append(summaries, s)
	}
	return text(fmt.Sprintf("**Segment %d Efforts:**\n\n%s", segmentID, strings.Join(summaries, "\n"))), nil, nil
}

// isDateTime reports whether s is an ISO 8601 date-time with a timezone.
func isDateTime(s string) bool {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}
