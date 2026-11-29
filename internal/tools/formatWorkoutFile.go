package tools

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/format"
)

type formatWorkoutFileInput struct {
	WorkoutText string `json:"workoutText"`
	Format      string `json:"format"`
}

// workoutSegment is one line of a workout plan.
type workoutSegment struct {
	Type     string
	Duration int // seconds
	Target   string
	Cadence  *int
	Notes    string
}

var (
	durationRE   = regexp.MustCompile(`(?i)(\d+)\s*(min|sec)`)
	segmentRE    = regexp.MustCompile(`(?i)^-\s*([^:]+):\s*(\d+\s*(?:min|sec))\s*at\s*([^[\n]+)(?:\s*\[([^\]]+)\])?`)
	cadenceRE    = regexp.MustCompile(`(?i)Cadence:\s*(\d+)`)
	notesRE      = regexp.MustCompile(`(?i)Notes:\s*([^\]]+)`)
	ftpPercentRE = regexp.MustCompile(`(\d+)%\s*ftp`)
)

// zwiftZones maps intensity descriptions to a fraction of FTP. The order
// matters: the first description contained in the target wins.
var zwiftZones = []struct {
	description string
	power       float64
}{
	{"very easy", 0.5},  // 50% FTP
	{"easy", 0.6},       // 60% FTP
	{"zone 1", 0.6},     // 60% FTP
	{"zone 2", 0.75},    // 75% FTP
	{"moderate", 0.75},  // 75% FTP
	{"tempo", 0.85},     // 85% FTP
	{"zone 3", 0.85},    // 85% FTP
	{"threshold", 1.0},  // 100% FTP
	{"zone 4", 1.0},     // 100% FTP
	{"hard", 1.05},      // 105% FTP
	{"zone 5", 1.1},     // 110% FTP
	{"very hard", 1.15}, // 115% FTP
	{"max", 1.2},        // 120% FTP
}

// targetToZwiftPower converts an intensity target ("85% FTP", "tempo",
// "zone 2") to a fraction of FTP, defaulting to a moderate effort.
func targetToZwiftPower(target string) float64 {
	lower := strings.ToLower(target)
	if m := ftpPercentRE.FindStringSubmatch(lower); m != nil {
		pct, _ := strconv.Atoi(m[1])
		return float64(pct) / 100
	}
	for _, z := range zwiftZones {
		if strings.Contains(lower, z.description) {
			return z.power
		}
	}
	return 0.75
}

// parseWorkoutText reads the "- Type: 10 min at target [Cadence: 90, Notes: ...]"
// lines of a workout plan.
func parseWorkoutText(text string) ([]workoutSegment, error) {
	var segments []workoutSegment
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "-") {
			continue
		}
		m := segmentRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		d := durationRE.FindStringSubmatch(strings.TrimSpace(m[2]))
		if d == nil {
			return nil, fmt.Errorf("Invalid duration format: %s", strings.TrimSpace(m[2]))
		}
		value, _ := strconv.Atoi(d[1])
		seconds := value
		if strings.EqualFold(d[2], "min") {
			seconds = value * 60
		}
		seg := workoutSegment{Type: strings.TrimSpace(m[1]), Duration: seconds, Target: strings.TrimSpace(m[3])}
		if extras := m[4]; extras != "" {
			if c := cadenceRE.FindStringSubmatch(extras); c != nil {
				n, _ := strconv.Atoi(c[1])
				seg.Cadence = &n
			}
			if n := notesRE.FindStringSubmatch(extras); n != nil {
				seg.Notes = strings.TrimSpace(n[1])
			}
		}
		segments = append(segments, seg)
	}
	return segments, nil
}

// generateZwoContent renders segments as a Zwift .zwo workout file.
func generateZwoContent(segments []workoutSegment) string {
	lines := make([]string, 0, len(segments))
	for _, seg := range segments {
		line := fmt.Sprintf(`        <SteadyState Duration="%d" Power="%s"`, seg.Duration, format.Number(targetToZwiftPower(seg.Target)))
		if seg.Cadence != nil && *seg.Cadence != 0 {
			line += fmt.Sprintf(` Cadence="%d"`, *seg.Cadence)
		}
		if strings.Contains(strings.ToLower(seg.Target), "ftp") {
			line += ` ShowsPower="1"`
		}
		if seg.Notes != "" {
			line += ` textEvent="` + xmlEscape(seg.Notes) + `"`
		}
		line += "/>"
		lines = append(lines, line)
	}
	return `<workout_file>
    <author>Strava MCP Server</author>
    <name>Generated Workout</name>
    <description>Workout generated based on recent activities</description>
    <sportType>bike</sportType>
    <tags></tags>
    <workout>
` + strings.Join(lines, "\n") + `
    </workout>
</workout_file>`
}

// xmlEscape makes text safe inside a double-quoted XML attribute.
func xmlEscape(s string) string {
	return strings.NewReplacer(`&`, "&amp;", `<`, "&lt;", `>`, "&gt;", `"`, "&quot;").Replace(s)
}

func (d *Deps) registerFormatWorkoutFile(s *mcp.Server) {
	mcp.AddTool(s, newTool("format-workout-file", "Format Workout File",
		"Formats a workout plan into a structured file format (currently supports Zwift .zwo)",
		Object(
			Required("workoutText", String(Desc("The workout plan text in the specified format"))),
			Optional("format", String(Enum("zwo"), Default("zwo"), Desc("Output format (currently only 'zwo' is supported)"))),
		),
		true, false), d.formatWorkoutFile)
}

func (d *Deps) formatWorkoutFile(_ context.Context, _ *mcp.CallToolRequest, in formatWorkoutFileInput) (*mcp.CallToolResult, any, error) {
	segments, err := parseWorkoutText(in.WorkoutText)
	if err != nil {
		return fail("❌ Failed to format workout: " + err.Error()), nil, nil
	}
	if len(segments) == 0 {
		return fail("❌ No valid workout segments found in the input text. Please ensure the format matches the expected pattern."), nil, nil
	}
	if in.Format != "" && in.Format != "zwo" {
		return fail("❌ Failed to format workout: Unsupported format: " + in.Format), nil, nil
	}
	return text(generateZwoContent(segments)), nil, nil
}
