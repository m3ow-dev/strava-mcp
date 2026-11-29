// Package serverinfo describes this MCP server: its name, version and package
// identity, as reported in the initialize handshake and by the
// get-server-version tool.
package serverinfo

import (
	"runtime/debug"
	"strings"
)

const (
	// Name is the server name announced to MCP clients.
	Name = "Strava MCP Server"
	// PackageName is the Go module that provides the server.
	PackageName = "github.com/r-huijts/strava-mcp"
	// MCPName is the server's identifier in the MCP Registry.
	MCPName = "io.github.r-huijts/strava-mcp"
	// WebsiteURL is the project's home page.
	WebsiteURL = "https://github.com/r-huijts/strava-mcp"
)

// Version is the server version. It is normally filled in from the module
// version (go install module@vX.Y.Z) or at build time with
// -ldflags "-X github.com/r-huijts/strava-mcp/internal/serverinfo.Version=X.Y.Z".
var Version = ""

// Info is the server metadata returned by the get-server-version tool.
type Info struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	PackageName string `json:"packageName"`
	MCPName     string `json:"mcpName"`
}

// Get returns the server metadata.
func Get() Info {
	return Info{
		Name:        Name,
		Version:     version(),
		PackageName: PackageName,
		MCPName:     MCPName,
	}
}

func version() string {
	if Version != "" {
		return Version
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		// "(devel)" is what plain `go build` records; go install module@version
		// records the tagged version.
		if v := bi.Main.Version; v != "" && v != "(devel)" {
			return strings.TrimPrefix(v, "v")
		}
	}
	return "dev"
}
