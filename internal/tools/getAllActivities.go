package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/m3ow-dev/strava-mcp/internal/format"
	"github.com/m3ow-dev/strava-mcp/internal/jsonx"
	"github.com/m3ow-dev/strava-mcp/internal/strava"
)

type getAllActivitiesInput struct {
	StartDate     string    `json:"startDate"`
	EndDate       string    `json:"endDate"`
	ActivityTypes []string  `json:"activityTypes"`
	SportTypes    []string  `json:"sportTypes"`
	MaxActivities jsonx.Int `json:"maxActivities"`
	MaxApiCalls   jsonx.Int `json:"maxApiCalls"`
	PerPage       jsonx.Int `json:"perPage"`
}

func (d *Deps) registerGetAllActivities(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-all-activities", "Get All Activities",
		"Fetches complete activity history with optional filtering by date range and activity type. Supports pagination to retrieve all activities.",
		Object(
			Optional("startDate", String(Desc("ISO date string for activities after this date (e.g., '2024-01-01')"))),
			Optional("endDate", String(Desc("ISO date string for activities before this date (e.g., '2024-12-31')"))),
			Optional("activityTypes", Array(String(), Desc("Array of activity types to filter (e.g., ['Run', 'Ride'])"))),
			Optional("sportTypes", Array(String(), Desc("Array of sport types for granular filtering (e.g., ['MountainBikeRide', 'TrailRun'])"))),
			Optional("maxActivities", Integer(ExclusiveMin(0), Default(500), Desc("Maximum activities to return after filtering (default: 500)"))),
			Optional("maxApiCalls", Integer(ExclusiveMin(0), Default(10), Desc("Maximum API calls to prevent quota exhaustion (default: 10 = ~2000 activities)"))),
			Optional("perPage", Integer(Min(1), Max(200), Default(200), Desc("Activities per API call (default: 200, max: 200)"))),
		),
		true, true), d.getAllActivities)
}

// parseDate accepts an ISO date ("2024-01-01") or date-time and returns the
// Unix timestamp JavaScript's new Date(s) would produce: a bare date is UTC
// midnight, a date-time without a zone is local time.
func parseDate(s string, loc *time.Location) (int64, error) {
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t.Unix(), nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.Unix(), nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t.Unix(), nil
		}
	}
	return 0, fmt.Errorf("invalid date %q", s)
}

func (d *Deps) getAllActivities(ctx context.Context, _ *mcp.CallToolRequest, in getAllActivitiesInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingTokenPlaceholder); res != nil {
		return res, nil, nil
	}
	maxActivities := clampPositive(in.MaxActivities.Int64(), 500)
	maxApiCalls := clampPositive(in.MaxApiCalls.Int64(), 10)
	perPage := int(clampPositive(in.PerPage.Int64(), 200))
	if perPage > 200 {
		perPage = 200
	}

	var before, after int64
	if in.EndDate != "" {
		ts, err := parseDate(in.EndDate, d.loc())
		if err != nil {
			return fail("❌ Invalid endDate format. Please use ISO date format (e.g., '2024-12-31')."), nil, nil
		}
		before = ts
	}
	if in.StartDate != "" {
		ts, err := parseDate(in.StartDate, d.loc())
		if err != nil {
			return fail("❌ Invalid startDate format. Please use ISO date format (e.g., '2024-01-01')."), nil, nil
		}
		after = ts
	}
	d.Logger.Info("fetching activities",
		"start", orNA(in.StartDate), "end", orNA(in.EndDate),
		"activity_types", strings.Join(in.ActivityTypes, ","), "sport_types", strings.Join(in.SportTypes, ","),
		"max_activities", maxActivities, "max_api_calls", maxApiCalls)

	// Walk the history one page (one API call) at a time so that maxApiCalls
	// really bounds the number of requests.
	var all, matched []strava.Activity
	apiCalls, page := 0, 1
	for apiCalls < int(maxApiCalls) && int64(len(matched)) < maxActivities {
		apiCalls++
		activities, err := d.Client.ListActivities(ctx, page, perPage, before, after)
		if err != nil {
			d.Logger.Error("get-all-activities failed", "page", page, "error", err)
			if strava.IsRateLimited(err) {
				return fail("⚠️ Rate limit reached. Please wait a few minutes before trying again.\n\nStrava API limits: 100 requests per 15 minutes, 1000 per day."), nil, nil
			}
			return fail("❌ API Error: " + err.Error()), nil, nil
		}
		if len(activities) == 0 {
			break
		}
		all = append(all, activities...)
		d.Logger.Info("fetched activities page", "page", page, "fetched", len(all))

		for i := range activities {
			a := &activities[i]
			if len(in.ActivityTypes) > 0 && !containsFold(in.ActivityTypes, a.Type) {
				continue
			}
			if len(in.SportTypes) > 0 && !containsFold(in.SportTypes, a.SportType) {
				continue
			}
			matched = append(matched, *a)
		}
		if len(activities) < perPage {
			break
		}
		// A short pause between pages, as the original server did.
		if err := d.Client.Pause(ctx); err != nil {
			return fail("API Error: " + err.Error()), nil, nil
		}
		page++
	}
	d.Logger.Info("activity fetch complete", "fetched", len(all), "matching", len(matched), "api_calls", apiCalls)

	totalMatching := len(matched)
	if int64(len(matched)) > maxActivities {
		matched = matched[:maxActivities]
	}

	var b strings.Builder
	if len(matched) == 0 {
		fmt.Fprintf(&b, "No activities found matching your criteria.\n\nStatistics:\n- Fetched %d activities\n- %d matched filters\n- Used %d API calls",
			len(all), totalMatching, apiCalls)
		return text(b.String()), nil, nil
	}
	fmt.Fprintf(&b, "**Found %d activities**\n\n", len(matched))
	fmt.Fprintf(&b, "📊 Statistics:\n")
	fmt.Fprintf(&b, "- Total fetched: %d\n", len(all))
	fmt.Fprintf(&b, "- Matching filters: %d\n", totalMatching)
	fmt.Fprintf(&b, "- API calls: %d\n\n", apiCalls)
	if len(matched) < totalMatching {
		fmt.Fprintf(&b, "⚠️ Showing first %d of %d matching activities (limited by maxActivities)\n\n", len(matched), totalMatching)
	}
	b.WriteString("**Activities:**\n")
	summaries := make([]string, 0, len(matched))
	for i := range matched {
		summaries = append(summaries, formatActivitySummary(&matched[i], d.loc()))
	}
	b.WriteString(strings.Join(summaries, "\n"))
	return text(b.String()), nil, nil
}

func clampPositive(v, fallback int64) int64 {
	if v > 0 {
		return v
	}
	return fallback
}

func containsFold(list []string, v string) bool {
	for _, s := range list {
		if strings.EqualFold(s, v) {
			return true
		}
	}
	return false
}

// formatDurationWords renders a duration as "1h 10m", "2m 5s" or "45s".
func formatDurationWords(seconds int64) string {
	h, m, s := seconds/3600, seconds%3600/60, seconds%60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

// formatActivitySummary renders one line (plus its URL) for an activity.
func formatActivitySummary(a *strava.Activity, loc *time.Location) string {
	distance := "N/A"
	if a.Distance != 0 {
		distance = format.Fixed(a.Distance/1000, 2) + " km"
	}
	duration := "N/A"
	if a.MovingTime != 0 {
		duration = formatDurationWords(a.MovingTime.Int64())
	}
	kind := a.SportType
	if kind == "" {
		kind = a.Type
	}
	if kind == "" {
		kind = "Unknown"
	}
	return fmt.Sprintf("%s %s (ID: %d) - %s in %s on %s\n   URL: https://www.strava.com/activities/%d",
		kind, a.Name, a.ID, distance, duration, format.LocaleDateIn(a.StartDate, loc), a.ID)
}
