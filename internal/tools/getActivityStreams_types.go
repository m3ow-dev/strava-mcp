package tools

import "github.com/m3ow-dev/strava-mcp/internal/jsonx"

// The response documents of get-activity-streams. Field order matters: the
// TypeScript server emitted plain object literals, and the Go structs below
// marshal in the same order.

// streamUnits maps each stream type to the unit its values are in.
type streamUnits struct {
	Time           string `json:"time"`
	Distance       string `json:"distance"`
	Altitude       string `json:"altitude"`
	VelocitySmooth string `json:"velocity_smooth"`
	Heartrate      string `json:"heartrate"`
	Cadence        string `json:"cadence"`
	Watts          string `json:"watts"`
	Temp           string `json:"temp"`
	GradeSmooth    string `json:"grade_smooth"`
	LatLng         string `json:"latlng"`
	Moving         string `json:"moving"`
}

// streamDescriptions explains what each stream type measures.
type streamDescriptions struct {
	Time           string `json:"time"`
	Distance       string `json:"distance"`
	Altitude       string `json:"altitude"`
	VelocitySmooth string `json:"velocity_smooth"`
	Heartrate      string `json:"heartrate"`
	Cadence        string `json:"cadence"`
	Watts          string `json:"watts"`
	Temp           string `json:"temp"`
	GradeSmooth    string `json:"grade_smooth"`
	LatLng         string `json:"latlng"`
	Moving         string `json:"moving"`
}

var (
	unitsTable = streamUnits{
		Time: "seconds", Distance: "meters", Altitude: "meters", VelocitySmooth: "meters_per_second",
		Heartrate: "beats_per_minute", Cadence: "revolutions_per_minute", Watts: "watts", Temp: "celsius",
		GradeSmooth: "percent", LatLng: "[latitude, longitude]", Moving: "boolean",
	}
	descriptionsTable = streamDescriptions{
		Time: "Time elapsed from activity start", Distance: "Cumulative distance from start",
		Altitude: "Elevation above sea level", VelocitySmooth: "Smoothed speed", Heartrate: "Heart rate",
		Cadence: "Pedal/step cadence", Watts: "Power output", Temp: "Temperature",
		GradeSmooth: "Road grade percentage", LatLng: "GPS coordinates [latitude, longitude]",
		Moving: "Whether athlete was moving",
	}
)

// summaryMetadata is the metadata of summary_only responses.
type summaryMetadata struct {
	AvailableTypes []string `json:"available_types"`
	TotalPoints    int      `json:"total_points"`
	Resolution     string   `json:"resolution"`
	SeriesType     string   `json:"series_type"`
}

type summaryResponse struct {
	Metadata   summaryMetadata `json:"metadata"`
	Statistics *jsonx.Object   `json:"statistics"`
}

// pagedMetadata is the metadata of a paginated (page N of M) response.
type pagedMetadata struct {
	AvailableTypes     []string           `json:"available_types"`
	TotalPoints        int                `json:"total_points"`
	CurrentPage        float64            `json:"current_page"`
	TotalPages         int                `json:"total_pages"`
	PointsPerPage      float64            `json:"points_per_page"`
	PointsInPage       int                `json:"points_in_page"`
	Format             string             `json:"format"`
	Units              streamUnits        `json:"units"`
	StreamDescriptions streamDescriptions `json:"stream_descriptions"`
	Downsampled        *bool              `json:"downsampled,omitempty"`
	OriginalPoints     *int               `json:"original_points,omitempty"`
}

type pagedResponse struct {
	Metadata   pagedMetadata `json:"metadata"`
	Statistics *jsonx.Object `json:"statistics"`
	Data       *jsonx.Object `json:"data"`
}

// chunkMetadata is the metadata sent with the first message of a chunked
// (points_per_page = -1) response.
type chunkMetadata struct {
	AvailableTypes     []string           `json:"available_types"`
	TotalPoints        int                `json:"total_points"`
	TotalChunks        int                `json:"total_chunks"`
	ChunkSize          int                `json:"chunk_size"`
	Resolution         string             `json:"resolution"`
	SeriesType         string             `json:"series_type"`
	Format             string             `json:"format"`
	Units              streamUnits        `json:"units"`
	StreamDescriptions streamDescriptions `json:"stream_descriptions"`
	Downsampled        *bool              `json:"downsampled,omitempty"`
	OriginalPoints     *int               `json:"original_points,omitempty"`
}

type chunkResponse struct {
	Metadata   chunkMetadata `json:"metadata"`
	Statistics *jsonx.Object `json:"statistics"`
}
