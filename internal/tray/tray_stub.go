//go:build !windows && ((!linux && !darwin) || headless)

// Package tray is present on every platform so main.go keeps one call site.
// Linux and macOS have native backends; this stub is the headless escape hatch
// (Docker / CGO_ENABLED=0 cross-builds) and the fallback for other GOOS.
package tray

import (
	"embed"

	"espejosync/internal/server"
)

// Run is a no-op on headless or unsupported platforms. It mirrors the Windows
// signature exactly so main.go compiles unchanged for every GOOS.
func Run(srv *server.Server, dashboardURL string, minimized bool, webFS embed.FS) error {
	return nil
}
