package tools

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The golden files were recorded by running the original TypeScript tools
// (upstream commit ac43cc7) against testdata/strava-fixtures.json with
// mocked HTTP, under TZ=UTC. The port must produce the same output.

type goldenCase struct {
	Tool    string `json:"tool"`
	Args    any    `json:"args"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

func loadFixtures(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile("testdata/strava-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx map[string]json.RawMessage
	if err := json.Unmarshal(data, &fx); err != nil {
		t.Fatal(err)
	}
	return fx
}

// serveFixtures routes the fake API to the fixture documents, applying the
// pagination the real API applies to list endpoints.
func serveFixtures(t *testing.T, env *testEnv, fx map[string]json.RawMessage) {
	t.Helper()
	page := func(w http.ResponseWriter, r *http.Request, list string) {
		per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		if per <= 0 {
			per = 30
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page <= 0 {
			page = 1
		}
		var items []json.RawMessage
		if err := json.Unmarshal(fx[list], &items); err != nil {
			t.Fatalf("fixture %s: %v", list, err)
		}
		start, end := (page-1)*per, min(page*per, len(items))
		if start > len(items) {
			start = len(items)
		}
		b, _ := json.Marshal(items[start:end])
		if len(items[start:end]) == 0 {
			b = []byte("[]")
		}
		writeJSONString(w, string(b))
	}
	raw := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { writeJSONString(w, string(fx[name])) }
	}
	env.serve(map[string]http.HandlerFunc{
		"GET /athlete":                       raw("athlete"),
		"GET /athlete/clubs":                 raw("clubs"),
		"GET /athlete/routes":                func(w http.ResponseWriter, r *http.Request) { page(w, r, "routes") },
		"GET /athlete/zones":                 raw("zones"),
		"GET /athletes/42/stats":             raw("stats_42"),
		"GET /activities/99/laps":            raw("laps_99"),
		"GET /activities/99/photos":          raw("photos_99"),
		"GET /activities/99/streams/{types}": raw("streams"),
		"GET /activities/99":                 raw("activity_99"),
		"GET /activities/100":                raw("activity_run_100"),
		"GET /segments/starred":              raw("starred"),
		"GET /segments/explore":              raw("explore"),
		"GET /segments/7/leaderboard":        raw("leaderboard_7"),
		"GET /segments/7":                    raw("segment_7"),
		"GET /segments/8":                    raw("segment_8"),
		"GET /segment_efforts/3":             raw("effort_3"),
		"GET /segment_efforts":               raw("efforts"),
		"GET /routes/55":                     raw("route_55"),
		"GET /routes/56":                     raw("route_56"),
		"PUT /segments/7/starred": func(w http.ResponseWriter, r *http.Request) {
			var seg map[string]any
			_ = json.Unmarshal(fx["segment_7"], &seg)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			seg["starred"] = body["starred"]
			writeJSON(w, http.StatusOK, seg)
		},
		"GET /athlete/activities": func(w http.ResponseWriter, r *http.Request) { page(w, r, "activities") },
	})
}

// rawDumpTools echo the complete API response in a second text block. The
// TypeScript versions printed the response after zod had stripped every field
// its schema did not know; the port prints it untouched. The summary block is
// compared exactly, the dump semantically.
var rawDumpTools = map[string]string{
	"get-activity-laps":   "laps_99",
	"get-activity-photos": "photos_99",
	"get-athlete-zones":   "zones",
}

// knownDifferences lists the golden cases whose expected output the port
// intentionally changed, with the transformation from the TypeScript output.
var knownDifferences = map[string]func([]string) []string{
	// The TypeScript emitted workout notes verbatim inside an XML attribute,
	// producing malformed XML as soon as a note held a quote or an ampersand.
	// The port escapes the attribute value.
	"format-workout-file": func(texts []string) []string {
		for i, s := range texts {
			texts[i] = strings.Replace(s, `textEvent="relax & breathe "deeply""`, `textEvent="relax &amp; breathe &quot;deeply&quot;"`, 1)
		}
		return texts
	},
}

func TestGoldenMatchesTypeScript(t *testing.T) {
	data, err := os.ReadFile("testdata/golden-ts.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]goldenCase
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden) < 29 {
		t.Fatalf("golden file holds %d cases, expected at least 29", len(golden))
	}
	fx := loadFixtures(t)
	env := newTestEnv(t)
	serveFixtures(t, env, fx)

	names := make([]string, 0, len(golden))
	for name := range golden {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		g := golden[name]
		args, _ := g.Args.(map[string]any)
		res := env.call(g.Tool, args)
		want := make([]string, 0, len(g.Content))
		for _, c := range g.Content {
			want = append(want, c.Text)
		}
		if fix, ok := knownDifferences[name]; ok {
			want = fix(want)
		}
		if res.isError != g.IsError {
			t.Errorf("%s: isError = %v, want %v", name, res.isError, g.IsError)
		}
		if fixture, isDump := rawDumpTools[g.Tool]; isDump {
			if len(res.texts) != 2 || len(want) != 2 {
				t.Errorf("%s: got %d text blocks, want 2", name, len(res.texts))
				continue
			}
			if res.texts[0] != want[0] {
				t.Errorf("%s: summary differs\n--- go\n%s\n--- ts\n%s", name, res.texts[0], want[0])
			}
			split := func(s string) (string, string) {
				i := strings.IndexAny(s, "{[") // the header is everything before the JSON
				return s[:i], s[i:]
			}
			gotPrefix, gotJSONText := split(res.texts[1])
			wantPrefix, _ := split(want[1])
			if gotPrefix != wantPrefix {
				t.Errorf("%s: raw dump header = %q, want %q", name, gotPrefix, wantPrefix)
				continue
			}
			var gotJSON, wantJSON any
			if err := json.Unmarshal([]byte(gotJSONText), &gotJSON); err != nil {
				t.Errorf("%s: raw dump is not JSON: %v", name, err)
				continue
			}
			if err := json.Unmarshal(fx[fixture], &wantJSON); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotJSON, wantJSON) {
				t.Errorf("%s: raw dump does not match the API response", name)
			}
			continue
		}
		if len(res.texts) != len(want) {
			t.Errorf("%s: got %d text blocks, want %d", name, len(res.texts), len(want))
			continue
		}
		for i := range want {
			if res.texts[i] != want[i] {
				t.Errorf("%s: text block %d differs\n--- go\n%s\n--- ts\n%s", name, i, res.texts[i], want[i])
			}
		}
	}
}

// TestGoldenCompactJSONIsMinified pins the compact streams encoding to the
// exact bytes, since JSON.stringify and encoding/json could differ in
// separators or number formatting.
func TestGoldenCompactJSONIsMinified(t *testing.T) {
	fx := loadFixtures(t)
	env := newTestEnv(t)
	serveFixtures(t, env, fx)
	out := env.call("get-activity-streams", map[string]any{"id": 99}).text(t)
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(out)); err != nil {
		t.Fatal(err)
	}
	if buf.String() != out {
		t.Errorf("compact output is not canonical compact JSON")
	}
}
