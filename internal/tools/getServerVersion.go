package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/m3ow-dev/strava-mcp/internal/jsonx"
)

func (d *Deps) registerGetServerVersion(s *mcp.Server) {
	mcp.AddTool(s, newTool("get-server-version", "Get Server Version",
		"Returns the Strava MCP server version and related metadata.",
		Object(), true, false), d.getServerVersion)
}

func (d *Deps) getServerVersion(context.Context, *mcp.CallToolRequest, noInput) (*mcp.CallToolResult, any, error) {
	info, _ := jsonx.MarshalIndent(d.Info)
	return text(info), nil, nil
}
