package tools

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/r-huijts/strava-mcp/internal/strava"
)

// serveStreams makes the fake API answer any streams request with streams.
func (e *testEnv) serveStreams(streams string) {
	e.serve(map[string]http.HandlerFunc{
		"GET /activities/{id}/streams/{types}": func(w http.ResponseWriter, r *http.Request) {
			writeJSONString(w, streams)
		},
	})
}

func TestStreamsDefaultFormatIsCompact(t *testing.T) {
	env := newTestEnv(t)
	env.serveStreams(streamPayload([]strava.Stream{
		mockStream("time", rangeFloats(3)),
		mockStream("heartrate", []any{120.0, 125.0, 130.0}),
	}))
	res := env.call("get-activity-streams", map[string]any{"id": 123})
	if res.isError {
		t.Fatalf("unexpected error: %q", res.texts)
	}
	parsed := decodeJSON(t, res.text(t))
	meta := parsed["metadata"].(map[string]any)
	if meta["format"] != "compact" || meta["total_points"] != float64(3) || meta["points_per_page"] != float64(100) {
		t.Errorf("metadata = %v", meta)
	}
	if meta["downsampled"] != nil {
		t.Errorf("not downsampled, but metadata says %v", meta["downsampled"])
	}
	data := parsed["data"].(map[string]any)
	if fmt.Sprint(data["time"]) != "[0 1 2]" || fmt.Sprint(data["heartrate"]) != "[120 125 130]" {
		t.Errorf("data = %v", data)
	}
	if units := meta["units"].(map[string]any); units["heartrate"] != "beats_per_minute" {
		t.Errorf("units = %v", units)
	}
}

func TestStreamsVerboseFormat(t *testing.T) {
	env := newTestEnv(t)
	env.serveStreams(streamPayload([]strava.Stream{
		mockStream("time", []any{0.0, 1.0}),
		mockStream("distance", []any{0.0, 1000.0}),
	}))
	res := env.call("get-activity-streams", map[string]any{"id": 123, "format": "verbose"})
	parsed := decodeJSON(t, res.text(t))
	meta := parsed["metadata"].(map[string]any)
	data := parsed["data"].(map[string]any)
	time0 := data["time"].([]any)[0].(map[string]any)
	dist0 := data["distance"].([]any)[0].(map[string]any)
	if meta["format"] != "verbose" || time0["seconds_from_start"] != 0.0 || time0["formatted"] == nil ||
		dist0["meters"] != 0.0 || dist0["kilometers"] != 0.0 {
		t.Errorf("verbose output = %v", parsed)
	}
	if !strings.Contains(res.text(t), "\n  \"metadata\"") {
		t.Errorf("verbose output should be indented:\n%s", res.text(t))
	}
	if parsed["statistics"] == nil || parsed["data"] == nil {
		t.Errorf("legacy structure missing: %v", parsed)
	}
}

// TestStreamsCompactIsSmallerThanVerbose ports the e2e size comparison.
func TestStreamsCompactIsSmallerThanVerbose(t *testing.T) {
	env := newTestEnv(t)
	var streams []strava.Stream
	for _, typ := range []string{"time", "distance", "heartrate", "cadence", "watts"} {
		data := make([]any, 1000)
		for i := range data {
			data[i] = float64(i) * 1.5
		}
		streams = append(streams, mockStream(typ, data))
	}
	env.serveStreams(streamPayload(streams))
	compact := env.call("get-activity-streams", map[string]any{"id": 1, "format": "compact"}).text(t)
	verbose := env.call("get-activity-streams", map[string]any{"id": 1, "format": "verbose"}).text(t)
	if len(compact) >= len(verbose)/2 {
		t.Errorf("compact (%d bytes) should be less than half of verbose (%d bytes)", len(compact), len(verbose))
	}
	pc, pv := decodeJSON(t, compact), decodeJSON(t, verbose)
	cs, vs := pc["statistics"].(map[string]any), pv["statistics"].(map[string]any)
	if fmt.Sprint(cs["heartrate"]) != fmt.Sprint(vs["heartrate"]) {
		t.Errorf("statistics differ between formats")
	}
}

func TestStreamsChunking(t *testing.T) {
	env := newTestEnv(t)
	large := rangeFloats(5000)
	env.serveStreams(streamPayload([]strava.Stream{
		mockStream("time", large), mockStream("heartrate", large), mockStream("watts", large),
	}))
	res := env.call("get-activity-streams", map[string]any{"id": 123, "points_per_page": -1})
	if res.isError || len(res.texts) <= 1 {
		t.Fatalf("expected several messages, got %d (error=%v)", len(res.texts), res.isError)
	}
	total, covered := 0, sumPointRanges(res.texts[1:])
	for i, msg := range res.texts {
		if i > 0 && len(msg) >= 100*1024 {
			t.Errorf("chunk %d is %d bytes", i, len(msg))
		}
	}
	total = covered
	if total != 5000 {
		t.Errorf("chunks cover %d points, want 5000", total)
	}

	first := decodeJSON(t, firstMessageJSON(res.texts[0]))
	meta := first["metadata"].(map[string]any)
	if meta["total_points"] != float64(5000) || meta["total_chunks"] == nil || meta["chunk_size"] == nil || meta["total_chunks"] == float64(0) {
		t.Errorf("chunk metadata = %v", meta)
	}
	// A single-stream activity: 1000 points, boundaries tile exactly.
	env.serveStreams(streamPayload([]strava.Stream{mockStream("time", rangeFloats(1000))}))
	res = env.call("get-activity-streams", map[string]any{"id": 123, "points_per_page": -1})
	if total := sumPointRanges(res.texts[1:]); total != 1000 {
		t.Errorf("chunks cover %d points, want 1000", total)
	}
}

func TestStreamsPagination(t *testing.T) {
	env := newTestEnv(t)
	env.serveStreams(streamPayload([]strava.Stream{mockStream("time", rangeFloats(500))}))
	p1 := decodeJSON(t, env.call("get-activity-streams", map[string]any{"id": 1, "page": 1, "points_per_page": 100}).text(t))
	p2 := decodeJSON(t, env.call("get-activity-streams", map[string]any{"id": 1, "page": 2, "points_per_page": 100}).text(t))
	m1 := p1["metadata"].(map[string]any)
	if m1["current_page"] != 1.0 || m1["total_pages"] != 5.0 || m1["points_in_page"] != 100.0 {
		t.Errorf("page 1 metadata = %v", m1)
	}
	if t1 := p1["data"].(map[string]any)["time"].([]any); len(t1) != 100 || t1[0] != 0.0 || t1[99] != 99.0 {
		t.Errorf("page 1 data = %v", t1[:3])
	}
	if t2 := p2["data"].(map[string]any)["time"].([]any); len(t2) != 100 || t2[0] != 100.0 || t2[99] != 199.0 {
		t.Errorf("page 2 data = %v", t2[:3])
	}
	bad := env.call("get-activity-streams", map[string]any{"id": 1, "page": 6})
	if !bad.isError || !strings.Contains(bad.text(t), "Invalid page number") {
		t.Errorf("page 6 of 5 = %q", bad.texts)
	}
	zero := env.call("get-activity-streams", map[string]any{"id": 1, "points_per_page": 0})
	if !zero.isError {
		t.Errorf("points_per_page 0 should be rejected")
	}
}

func TestStreamsMaxPoints(t *testing.T) {
	env := newTestEnv(t)
	env.serveStreams(streamPayload([]strava.Stream{mockStream("heartrate", linear(5000, 0))}))
	parsed := decodeJSON(t, env.call("get-activity-streams", map[string]any{"id": 123, "max_points": 500}).text(t))
	meta := parsed["metadata"].(map[string]any)
	if meta["total_points"].(float64) > 500 || meta["downsampled"] != true || meta["original_points"] != float64(5000) {
		t.Errorf("metadata = %v", meta)
	}

	// Data integrity: first and last points survive, within max_points.
	env.serveStreams(streamPayload([]strava.Stream{mockStream("heartrate", linear(1000, 120))}))
	parsed = decodeJSON(t, env.call("get-activity-streams", map[string]any{"id": 123, "max_points": 100}).text(t))
	data := parsed["data"].(map[string]any)["heartrate"].([]any)
	if len(data) > 100 || data[0] != 120.0 || data[len(data)-1] != 1119.0 {
		t.Errorf("downsampled data = %d items, first %v last %v", len(data), data[0], data[len(data)-1])
	}
}

func TestStreamsSummaryOnly(t *testing.T) {
	env := newTestEnv(t)
	hr := linear(500, 120)
	env.serveStreams(streamPayload([]strava.Stream{
		mockStream("heartrate", hr), mockStream("watts", []any{200.0, 220.0, 240.0, 260.0, 280.0}),
	}))
	parsed := decodeJSON(t, env.call("get-activity-streams", map[string]any{"id": 123, "summary_only": true}).text(t))
	if parsed["data"] != nil {
		t.Errorf("summary_only must not include data: %v", parsed["data"])
	}
	types := parsed["metadata"].(map[string]any)["available_types"].([]any)
	if len(types) != 2 || types[0] != "heartrate" || types[1] != "watts" {
		t.Errorf("available_types = %v", types)
	}
	stats := parsed["statistics"].(map[string]any)["heartrate"].(map[string]any)
	if stats["total_points"] != 500.0 || stats["min"] != 120.0 || stats["max"] != 619.0 {
		t.Errorf("heartrate stats = %v", stats)
	}

	// Statistics are identical to the non-summary version, and computed on the
	// original data even when downsampling is requested.
	summary := env.call("get-activity-streams", map[string]any{"id": 123, "summary_only": true, "max_points": 50}).text(t)
	full := env.call("get-activity-streams", map[string]any{"id": 123}).text(t)
	ss := decodeJSON(t, summary)["statistics"].(map[string]any)["heartrate"].(map[string]any)
	fs := decodeJSON(t, full)["statistics"].(map[string]any)["heartrate"].(map[string]any)
	if fmt.Sprint(ss) != fmt.Sprint(fs) || ss["total_points"] != 500.0 {
		t.Errorf("summary stats %v != full stats %v", ss, fs)
	}
}

func TestStreamsErrors(t *testing.T) {
	env := newTestEnv(t)
	env.serve(map[string]http.HandlerFunc{
		"GET /activities/{id}/streams/{types}": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusNotFound, map[string]any{"message": "Activity not found"})
		},
	})
	res := env.call("get-activity-streams", map[string]any{"id": 99999})
	if !res.isError || !strings.Contains(res.text(t), "Failed to fetch activity streams") || !strings.Contains(res.text(t), "404") {
		t.Errorf("404 = %q", res.texts)
	}

	env.serveStreams(`[]`)
	res = env.call("get-activity-streams", map[string]any{"id": 1})
	if !res.isError || !strings.Contains(res.text(t), "No streams were returned") {
		t.Errorf("empty = %q", res.texts)
	}

	res = env.call("get-activity-streams", map[string]any{"id": "../athlete"})
	if !res.isError || !strings.Contains(res.text(t), "Invalid activity ID") {
		t.Errorf("path traversal attempt = %q", res.texts)
	}

	// Schema validation: an unknown stream type and an unknown format.
	if res = env.call("get-activity-streams", map[string]any{"id": 1, "types": []any{"bogus"}}); !res.isError || !strings.Contains(res.text(t), "validating") {
		t.Errorf("bad stream type = %q", res.texts)
	}
	if res = env.call("get-activity-streams", map[string]any{"id": 1, "format": "xml"}); !res.isError {
		t.Errorf("bad format = %q", res.texts)
	}
}

func TestStreamsMissingToken(t *testing.T) {
	env := newTestEnv(t)
	t.Setenv("STRAVA_ACCESS_TOKEN", "")
	res := env.call("get-activity-streams", map[string]any{"id": 1})
	if !res.isError || !strings.Contains(res.text(t), "Missing STRAVA_ACCESS_TOKEN") {
		t.Errorf("missing token = %q", res.texts)
	}
	res = env.call("get-athlete-profile", map[string]any{})
	if !res.isError || !strings.Contains(res.text(t), "STRAVA_ACCESS_TOKEN") {
		t.Errorf("missing token (profile) = %q", res.texts)
	}
	res = env.call("get-athlete-stats", map[string]any{"athleteId": 1})
	if !res.isError || !strings.Contains(res.text(t), "Missing Strava access token") {
		t.Errorf("missing token (stats) = %q", res.texts)
	}
	res = env.call("export-route-gpx", map[string]any{"routeId": "1"})
	if !res.isError || !strings.Contains(res.text(t), "STRAVA_ACCESS_TOKEN") {
		t.Errorf("missing token (export) = %q", res.texts)
	}
}

func TestStreamsRequestShape(t *testing.T) {
	env := newTestEnv(t)
	var gotPath, gotQuery string
	env.serve(map[string]http.HandlerFunc{
		"GET /activities/{id}/streams/{types}": func(w http.ResponseWriter, r *http.Request) {
			gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
			writeJSONString(w, streamPayload([]strava.Stream{mockStream("time", rangeFloats(3))}))
		},
	})
	env.call("get-activity-streams", map[string]any{"id": 42, "types": []any{"time", "watts"}, "resolution": "high"})
	if gotPath != "/activities/42/streams/time,watts" || gotQuery != "resolution=high&series_type=distance" {
		t.Errorf("request = %s?%s", gotPath, gotQuery)
	}
}

func TestStreamsJSONRoundTrip(t *testing.T) {
	// The compact payload must be valid JSON with JavaScript-style numbers.
	env := newTestEnv(t)
	env.serveStreams(`[{"type":"distance","data":[0,5.2,10.5,200],"series_type":"distance","original_size":4,"resolution":"low"}]`)
	out := env.call("get-activity-streams", map[string]any{"id": 1}).text(t)
	if !strings.Contains(out, `"distance":[0,5.2,10.5,200]`) {
		t.Errorf("numbers not rendered JavaScript-style: %s", out)
	}
	var v any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Errorf("invalid JSON: %v", err)
	}
}

// firstMessageJSON returns the JSON document that follows the "Message 1/N:"
// line of a chunked response.
func firstMessageJSON(msg string) string {
	i := strings.Index(msg, "Message 1/")
	if i < 0 {
		return msg
	}
	rest := msg[i:]
	if j := strings.Index(rest, "\n"); j >= 0 {
		return rest[j+1:]
	}
	return rest
}

// sumPointRanges adds up the points covered by "Message i/N (points a-b)"
// chunks.
func sumPointRanges(msgs []string) int {
	total := 0
	for _, msg := range msgs {
		var a, b, start, end int
		if _, err := fmt.Sscanf(msg, "Message %d/%d (points %d-%d)", &a, &b, &start, &end); err != nil {
			continue
		}
		total += end - start + 1
	}
	return total
}
