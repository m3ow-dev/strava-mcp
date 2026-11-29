package tools

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/m3ow-dev/strava-mcp/internal/strava"
)

const mockLeaderboard = `{"effort_count":1500,"entry_count":3,"entries":[
	{"athlete_name":"Alice","elapsed_time":325,"moving_time":320,"start_date":"2024-06-01T10:00:00Z","rank":1,"average_watts":280,"average_hr":172},
	{"athlete_name":"Bob","elapsed_time":340,"moving_time":335,"start_date":"2024-05-15T09:00:00Z","rank":2,"average_watts":260,"average_hr":168},
	{"athlete_name":"Charlie","elapsed_time":3720,"moving_time":3700,"start_date":"2024-04-20T08:00:00Z","rank":3}
]}`

func TestFormatLeaderboard(t *testing.T) {
	w, hr := 280.0, 172.0
	board := &strava.Leaderboard{EffortCount: 1500, EntryCount: 3, Entries: []strava.LeaderboardEntry{
		{AthleteName: "Alice", ElapsedTime: 325, Rank: 1, AverageWatts: &w, AverageHR: &hr},
		{AthleteName: "Bob", ElapsedTime: 340, Rank: 2},
		{AthleteName: "Charlie", ElapsedTime: 3720, Rank: 3},
	}}
	out := formatLeaderboard(board, 12345)
	want := `🏆 **Segment Leaderboard** (ID: 12345)
   Total efforts: 1500 | Entries shown: 3

| Rank | Athlete | Time | Avg Power | Avg HR |
|------|---------|------|-----------|--------|
| 1 | Alice | 5m 25s | 280W | 172bpm |
| 2 | Bob | 5m 40s | - | - |
| 3 | Charlie | 1h 2m 0s | - | - |
`
	if out != want {
		t.Errorf("leaderboard =\n%s\nwant\n%s", out, want)
	}

	empty := &strava.Leaderboard{Entries: []strava.LeaderboardEntry{}}
	if out := formatLeaderboard(empty, 99); !strings.Contains(out, "No entries found") || strings.Contains(out, "| Rank |") {
		t.Errorf("empty leaderboard =\n%s", out)
	}
}

func TestSegmentLeaderboardTool(t *testing.T) {
	env := newTestEnv(t)

	t.Setenv("STRAVA_ACCESS_TOKEN", "")
	res := env.call("get-segment-leaderboard", map[string]any{"segmentId": 1})
	if !res.isError || !strings.Contains(res.text(t), "Missing Strava access token") {
		t.Errorf("no token = %q", res.texts)
	}
	t.Setenv("STRAVA_ACCESS_TOKEN", testToken)

	var query string
	env.serve(map[string]http.HandlerFunc{
		"GET /segments/{id}/leaderboard": func(w http.ResponseWriter, r *http.Request) {
			query = r.URL.RawQuery
			writeJSONString(w, mockLeaderboard)
		},
	})
	res = env.call("get-segment-leaderboard", map[string]any{"segmentId": 12345})
	if res.isError {
		t.Fatalf("error: %q", res.texts)
	}
	containsAll(t, res.text(t), "Segment Leaderboard", "Alice")
	// Defaults: per_page=10, page=1, no "following" filter.
	if query != "page=1&per_page=10" {
		t.Errorf("query = %s", query)
	}

	env.call("get-segment-leaderboard", map[string]any{"segmentId": 100, "gender": "F", "age_group": "25_34", "per_page": 20, "page": 2})
	if query != "age_group=25_34&gender=F&page=2&per_page=20" {
		t.Errorf("query = %s", query)
	}
	env.call("get-segment-leaderboard", map[string]any{"segmentId": 100, "following": true, "club_id": 7, "date_range": "this_month", "weight_class": "75_84"})
	if query != "club_id=7&date_range=this_month&following=true&page=1&per_page=10&weight_class=75_84" {
		t.Errorf("query = %s", query)
	}

	env.serve(map[string]http.HandlerFunc{
		"GET /segments/{id}/leaderboard": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusNotFound, map[string]any{"message": "Record Not Found"})
		},
	})
	res = env.call("get-segment-leaderboard", map[string]any{"segmentId": 99999})
	if !res.isError || !strings.Contains(res.text(t), "not found") {
		t.Errorf("404 = %q", res.texts)
	}

	env.serve(map[string]http.HandlerFunc{
		"GET /segments/{id}/leaderboard": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusPaymentRequired, map[string]any{"message": "Payment Required"})
		},
	})
	res = env.call("get-segment-leaderboard", map[string]any{"segmentId": 12345})
	if !res.isError || !strings.Contains(res.text(t), "requires a Strava subscription") {
		t.Errorf("402 = %q", res.texts)
	}

	if res = env.call("get-segment-leaderboard", map[string]any{"segmentId": 1, "age_group": "99_plus"}); !res.isError {
		t.Errorf("schema should reject an unknown age group")
	}
	if res = env.call("get-segment-leaderboard", map[string]any{"segmentId": -1}); !res.isError {
		t.Errorf("schema should reject a negative segment id")
	}
}

func TestLeaderboardTableShape(t *testing.T) {
	w := 280.0
	board := &strava.Leaderboard{Entries: []strava.LeaderboardEntry{{AthleteName: "A", ElapsedTime: 1, Rank: 1, AverageWatts: &w}}}
	rows := regexp.MustCompile(`(?m)^\| 1 \| A \| 1s \| 280W \| - \|$`).FindString(formatLeaderboard(board, 1))
	if rows == "" {
		t.Errorf("row shape mismatch:\n%s", formatLeaderboard(board, 1))
	}
}
