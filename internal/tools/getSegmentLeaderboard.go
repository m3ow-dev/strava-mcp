package tools

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/format"
	"github.com/r-huijts/strava-mcp/internal/jsonx"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

type getSegmentLeaderboardInput struct {
	SegmentID   jsonx.Int  `json:"segmentId"`
	Gender      *string    `json:"gender"`
	AgeGroup    *string    `json:"age_group"`
	WeightClass *string    `json:"weight_class"`
	Following   bool       `json:"following"`
	ClubID      *jsonx.Int `json:"club_id"`
	DateRange   *string    `json:"date_range"`
	PerPage     jsonx.Int  `json:"per_page"`
	Page        jsonx.Int  `json:"page"`
}

var (
	ageGroups     = []string{"0_19", "20_24", "25_34", "35_44", "45_54", "55_64", "65_69", "70_74", "75_plus"}
	weightClasses = []string{"0_54", "55_64", "65_74", "75_84", "85_94", "95_plus"}
	dateRanges    = []string{"this_year", "this_month", "this_week", "today"}
)

// msgLeaderboardRestricted explains a 403 that is not about the athlete: Strava
// serves leaderboards only to applications in its Extended Access Tier.
const msgLeaderboardRestricted = "🔒 Strava does not let this API application read segment leaderboards (403 Forbidden, although the access token is valid). Strava serves leaderboards only to applications in its Extended Access Tier, like segment search since 1 September 2026; an application on the Standard Tier cannot request them.\n\nYour own efforts on a segment are still available through list-segment-efforts."

func (d *Deps) registerGetSegmentLeaderboard(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-segment-leaderboard", "Get Segment Leaderboard",
		"Retrieves the leaderboard for a specific Strava segment. Shows top performances with times, "+
			"power, and heart rate data. Supports filtering by gender, age group, weight class, club, "+
			"date range, and followed athletes.\n\n"+
			"Use this to:\n"+
			"- See top performances on a segment\n"+
			"- Compare your efforts against others\n"+
			"- Filter by demographics or time period\n"+
			"- Check if you have a chance at a top position",
		Object(
			Required("segmentId", Integer(ExclusiveMin(0), Desc("The unique identifier of the segment to fetch the leaderboard for."))),
			Optional("gender", String(Enum("M", "F"), Desc("Filter by gender. M for male, F for female."))),
			Optional("age_group", String(Enum(ageGroups...), Desc("Filter by age group."))),
			Optional("weight_class", String(Enum(weightClasses...), Desc("Filter by weight class in kg."))),
			Optional("following", Boolean(Default(false), Desc("If true, filter to only athletes the authenticated user follows."))),
			Optional("club_id", Integer(Desc("Filter to only athletes in the specified club."))),
			Optional("date_range", String(Enum(dateRanges...), Desc("Filter by date range for efforts."))),
			Optional("per_page", Integer(Min(1), Max(200), Default(10), Desc("Number of entries per page (max 200, default 10)."))),
			Optional("page", Integer(Min(1), Default(1), Desc("Page number for pagination."))),
		),
		true, true), d.getSegmentLeaderboard)
}

func (d *Deps) getSegmentLeaderboard(ctx context.Context, _ *mcp.CallToolRequest, in getSegmentLeaderboardInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingToken); res != nil {
		return res, nil, nil
	}
	segmentID := in.SegmentID.Int64()
	var clubID *int64
	if in.ClubID != nil {
		v := in.ClubID.Int64()
		clubID = &v
	}
	leaderboard, err := d.Client.GetSegmentLeaderboard(ctx, segmentID, strava.LeaderboardParams{
		Gender:      str(in.Gender),
		AgeGroup:    str(in.AgeGroup),
		WeightClass: str(in.WeightClass),
		Following:   in.Following,
		ClubID:      clubID,
		DateRange:   str(in.DateRange),
		PerPage:     int(in.PerPage),
		Page:        int(in.Page),
	})
	if err != nil {
		d.Logger.Error("get-segment-leaderboard failed", "segment_id", segmentID, "error", err)
		if strava.HTTPStatus(err) == http.StatusForbidden && strava.IsAccessRestricted(err) {
			// Not a failure of this request or this account: say so, without
			// the error marker that would suggest retrying.
			return fail(msgLeaderboardRestricted), nil, nil
		}
		var msg string
		switch {
		case strava.IsSubscriptionRequired(err):
			msg = fmt.Sprintf("🔒 Accessing this segment leaderboard (ID: %d) requires a Strava subscription. Please check your subscription status.", segmentID)
		default:
			msg = notFoundOr(err,
				fmt.Sprintf("Segment with ID %d not found.", segmentID),
				fmt.Sprintf("fetching leaderboard for segment %d", segmentID))
		}
		return fail("❌ " + msg), nil, nil
	}
	d.Logger.Info("fetched segment leaderboard", "segment_id", segmentID, "entries", leaderboard.EntryCount)
	return text(formatLeaderboard(leaderboard, segmentID)), nil, nil
}

// formatLeaderboardTime renders seconds as "1h 2m 3s", "5m 25s" or "40s".
func formatLeaderboardTime(seconds float64) string {
	h := math.Floor(seconds / 3600)
	m := math.Floor(math.Mod(seconds, 3600) / 60)
	s := math.Mod(seconds, 60)
	switch {
	case h > 0:
		return fmt.Sprintf("%sh %sm %ss", format.Number(h), format.Number(m), format.Number(s))
	case m > 0:
		return fmt.Sprintf("%sm %ss", format.Number(m), format.Number(s))
	}
	return format.Number(s) + "s"
}

// formatLeaderboard renders a segment leaderboard as a markdown table.
func formatLeaderboard(data *strava.Leaderboard, segmentID int64) string {
	var b strings.Builder
	fmt.Fprintf(&b, "🏆 **Segment Leaderboard** (ID: %d)\n", segmentID)
	fmt.Fprintf(&b, "   Total efforts: %d | Entries shown: %d\n\n", data.EffortCount, len(data.Entries))
	if len(data.Entries) == 0 {
		b.WriteString("   No entries found for the given filters.\n")
		return b.String()
	}
	b.WriteString("| Rank | Athlete | Time | Avg Power | Avg HR |\n")
	b.WriteString("|------|---------|------|-----------|--------|\n")
	for _, e := range data.Entries {
		power, hr := "-", "-"
		if e.AverageWatts != nil && *e.AverageWatts != 0 {
			power = fmt.Sprintf("%dW", int64(format.Round(*e.AverageWatts)))
		}
		if e.AverageHR != nil && *e.AverageHR != 0 {
			hr = fmt.Sprintf("%dbpm", int64(format.Round(*e.AverageHR)))
		}
		fmt.Fprintf(&b, "| %d | %s | %s | %s | %s |\n", e.Rank, e.AthleteName, formatLeaderboardTime(e.ElapsedTime), power, hr)
	}
	return b.String()
}
