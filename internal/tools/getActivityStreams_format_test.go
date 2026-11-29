package tools

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/m3ow-dev/strava-mcp/internal/strava"
)

func TestFormatStreamDataCompact(t *testing.T) {
	cases := []struct {
		typ  string
		data []any
	}{
		{"heartrate", []any{120.0, 125.0, 130.0}},
		{"time", rangeFloats(4)},
		{"distance", []any{0.0, 5.2, 10.5}},
	}
	for _, c := range cases {
		got := formatStreamDataCompact(c.typ, c.data)
		if len(got) != len(c.data) {
			t.Errorf("%s: got %v, want %v", c.typ, got, c.data)
		}
		for i := range got {
			if got[i] != c.data[i] {
				t.Errorf("%s[%d] = %v, want %v", c.typ, i, got[i], c.data[i])
			}
		}
	}
	latlng := []any{[]any{51.5, -0.1}, []any{51.51, -0.11}}
	if got := formatStreamDataCompact("latlng", latlng); len(got) != 2 {
		t.Errorf("latlng: %v", got)
	}
	if got := formatStreamDataCompact("heartrate", []any{}); len(got) != 0 {
		t.Errorf("empty: %v", got)
	}
}

func TestFormatStreamDataVerbose(t *testing.T) {
	got := formatStreamDataVerbose("time", []any{0.0, 3661.0})
	if len(got) != 2 {
		t.Fatalf("time: %v", got)
	}
	if vt := got[1].(verboseTime); vt.SecondsFromStart != 3661 || vt.Formatted != "01:01:01" {
		t.Errorf("time[1] = %+v", vt)
	}

	got = formatStreamDataVerbose("distance", []any{0.0, 1000.0, 2500.0})
	want := []verboseDistance{{0, 0}, {1000, 1}, {2500, 2.5}}
	for i, w := range want {
		if d := got[i].(verboseDistance); d != w {
			t.Errorf("distance[%d] = %+v, want %+v", i, d, w)
		}
	}

	got = formatStreamDataVerbose("latlng", []any{[]any{51.5, -0.1}})
	if p := got[0].(verboseLatLng); p.Latitude != 51.5 || p.Longitude != -0.1 {
		t.Errorf("latlng[0] = %+v", p)
	}

	if v := formatStreamDataVerbose("velocity_smooth", []any{5.55})[0].(verboseVelocity); v.MetersPerSecond != 5.55 || v.KilometersPerHour != 20.0 {
		t.Errorf("velocity = %+v", v)
	}
	if v := formatStreamDataVerbose("grade_smooth", []any{3.456})[0].(float64); v != 3.5 {
		t.Errorf("grade = %v", v)
	}
	if v := formatStreamDataVerbose("heartrate", []any{150.0})[0].(float64); v != 150 {
		t.Errorf("heartrate = %v", v)
	}
	if v := formatStreamDataVerbose("moving", []any{true})[0].(bool); !v {
		t.Errorf("moving = %v", v)
	}
	// Unknown types (altitude here) pass through untouched, as in the original.
	if v := formatStreamDataVerbose("altitude", []any{12.5})[0].(float64); v != 12.5 {
		t.Errorf("altitude = %v", v)
	}
}

func linear(n int, base float64) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = base + float64(i)
	}
	return out
}

func TestDownsampleStream(t *testing.T) {
	// Reduces to max_points when exceeded, and keeps a meaningful amount.
	s := mockStream("heartrate", linear(1000, 120))
	got := downsampleStream(&s, 100)
	if len(got) > 100 || len(got) <= 50 {
		t.Errorf("len = %d", len(got))
	}

	// Preserves first and last points.
	got = downsampleStream(&s, 50)
	if got[0] != 120.0 || got[len(got)-1] != 1119.0 || len(got) > 50 {
		t.Errorf("first=%v last=%v len=%d", got[0], got[len(got)-1], len(got))
	}

	// Preserves peaks and valleys in numeric data.
	data := make([]any, 200)
	for i := range data {
		switch i {
		case 50:
			data[i] = 200.0
		case 100:
			data[i] = 50.0
		default:
			data[i] = 120 + math.Sin(float64(i)/10)*10
		}
	}
	s = mockStream("heartrate", data)
	got = downsampleStream(&s, 50)
	peak, valley := false, false
	for _, v := range got {
		if f, ok := v.(float64); ok {
			peak = peak || f == 200
			valley = valley || f <= 60
		}
	}
	if !peak && !valley {
		t.Errorf("neither the peak nor the valley survived downsampling: %v", got)
	}

	// Returns the original data when under max_points.
	s = mockStream("heartrate", []any{120.0, 125.0, 130.0})
	if got = downsampleStream(&s, 100); len(got) != 3 || got[1] != 125.0 {
		t.Errorf("small stream changed: %v", got)
	}

	// latlng is sampled uniformly and stays in pairs.
	pts := make([]any, 1000)
	for i := range pts {
		pts[i] = []any{51.5 + float64(i)*0.0001, -0.1 + float64(i)*0.0001}
	}
	s = mockStream("latlng", pts)
	got = downsampleStream(&s, 100)
	if len(got) > 100 {
		t.Errorf("latlng len = %d", len(got))
	}
	if p, ok := got[0].([]any); !ok || len(p) != 2 || p[0] != 51.5 {
		t.Errorf("latlng[0] = %v", got[0])
	}
	if p, want := got[len(got)-1].([]any), pts[len(pts)-1].([]any); p[1] != want[1] {
		t.Errorf("latlng last = %v", got[len(got)-1])
	}
}

func TestCalculateOptimalChunkSize(t *testing.T) {
	c := calculateOptimalChunkSize(10000, 5, "compact")
	if c <= 50 || c >= 2000 {
		t.Errorf("compact 5 streams = %d", c)
	}
	if c10 := calculateOptimalChunkSize(10000, 10, "compact"); c10 >= c {
		t.Errorf("more streams should mean smaller chunks: %d vs %d", c10, c)
	}
	if v := calculateOptimalChunkSize(10000, 5, "verbose"); c <= v {
		t.Errorf("compact chunks (%d) should be larger than verbose ones (%d)", c, v)
	}
	if c := calculateOptimalChunkSize(10, 5, "compact"); c < 50 {
		t.Errorf("minimum chunk size is 50, got %d", c)
	}
	// Exact values from the formula: floor((50*1024 - 500) / (streams * bytesPerPoint)).
	if got := calculateOptimalChunkSize(5000, 3, "compact"); got != 676 { // 50700 / 75
		t.Errorf("compact 3 = %d, want 676", got)
	}
	if got := calculateOptimalChunkSize(5000, 5, "verbose"); got != 84 { // 50700 / 600
		t.Errorf("verbose 5 = %d, want 84", got)
	}
}

func TestNormalizedPower(t *testing.T) {
	if normalizedPower(make([]float64, 29)) != 0 {
		t.Errorf("short series should yield 0")
	}
	flat := make([]float64, 100)
	for i := range flat {
		flat[i] = 200
	}
	if got := normalizedPower(flat); got != 200 {
		t.Errorf("flat 200W = %v", got)
	}
}

func TestStreamStats(t *testing.T) {
	streams := []strava.Stream{
		mockStream("heartrate", []any{120.0, 130.0, 140.0}),
		mockStream("watts", []any{200.0, 300.0}),
		mockStream("velocity_smooth", []any{5.0, 10.0}),
		mockStream("time", []any{0.0, 1.0}),
	}
	stats := streamStats(streams).build()
	b, _ := json.Marshal(stats)
	got := map[string]map[string]any{}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	hr := got["heartrate"]
	if hr["max"] != 140.0 || hr["min"] != 120.0 || hr["avg"] != 130.0 || hr["total_points"] != float64(3) {
		t.Errorf("heartrate stats = %v", hr)
	}
	if w := got["watts"]; w["max"] != 300.0 || w["avg"] != 250.0 {
		t.Errorf("watts stats = %v", w)
	}
	if v := got["velocity_smooth"]; v["max_kph"] != 36.0 || v["avg_kph"] != 27.0 {
		t.Errorf("velocity stats = %v", v)
	}
	if len(got) != 4 {
		t.Errorf("stats keys = %v", got)
	}
	// Key order follows the stream order.
	if b, _ := json.Marshal(stats); !strings.HasPrefix(string(b), `{"heartrate":{"total_points":3,"resolution":"medium","series_type":"time","max":140,"min":120,"avg":130},"watts"`) {
		t.Errorf("stats JSON = %s", b)
	}
	// Empty streams carry no min/max/avg (never -Infinity/Infinity/NaN).
	streams = []strava.Stream{mockStream("heartrate", nil)}
	b, _ = json.Marshal(streamStats(streams).build())
	if string(b) != `{"heartrate":{"total_points":0,"resolution":"medium","series_type":"time"}}` {
		t.Errorf("empty stream stats = %s", b)
	}
}

func TestSliceData(t *testing.T) {
	data := rangeFloats(5)
	if got := sliceData(data, 2, 100); len(got) != 3 || got[0] != 2.0 {
		t.Errorf("clamped end: %v", got)
	}
	if got := sliceData(data, 4, 2); len(got) != 0 {
		t.Errorf("start > end should be empty: %v", got)
	}
	if got := sliceData(data, -5, 2); len(got) != 2 {
		t.Errorf("negative start: %v", got)
	}
}
