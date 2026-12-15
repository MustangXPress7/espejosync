package server

import (
	"path/filepath"
	"strings"
)

// platformDefaultRoot is the pure core of the packaged-install data-root
// default (24.16-01, D-24.16-03). It takes every platform input as a
// parameter so it is testable on any host OS:
//
//   - exeDir inside a macOS bundle ("....app/Contents/MacOS") with a home
//     directory → ~/Library/Application Support/EspejoSync, so the DB is
//     never created inside the signed .app bundle.
//   - appImageEnv ($APPIMAGE) set → ${XDG_DATA_HOME:-~/.local/share}/espejosync,
//     so data survives the ephemeral AppImage mount point.
//   - anything else (flat tar.gz binary, Windows) → "", meaning "keep the
//     historical beside-exe default".
//
// Separators are normalised to "/" before scanning because the tests also
// run on the Windows dev machine, where filepath.Join yields backslashes.
func platformDefaultRoot(exeDir, appImageEnv, home, xdgDataHome string) string {
	normalized := strings.ReplaceAll(exeDir, "\\", "/")
	normalized = strings.TrimSuffix(normalized, "/")
	if strings.HasSuffix(normalized, ".app/Contents/MacOS") && home != "" {
		return filepath.Join(home, "Library", "Application Support", "EspejoSync")
	}
	if appImageEnv != "" {
		base := xdgDataHome
		if base == "" {
			base = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(base, "espejosync")
	}
	return ""
}
