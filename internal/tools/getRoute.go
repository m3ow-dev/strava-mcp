package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/format"
	"github.com/r-huijts/strava-mcp/internal/strava"
)

type getRouteInput struct {
	RouteID string `json:"routeId"`
}

func (d *Deps) registerGetRoute(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-route", "Get Route",
		"Fetches detailed information about a specific route using its ID.",
		Object(Required("routeId", String(Pattern(`^\d+$`), Desc("The unique identifier of the route to fetch.")))),
		true, true), d.getRoute)
}

func (d *Deps) getRoute(ctx context.Context, _ *mcp.CallToolRequest, in getRouteInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingToken); res != nil {
		return res, nil, nil
	}
	route, err := d.Client.GetRouteByID(ctx, in.RouteID)
	if err != nil {
		d.Logger.Error("get-route failed", "route_id", in.RouteID, "error", err)
		return fail("❌ " + notFoundOr(err,
			fmt.Sprintf("Route with ID %s not found.", in.RouteID),
			fmt.Sprintf("fetching route %s", in.RouteID))), nil, nil
	}
	d.Logger.Info("fetched route", "route_id", in.RouteID)
	return text(formatRouteDetails(route)), nil, nil
}

// formatRouteDetails renders a route with the metadata that tells routes
// apart: type, distance, elevation, creation date and segment count.
func formatRouteDetails(r *strava.Route) string {
	kind := "Walk"
	switch r.Type {
	case 1:
		kind = "Ride"
	case 2:
		kind = "Run"
	}
	segments := "N/A"
	if r.Segments != nil {
		segments = fmt.Sprintf("%d", len(r.Segments))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "📍 Route: %s (#%d)\n", r.Name, r.ID)
	fmt.Fprintf(&b, "   - Type: %s, Distance: %s, Elevation: %s\n", kind, km(r.Distance), elevationPtr(r.ElevationGain))
	fmt.Fprintf(&b, "   - Created: %s, Segments: %s\n", format.LocalDate(r.CreatedAt), segments)
	if desc := str(r.Description); desc != "" {
		truncated := desc
		if len([]rune(desc)) > 100 {
			truncated = string([]rune(desc)[:100]) + "..."
		}
		fmt.Fprintf(&b, "   - Description: %s\n", truncated)
	}
	return b.String()
}
