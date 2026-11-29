package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/m3ow-dev/strava-mcp/internal/format"
	"github.com/m3ow-dev/strava-mcp/internal/jsonx"
	"github.com/m3ow-dev/strava-mcp/internal/strava"
)

type getActivityPhotosInput struct {
	ID   jsonx.NumberOrString `json:"id"`
	Size *jsonx.Int           `json:"size"`
}

const photosDescription = `
Retrieves photos associated with a specific Strava activity.

Use Cases:
- Fetch all photos uploaded to an activity
- Get photo URLs for display or download
- Access photo metadata including location and timestamps

Parameters:
- id (required): The unique identifier of the Strava activity.
- size (optional): Size of photos to return in pixels (e.g., 100, 600, 2048). If not specified, returns all available sizes.

Output Format:
Returns both a human-readable summary and complete JSON data for each photo, including:
1. A text summary with photo count and URLs
2. Raw photo data containing all fields from the Strava API:
    - Photo ID and unique identifier
    - URLs for different sizes
    - Source (1 = Strava, 2 = Instagram)
    - Timestamps (uploaded_at, created_at)
    - Location coordinates if available
    - Caption if provided

Notes:
- Requires activity:read scope for public/followers activities, activity:read_all for private activities
- Photos may come from Strava uploads or linked Instagram posts
- Returns empty array if activity has no photos
`

func (d *Deps) registerGetActivityPhotos(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-activity-photos", "Get Activity Photos", photosDescription,
		Object(
			Required("id", with(OneOf(Number(), String()), Desc("The identifier of the activity to fetch photos for."))),
			Optional("size", Integer(ExclusiveMin(0), Desc("Optional photo size in pixels (e.g., 100, 600, 2048)."))),
		),
		true, true), d.getActivityPhotos)
}

func (d *Deps) getActivityPhotos(ctx context.Context, _ *mcp.CallToolRequest, in getActivityPhotosInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingToken); res != nil {
		return res, nil, nil
	}
	id, ok := in.ID.Digits()
	if !ok {
		return fail(fmt.Sprintf("❌ Invalid activity ID: %s (expected the numeric Strava activity identifier)", in.ID.String())), nil, nil
	}
	activityID, _ := json.Number(id).Int64()

	var size *int
	if in.Size != nil {
		v := int(*in.Size)
		size = &v
	}
	photos, raw, err := d.Client.GetActivityPhotos(ctx, activityID, size)
	if err != nil {
		d.Logger.Error("get-activity-photos failed", "activity_id", id, "error", err)
		return fail(notFoundOr(err,
			fmt.Sprintf("Activity with ID %s not found.", id),
			fmt.Sprintf("fetching photos for activity %s", id))), nil, nil
	}
	if len(photos) == 0 {
		return text(fmt.Sprintf("No photos found for activity ID: %s", id)), nil, nil
	}
	d.Logger.Info("fetched photos", "activity_id", id, "count", len(photos))

	summaries := make([]string, 0, len(photos))
	for i := range photos {
		summaries = append(summaries, formatPhoto(i+1, &photos[i]))
	}
	summary := fmt.Sprintf("Activity Photos (ID: %s)\nTotal Photos: %d\n\n%s", id, len(photos), strings.Join(summaries, "\n\n"))
	rawData, err := jsonx.Indent(raw)
	if err != nil {
		rawData = string(raw)
	}
	return texts(summary, "\n\nComplete Photo Data:\n"+rawData), nil, nil
}

// formatPhoto renders the readable summary of one photo.
func formatPhoto(index int, p *strava.Photo) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Photo %d", index)
	if p.ID != nil && *p.ID != 0 {
		fmt.Fprintf(&b, " (ID: %d)", *p.ID)
	}
	if p.UniqueID != nil && *p.UniqueID != "" {
		fmt.Fprintf(&b, " [%s]", *p.UniqueID)
	}
	if p.Source != nil {
		source := fmt.Sprintf("Unknown (%d)", *p.Source)
		switch *p.Source {
		case 1:
			source = "Strava"
		case 2:
			source = "Instagram"
		}
		fmt.Fprintf(&b, "\n  Source: %s", source)
	}
	if p.Caption != nil && *p.Caption != "" {
		fmt.Fprintf(&b, "\n  Caption: %s", *p.Caption)
	}
	if len(p.Location) == 2 {
		fmt.Fprintf(&b, "\n  Location: %s, %s", format.Fixed(p.Location[0], 6), format.Fixed(p.Location[1], 6))
	}
	if p.CreatedAt != nil && *p.CreatedAt != "" {
		fmt.Fprintf(&b, "\n  Created: %s", *p.CreatedAt)
	}
	if p.URLs != nil && p.URLs.Len() > 0 {
		b.WriteString("\n  URLs:")
		for _, key := range p.URLs.Keys() {
			url, _ := p.URLs.Raw(key)
			var s string
			_ = json.Unmarshal(url, &s)
			fmt.Fprintf(&b, "\n    %s: %s", key, s)
		}
	}
	return b.String()
}
