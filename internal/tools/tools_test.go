package tools

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const athleteJSON = `{"id":1,"resource_state":3,"username":"test","firstname":"Test","lastname":"User","city":"Boulder","state":"CO","country":"USA","sex":"F","premium":false,"summit":true,"created_at":"2024-01-01T00:00:00Z","updated_at":"2024-01-02T00:00:00Z","profile_medium":"https://example.com/m.jpg","profile":"https://example.com/p.jpg","weight":null,"measurement_preference":"meters","shoes":[{"id":"g1","name":"Pegasus 40","primary":true,"distance":12345,"resource_state":2},{"id":"g2","name":"Pegasus 41","primary":false}]}`

func (e *testEnv) serveAthlete(body string) {
	e.serve(map[string]http.HandlerFunc{
		"GET /athlete": func(w http.ResponseWriter, r *http.Request) { writeJSONString(w, body) },
	})
}

func TestGetAthleteShoes(t *testing.T) {
	env := newTestEnv(t)
	env.serveAthlete(athleteJSON)

	res := env.call("get-athlete-shoes", map[string]any{})
	if res.isError {
		t.Fatalf("error: %q", res.texts)
	}
	want := `👟 **Your Strava Shoes** (Total: 2)

1. Pegasus 40 (ID: g1)
   - Distance: 12.35 km
   - Primary: Yes

2. Pegasus 41 (ID: g2)
   - Distance: N/A km
   - Primary: No`
	if res.text(t) != want {
		t.Errorf("shoes =\n%s\nwant\n%s", res.text(t), want)
	}

	t.Setenv("STRAVA_ACCESS_TOKEN", "")
	if res = env.call("get-athlete-shoes", map[string]any{}); !res.isError || !strings.Contains(res.text(t), "STRAVA_ACCESS_TOKEN") {
		t.Errorf("missing token = %q", res.texts)
	}
}

func TestGetAthleteProfile(t *testing.T) {
	env := newTestEnv(t)
	env.serveAthlete(athleteJSON)
	out := env.call("get-athlete-profile", map[string]any{}).text(t)
	want := `👤 **Profile for Test User** (ID: 1)
   - Username: test
   - Location: Boulder, CO, USA
   - Sex: F
   - Weight: N/A
   - Measurement Units: meters
   - Strava Summit Member: Yes
   - Profile Image (Medium): https://example.com/m.jpg
   - Joined Strava: 1/1/2024
   - Last Updated: 1/2/2024`
	if out != want {
		t.Errorf("profile =\n%s\nwant\n%s", out, want)
	}
}

func TestGetRecentActivities(t *testing.T) {
	env := newTestEnv(t)
	env.serve(map[string]http.HandlerFunc{
		"GET /athlete": func(w http.ResponseWriter, r *http.Request) { writeJSONString(w, athleteJSON) },
		"GET /athlete/activities": func(w http.ResponseWriter, r *http.Request) {
			writeJSONString(w, `[{"id":10,"name":"Morning Run","distance":5000.25,"start_date":"2024-12-03T20:02:12Z","type":"Run","sport_type":"Run","moving_time":1500},{"id":11,"name":"Commute","distance":0,"start_date":"2024-12-02T08:00:00Z","type":"Ride","sport_type":"Ride","moving_time":600}]`)
		},
	})
	res := env.call("get-recent-activities", map[string]any{"perPage": 2})
	if res.isError || len(res.texts) != 2 {
		t.Fatalf("recent = %q", res.texts)
	}
	if res.texts[0] != "Run Morning Run (ID: 10) — 5.00 km on 12/3/2024" {
		t.Errorf("item 0 = %q", res.texts[0])
	}
	if res.texts[1] != "Ride Commute (ID: 11) — N/A on 12/2/2024" {
		t.Errorf("item 1 = %q", res.texts[1])
	}
}

func TestGetAllActivitiesFiltersAndPaginates(t *testing.T) {
	env := newTestEnv(t)
	calls := 0
	env.serve(map[string]http.HandlerFunc{
		"GET /athlete/activities": func(w http.ResponseWriter, r *http.Request) {
			calls++
			switch r.URL.Query().Get("page") {
			case "1":
				writeJSONString(w, `[{"id":1234567890,"name":"Test Run","distance":5000,"start_date":"2024-12-03T20:02:12Z","type":"Run","sport_type":"Run","moving_time":4237}]`)
			default:
				writeJSONString(w, `[]`)
			}
		},
	})
	res := env.call("get-all-activities", map[string]any{
		"startDate": "2024-12-03", "endDate": "2024-12-04", "activityTypes": []any{"Run"}, "maxApiCalls": 1,
	})
	out := res.text(t)
	containsAll(t, out, "**Found 1 activities**", "ID: 1234567890", "Run Test Run (ID: 1234567890) - 5.00 km in 1h 10m on",
		"- Total fetched: 1", "- Matching filters: 1", "- API calls: 1", "https://www.strava.com/activities/1234567890")

	// Nothing matching.
	env.serve(map[string]http.HandlerFunc{
		"GET /athlete/activities": func(w http.ResponseWriter, r *http.Request) { writeJSONString(w, `[]`) },
	})
	out = env.call("get-all-activities", map[string]any{}).text(t)
	if !strings.HasPrefix(out, "No activities found matching your criteria.") || !strings.Contains(out, "- Used 1 API calls") {
		t.Errorf("no match = %q", out)
	}

	// maxApiCalls really bounds the number of requests, and the loop stops on
	// a short page.
	calls = 0
	env.serve(map[string]http.HandlerFunc{
		"GET /athlete/activities": func(w http.ResponseWriter, r *http.Request) {
			calls++
			writeJSONString(w, `[{"id":1,"name":"A","distance":1,"start_date":"2024-01-01T00:00:00Z","type":"Run","sport_type":"Run","moving_time":1}]`)
		},
	})
	env.call("get-all-activities", map[string]any{"perPage": 1, "maxApiCalls": 3})
	if calls != 3 {
		t.Errorf("made %d API calls with maxApiCalls=3", calls)
	}

	// Dates and rate limits.
	env.serve(map[string]http.HandlerFunc{
		"GET /athlete/activities": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"message": "Rate Limit Exceeded"})
		},
	})
	res = env.call("get-all-activities", map[string]any{})
	if !res.isError || !strings.Contains(res.text(t), "Rate limit reached") {
		t.Errorf("429 = %q", res.texts)
	}
	if res = env.call("get-all-activities", map[string]any{"startDate": "yesterday"}); !res.isError || !strings.Contains(res.text(t), "Invalid startDate format") {
		t.Errorf("bad date = %q", res.texts)
	}
}

func TestFormatWorkoutFile(t *testing.T) {
	env := newTestEnv(t)
	res := env.call("format-workout-file", map[string]any{
		"workoutText": "- Warm up: 10 min at Zone 2 [Cadence: 90]\n- Interval: 5 min at 105% FTP\n- Recover: 3 min at easy [Notes: relax & breathe \"deeply\"]\nthis line is ignored",
	})
	want := `<workout_file>
    <author>Strava MCP Server</author>
    <name>Generated Workout</name>
    <description>Workout generated based on recent activities</description>
    <sportType>bike</sportType>
    <tags></tags>
    <workout>
        <SteadyState Duration="600" Power="0.75" Cadence="90"/>
        <SteadyState Duration="300" Power="1.05" ShowsPower="1"/>
        <SteadyState Duration="180" Power="0.6" textEvent="relax &amp; breathe &quot;deeply&quot;"/>
    </workout>
</workout_file>`
	if res.isError || res.text(t) != want {
		t.Errorf("zwo =\n%s\nwant\n%s", res.texts, want)
	}
	if res = env.call("format-workout-file", map[string]any{"workoutText": "nothing to parse"}); !res.isError || !strings.Contains(res.text(t), "No valid workout segments") {
		t.Errorf("no segments = %q", res.texts)
	}
}

func TestGetServerVersion(t *testing.T) {
	env := newTestEnv(t)
	out := env.call("get-server-version", map[string]any{}).text(t)
	var v map[string]string
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("version output is not JSON: %v", err)
	}
	if v["name"] != "Strava MCP Server" || v["version"] == "" || v["packageName"] == "" || v["mcpName"] != "io.github.r-huijts/strava-mcp" {
		t.Errorf("version = %v", v)
	}
}

func TestExportRoute(t *testing.T) {
	env := newTestEnv(t)
	res := env.call("export-route-gpx", map[string]any{"routeId": "55"})
	if !res.isError || !strings.Contains(res.text(t), "Missing ROUTE_EXPORT_PATH") {
		t.Errorf("missing export path = %q", res.texts)
	}

	dir := filepath.Join(t.TempDir(), "exports") // created on demand
	t.Setenv("ROUTE_EXPORT_PATH", dir)
	env.serve(map[string]http.HandlerFunc{
		"GET /routes/{id}/export_gpx": func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Accept") == "application/json" {
				t.Errorf("export requests should not ask for JSON")
			}
			_, _ = w.Write([]byte(`<?xml version="1.0"?><gpx/>`))
		},
		"GET /routes/{id}/export_tcx": func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`<tcx/>`)) },
	})
	res = env.call("export-route-gpx", map[string]any{"routeId": "55"})
	if res.isError || !strings.Contains(res.text(t), "✅ Route 55 exported successfully as GPX to: "+filepath.Join(dir, "route-55.gpx")) {
		t.Errorf("export = %q", res.texts)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "route-55.gpx")); err != nil || string(data) != `<?xml version="1.0"?><gpx/>` {
		t.Errorf("file = %q, %v", data, err)
	}
	res = env.call("export-route-tcx", map[string]any{"routeId": "55"})
	if res.isError || !strings.Contains(res.text(t), "as TCX to: "+filepath.Join(dir, "route-55.tcx")) {
		t.Errorf("tcx export = %q", res.texts)
	}

	if res = env.call("export-route-gpx", map[string]any{"routeId": "../../etc/passwd"}); !res.isError || !strings.Contains(res.text(t), "Invalid route ID") {
		t.Errorf("path traversal = %q", res.texts)
	}

	notDir := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(notDir, []byte("x"), 0o600)
	t.Setenv("ROUTE_EXPORT_PATH", notDir)
	if res = env.call("export-route-gpx", map[string]any{"routeId": "55"}); !res.isError || !strings.Contains(res.text(t), "is not a valid directory") {
		t.Errorf("not a directory = %q", res.texts)
	}
}

// TestRestrictedEndpointsExplainThemselves covers what a personal (Standard
// Tier) Strava application sees for segment search and leaderboards: a 401 and
// a 403 for a perfectly valid token. The tools must say what is going on
// rather than report an authorization error that sends the model reconnecting.
func TestRestrictedEndpointsExplainThemselves(t *testing.T) {
	env := newTestEnv(t)
	env.serve(map[string]http.HandlerFunc{
		"GET /athlete": func(w http.ResponseWriter, r *http.Request) { writeJSONString(w, athleteJSON) },
		"GET /segments/explore": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"message": "Authorization Error", "errors": []any{}})
		},
		"GET /segments/7/leaderboard": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusForbidden, map[string]any{"message": "Forbidden", "errors": []any{}})
		},
	})

	res := env.call("explore-segments", map[string]any{"bounds": "40.0,-105.3,40.1,-105.2", "activityType": "riding"})
	if !res.isError {
		t.Errorf("a restricted endpoint is an error")
	}
	containsAll(t, res.text(t), "🔒", "Extended Access Tier", "1 September 2026", "list-starred-segments", "get-segment")
	lacksAll(t, res.text(t), "Connect my Strava account", "reconnect")

	res = env.call("get-segment-leaderboard", map[string]any{"segmentId": 7})
	if !res.isError {
		t.Errorf("a restricted endpoint is an error")
	}
	containsAll(t, res.text(t), "🔒", "403 Forbidden", "Extended Access Tier", "list-segment-efforts")
}

func TestPaceCarriesRoundedSeconds(t *testing.T) {
	// 2.00 km in 16:00 is 8:00 /km; rounding 59.99 s used to print "7:60".
	if got := pace(2000.0 / 960); got != "8:00 /km" {
		t.Errorf("pace(2 km in 16 min) = %s, want 8:00 /km", got)
	}
	if got := pace(3.698); got != "4:30 /km" || strings.Contains(got, ":60") {
		t.Errorf("pace(3.698 m/s) = %s", got)
	}
}
