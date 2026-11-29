package tools

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type exportRouteInput struct {
	RouteID string `json:"routeId"`
}

func (d *Deps) registerExportRouteGpx(s *mcp.Server) {
	d.registerExportRoute(s, exportKind{
		name: "export-route-gpx", title: "Export Route as GPX", label: "GPX", ext: "gpx",
		fetch: d.Client.ExportRouteGPX,
	})
}

func (d *Deps) registerExportRouteTcx(s *mcp.Server) {
	d.registerExportRoute(s, exportKind{
		name: "export-route-tcx", title: "Export Route as TCX", label: "TCX", ext: "tcx",
		fetch: d.Client.ExportRouteTCX,
	})
}

type exportKind struct {
	name, title, label, ext string
	fetch                   func(context.Context, string) (string, error)
}

func (d *Deps) registerExportRoute(s *mcp.Server, kind exportKind) {
	mcp.AddTool(s, newTool(kind.name, kind.title,
		fmt.Sprintf("Exports a specific Strava route in %s format and saves it to a pre-configured local directory.", kind.label),
		Object(Required("routeId", String(Desc("The ID of the Strava route to export.")))),
		false, true), func(ctx context.Context, _ *mcp.CallToolRequest, in exportRouteInput) (*mcp.CallToolResult, any, error) {
		return d.exportRoute(ctx, in, kind), nil, nil
	})
}

var errNotDirectory = errors.New("not a directory")

func (d *Deps) exportRoute(ctx context.Context, in exportRouteInput, kind exportKind) *mcp.CallToolResult {
	if _, res := d.accessToken(msgMissingTokenExport); res != nil {
		return res
	}
	exportDir := d.Store.ExportPath()
	if exportDir == "" {
		return fail("❌ Error: Missing ROUTE_EXPORT_PATH in .env file. Please configure the directory for saving exports.")
	}
	routeID, ok := digits(in.RouteID)
	if !ok {
		return fail(fmt.Sprintf("❌ Error: Invalid route ID %q: expected the numeric ID of a Strava route.", in.RouteID))
	}
	exportErr := func(err error) *mcp.CallToolResult {
		switch {
		case errors.Is(err, fs.ErrPermission):
			return fail(fmt.Sprintf("❌ Error: No write permission for ROUTE_EXPORT_PATH directory (%s).", exportDir))
		case errors.Is(err, errNotDirectory):
			return fail(fmt.Sprintf("❌ Error: ROUTE_EXPORT_PATH (%s) is not a valid directory.", exportDir))
		}
		return fail(fmt.Sprintf("❌ Error exporting route %s as %s: %s", routeID, kind.label, err))
	}

	if err := prepareExportDir(exportDir); err != nil {
		d.Logger.Error("export directory not usable", "dir", exportDir, "error", err)
		return exportErr(err)
	}
	data, err := kind.fetch(ctx, routeID)
	if err != nil {
		d.Logger.Error("route export failed", "route_id", routeID, "format", kind.label, "error", err)
		return exportErr(err)
	}
	fullPath := filepath.Join(exportDir, "route-"+routeID+"."+kind.ext)
	if err := os.WriteFile(fullPath, []byte(data), 0o644); err != nil {
		return exportErr(err)
	}
	return text(fmt.Sprintf("✅ Route %s exported successfully as %s to: %s", routeID, kind.label, fullPath))
}

// prepareExportDir creates the export directory when missing and verifies it
// is a writable directory.
func prepareExportDir(dir string) error {
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return os.MkdirAll(dir, 0o755)
	case err != nil:
		return err
	case !info.IsDir():
		return fmt.Errorf("%w: %s", errNotDirectory, dir)
	}
	probe, err := os.CreateTemp(dir, ".strava-mcp-write-test-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	probe.Close()
	return os.Remove(name)
}
