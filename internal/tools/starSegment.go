package tools

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/r-huijts/strava-mcp/internal/jsonx"
)

type starSegmentInput struct {
	SegmentID jsonx.Int `json:"segmentId"`
	Starred   bool      `json:"starred"`
}

func (d *Deps) registerStarSegment(s *mcp.Server) {
	mcp.AddTool(s, newTool("star-segment", "Star Segment",
		"Stars or unstars a specific segment for the authenticated athlete.",
		Object(
			Required("segmentId", Integer(ExclusiveMin(0), Desc("The unique identifier of the segment to star or unstar."))),
			Required("starred", Boolean(Desc("Set to true to star the segment, false to unstar it."))),
		),
		false, true), d.starSegment)
}

func (d *Deps) starSegment(ctx context.Context, _ *mcp.CallToolRequest, in starSegmentInput) (*mcp.CallToolResult, any, error) {
	if _, res := d.accessToken(msgMissingTokenPlaceholder); res != nil {
		return res, nil, nil
	}
	segmentID := in.SegmentID.Int64()
	verb := "unstarring"
	if in.Starred {
		verb = "starring"
	}
	segment, err := d.Client.StarSegment(ctx, segmentID, in.Starred)
	if err != nil {
		action := "unstar"
		if in.Starred {
			action = "star"
		}
		d.Logger.Error("star-segment failed", "segment_id", segmentID, "error", err)
		return fail(fmt.Sprintf("❌ API Error: Failed to %s segment %d. %s", action, segmentID, err)), nil, nil
	}
	msg := fmt.Sprintf("Successfully %s segment: \"%s\" (ID: %d). Its starred status is now: %t.", verb, segment.Name, segment.ID, segment.Starred)
	d.Logger.Info(msg)
	return text(msg), nil, nil
}
