package tools

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/m3ow-dev/strava-mcp/internal/jsonx"
	"github.com/m3ow-dev/strava-mcp/internal/strava"
)

var (
	streamTypes        = []string{"time", "distance", "latlng", "altitude", "velocity_smooth", "heartrate", "cadence", "watts", "temp", "moving", "grade_smooth"}
	defaultStreamTypes = []string{"time", "distance", "heartrate", "cadence", "watts"}
	resolutionTypes    = []string{"low", "medium", "high"}
)

const streamsDescription = "Retrieves detailed time-series data streams from a Strava activity. Perfect for analyzing workout metrics, " +
	"visualizing routes, or performing detailed activity analysis.\n\n" +
	"Key Features:\n" +
	"1. Multiple Data Types: Access various metrics like heart rate, power, speed, GPS coordinates, etc.\n" +
	"2. Flexible Resolution: Choose data density from low (~100 points) to high (~10000 points)\n" +
	"3. Smart Pagination: Get data in manageable chunks optimized for LLM context limits\n" +
	"4. Rich Statistics: Includes min/max/avg for numeric streams\n" +
	"5. Dual Format Support: Compact (LLM-optimized) or verbose (human-readable)\n" +
	"6. Intelligent Downsampling: Automatically reduce large datasets while preserving key features\n\n" +
	"Format Options:\n" +
	"- compact (default): Raw arrays, minified JSON, ~70-80% smaller payloads, ideal for LLM processing\n" +
	"- verbose: Human-readable objects with formatted values, backward compatible with legacy format\n\n" +
	"Common Use Cases:\n" +
	"- Analyzing workout intensity through heart rate zones\n" +
	"- Calculating power metrics for cycling activities\n" +
	"- Visualizing route data using GPS coordinates\n" +
	"- Analyzing pace and elevation changes\n" +
	"- Detailed segment analysis\n\n" +
	"Output Format:\n" +
	"1. Metadata: Activity overview, available streams, data points, units, format info\n" +
	"2. Statistics: Summary stats for each stream type (max/min/avg where applicable)\n" +
	"3. Data: Time-series data in compact arrays or verbose objects (based on format parameter)\n\n" +
	"Notes:\n" +
	"- Requires activity:read scope\n" +
	"- Not all streams are available for all activities\n" +
	"- Older activities might have limited data\n" +
	"- Large activities are automatically chunked to ~50KB per message\n" +
	"- Use max_points parameter to downsample very large activities intelligently"

type getActivityStreamsInput struct {
	ID            jsonx.NumberOrString `json:"id"`
	Types         []string             `json:"types"`
	Resolution    *string              `json:"resolution"`
	SeriesType    string               `json:"series_type"`
	Page          float64              `json:"page"`
	PointsPerPage float64              `json:"points_per_page"`
	Format        string               `json:"format"`
	MaxPoints     *float64             `json:"max_points"`
	SummaryOnly   bool                 `json:"summary_only"`
}

func (d *Deps) registerGetActivityStreams(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-activity-streams", "Get Activity Streams", streamsDescription,
		Object(
			Required("id", with(OneOf(Number(), String()), Desc(
				"The Strava activity identifier to fetch streams for. This can be obtained from activity URLs or the get-activities tool."))),
			Optional("types", Array(String(Enum(streamTypes...)), Default(defaultStreamTypes), Desc(
				"Array of stream types to fetch. Available types:\n"+
					"- time: Time in seconds from start\n"+
					"- distance: Distance in meters from start\n"+
					"- latlng: Array of [latitude, longitude] pairs\n"+
					"- altitude: Elevation in meters\n"+
					"- velocity_smooth: Smoothed speed in meters/second\n"+
					"- heartrate: Heart rate in beats per minute\n"+
					"- cadence: Cadence in revolutions per minute\n"+
					"- watts: Power output in watts\n"+
					"- temp: Temperature in Celsius\n"+
					"- moving: Boolean indicating if moving\n"+
					"- grade_smooth: Road grade as percentage"))),
			Optional("resolution", String(Enum(resolutionTypes...), Desc(
				"Data resolution. Affects number of data points returned:\n"+
					"- low: ~100 points (recommended for LLM analysis)\n"+
					"- medium: ~1000 points\n"+
					"- high: ~10000 points (warning: very large payload, may cause slowness)\n"+
					"Defaults to \"low\" when omitted. Pass explicitly if you need more data."))),
			Optional("series_type", String(Enum("time", "distance"), Default("distance"), Desc(
				"Optional base series type for the streams:\n"+
					"- time: Data points are indexed by time (seconds from start)\n"+
					"- distance: Data points are indexed by distance (meters from start)\n"+
					"Useful for comparing different activities or analyzing specific segments."))),
			Optional("page", Number(Default(1), Desc(
				"Optional page number for paginated results. Use with points_per_page to retrieve specific data ranges.\n"+
					"Example: page=2 with points_per_page=100 gets points 101-200."))),
			Optional("points_per_page", Number(Default(100), Desc(
				"Optional number of data points per page. Special values:\n"+
					"- Positive number: Returns that many points per page\n"+
					"- -1: Returns ALL data points split into multiple messages (~1000 points each)\n"+
					"Use -1 when you need the complete activity data for analysis."))),
			Optional("format", String(Enum("compact", "verbose"), Default("compact"), Desc(
				"Output format:\n"+
					"- compact: Raw arrays, minified JSON (~70-80% smaller, LLM-friendly)\n"+
					"- verbose: Human-readable objects with formatted values (backward compatible)"))),
			Optional("max_points", Number(Desc(
				"Maximum number of data points to return. If activity exceeds this, data will be intelligently downsampled "+
					"while preserving peaks and valleys. Useful for very large activities."))),
			Optional("summary_only", Boolean(Default(false), Desc(
				"If true, returns only metadata and statistics (min/max/avg) without raw stream data. "+
					"Much faster and smaller response. Ideal for quick activity overviews or when raw data is not needed."))),
		),
		true, true), d.getActivityStreams)
}

const noStreamsMessage = "⚠️ No streams were returned. This could mean:\n" +
	"1. The activity was recorded without this data\n" +
	"2. The activity is not a GPS-based activity\n" +
	"3. The activity is too old (Strava may not keep all stream data indefinitely)"

func (d *Deps) getActivityStreams(ctx context.Context, _ *mcp.CallToolRequest, in getActivityStreamsInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingTokenStreams); res != nil {
		return res, nil, nil
	}
	activityID, ok := in.ID.Digits()
	if !ok {
		return fail(fmt.Sprintf("❌ Invalid activity ID: %s (expected the numeric Strava activity identifier)", in.ID.String())), nil, nil
	}
	types := in.Types
	if len(types) == 0 {
		types = defaultStreamTypes
	}
	// Default resolution to 'low' for LLM-friendly payloads (issue #14 of the
	// original TypeScript project, where omitting it returned ~10,000 points).
	// Callers who need more data pass resolution: 'medium' or 'high'.
	resolution := "low"
	if in.Resolution != nil && *in.Resolution != "" {
		resolution = *in.Resolution
	}

	streams, err := d.Client.GetActivityStreams(ctx, activityID, types, resolution, in.SeriesType)
	if err != nil {
		d.Logger.Error("get-activity-streams failed", "activity_id", activityID, "error", err)
		return fail(streamsError(err)), nil, nil
	}
	if len(streams) == 0 {
		return fail(noStreamsMessage), nil, nil
	}

	ref := &streams[0]
	totalPoints := len(ref.Data)
	wasDownsampled := false
	originalPoints := totalPoints

	// Statistics are computed on the original data so that summary_only mode
	// always reflects the full activity.
	stats := streamStats(streams).build()
	availableTypes := make([]string, 0, len(streams))
	for i := range streams {
		availableTypes = append(availableTypes, streams[i].Type)
	}

	if in.SummaryOnly {
		return text(encodeStreams(summaryResponse{
			Metadata: summaryMetadata{
				AvailableTypes: availableTypes,
				TotalPoints:    totalPoints,
				Resolution:     ref.Resolution,
				SeriesType:     ref.SeriesType,
			},
			Statistics: stats,
		}, in.Format)), nil, nil
	}

	if in.MaxPoints != nil && float64(totalPoints) > *in.MaxPoints {
		originalPoints = totalPoints
		maxPoints := int(*in.MaxPoints)
		for i := range streams {
			streams[i].Data = downsampleStream(&streams[i], maxPoints)
		}
		ref = &streams[0]
		totalPoints = len(ref.Data)
		wasDownsampled = true
	}

	// points_per_page == -1 returns everything, split across messages.
	if in.PointsPerPage == -1 {
		return d.chunkedStreams(in, streams, availableTypes, totalPoints, originalPoints, wasDownsampled, stats), nil, nil
	}

	if in.PointsPerPage <= 0 {
		return fail("❌ Invalid points_per_page. Please specify a positive number of points per page, or -1 for all data."), nil, nil
	}
	totalPages := int(math.Ceil(float64(totalPoints) / in.PointsPerPage))
	if in.Page < 1 || in.Page > float64(totalPages) {
		return fail(fmt.Sprintf("❌ Invalid page number. Please specify a page between 1 and %d", totalPages)), nil, nil
	}
	startIdx := int((in.Page - 1) * in.PointsPerPage)
	endIdx := min(startIdx+int(in.PointsPerPage), totalPoints)

	data := jsonx.NewObject()
	for i := range streams {
		chunk := sliceData(streams[i].Data, startIdx, endIdx)
		data.Set(streams[i].Type, formatStream(&streams[i], chunk, in.Format))
	}
	resp := pagedResponse{
		Metadata: pagedMetadata{
			AvailableTypes:     availableTypes,
			TotalPoints:        totalPoints,
			CurrentPage:        in.Page,
			TotalPages:         totalPages,
			PointsPerPage:      in.PointsPerPage,
			PointsInPage:       endIdx - startIdx,
			Format:             in.Format,
			Units:              unitsTable,
			StreamDescriptions: descriptionsTable,
			Downsampled:        flag(wasDownsampled),
			OriginalPoints:     downsampledPoints(wasDownsampled, originalPoints),
		},
		Statistics: stats,
		Data:       data,
	}
	return text(encodeStreams(resp, in.Format)), nil, nil
}

func (d *Deps) chunkedStreams(in getActivityStreamsInput, streams []strava.Stream, availableTypes []string, totalPoints, originalPoints int, wasDownsampled bool, stats *jsonx.Object) *mcp.CallToolResult {
	chunkSize := calculateOptimalChunkSize(totalPoints, len(streams), in.Format)
	numChunks := int(math.Ceil(float64(totalPoints) / float64(chunkSize)))

	first := chunkResponse{
		Metadata: chunkMetadata{
			AvailableTypes:     availableTypes,
			TotalPoints:        totalPoints,
			TotalChunks:        numChunks,
			ChunkSize:          chunkSize,
			Resolution:         streams[0].Resolution,
			SeriesType:         streams[0].SeriesType,
			Format:             in.Format,
			Units:              unitsTable,
			StreamDescriptions: descriptionsTable,
			Downsampled:        flag(wasDownsampled),
			OriginalPoints:     downsampledPoints(wasDownsampled, originalPoints),
		},
		Statistics: stats,
	}
	firstMsg := fmt.Sprintf("📊 Activity Stream Data (%d points)\n"+
		"Will be sent in %d messages:\n"+
		"1. Metadata and Statistics\n"+
		"2-%d. Stream Data (%d points per message)\n\n"+
		"Message 1/%d:\n%s",
		totalPoints, numChunks+1, numChunks+1, chunkSize, numChunks+1, encodeStreams(first, in.Format))
	msgs := []string{firstMsg}
	for i := 0; i < numChunks; i++ {
		chunkStart := i * chunkSize
		chunkEnd := min(chunkStart+chunkSize, totalPoints)
		data := jsonx.NewObject()
		for j := range streams {
			chunk := sliceData(streams[j].Data, chunkStart, chunkEnd)
			data.Set(streams[j].Type, formatStream(&streams[j], chunk, in.Format))
		}
		payload := jsonx.NewObject().Set("data", data)
		msgs = append(msgs, fmt.Sprintf("Message %d/%d (points %d-%d):\n%s",
			i+2, numChunks+1, chunkStart+1, chunkEnd, encodeStreams(payload, in.Format)))
	}
	return texts(msgs...)
}

// formatStream formats one slice of a stream for the chosen output format.
func formatStream(s *strava.Stream, chunk []any, outputFormat string) []any {
	if outputFormat == "compact" {
		return formatStreamDataCompact(s.Type, chunk)
	}
	return formatStreamDataVerbose(s.Type, chunk)
}

func flag(v bool) *bool {
	if !v {
		return nil
	}
	return &v
}

func downsampledPoints(wasDownsampled bool, originalPoints int) *int {
	if !wasDownsampled {
		return nil
	}
	return &originalPoints
}

// encodeStreams serialises a response in the requested output format.
func encodeStreams(v any, outputFormat string) string {
	if outputFormat == "verbose" {
		s, err := jsonx.MarshalIndent(v)
		if err == nil {
			return s
		}
	}
	s, _ := jsonx.Marshal(v)
	return s
}

func streamsError(err error) string {
	status := strava.HTTPStatus(err)
	code := "request failed"
	if status != 0 {
		code = fmt.Sprintf("%d", status)
	}
	message := err.Error()
	var apiErr *strava.Error
	if errors.As(err, &apiErr) && apiErr.Status != 0 {
		message = apiErr.Message
	}
	return fmt.Sprintf("❌ Failed to fetch activity streams (%s): %s\n\n"+
		"This could be because:\n"+
		"1. The activity ID is invalid\n"+
		"2. You don't have permission to view this activity\n"+
		"3. The requested stream types are not available\n"+
		"4. The activity is too old and the streams have been archived", code, message)
}
