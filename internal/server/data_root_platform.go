package server

import (
	"path/filepath"
	"strings"
)

// platformDefaultRoot is the pure core of the packaged-install data-root
// default (24.16-01, D-24.16-03). It takes every platform input as a
// parameter so it is testable on any host OS:
//
//   - goos == "darwin" and exeDir inside a macOS bundle
//     ("....app/Contents/MacOS") with a home directory →
//     ~/Library/Application Support/EspejoSync, so the DB is never created
//     inside the signed .app bundle.
//   - goos == "linux" and appImageEnv ($APPIMAGE) set →
//     ${XDG_DATA_HOME:-~/.local/share}/espejosync, so data survives the
//     ephemeral AppImage mount point.
//   - anything else (flat tar.gz binary, Windows) → "", meaning "keep the
//     historical beside-exe default".
//
// The GOOS gate is load-bearing (WR-02, 24.16 review): without it a Linux
// binary whose path merely contains the bundle substring would resolve to
// the macOS ~/Library path, and a stray $APPIMAGE on darwin would emit an
// XDG path. Wrappers inject runtime.GOOS; tests pass it explicitly.
//
// Separators are normalised to "/" before scanning because the tests also
// run on the Windows dev machine, where filepath.Join yields backslashes.
func platformDefaultRoot(goos, exeDir, appImageEnv, home, xdgDataHome string) string {
	if goos == "darwin" && inAppBundleMacOS(exeDir) && home != "" {
		return filepath.Join(home, "Library", "Application Support", "EspejoSync")
	}
	if goos == "linux" && appImageEnv != "" {
		base := xdgDataHome
		if base == "" {
			base = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(base, "espejosync")
	}
	return ""
}

// inAppBundleMacOS reports whether path lies inside a macOS .app bundle's
// Contents/MacOS directory. It accepts both the bundle executable file
// path (…/EspejoSync.app/Contents/MacOS/espejosync) and its directory
// (…/EspejoSync.app/Contents/MacOS), and normalises separators so it also
// works on the Windows dev machine. This is the single home of the bundle
// scan: platformDefaultRoot (data root) and packagedGuidance (updater
// gate, 24.16-03) both build on it instead of duplicating the marker.
func inAppBundleMacOS(path string) bool {
	normalized := strings.ReplaceAll(path, "\\", "/")
	normalized = strings.TrimSuffix(normalized, "/")
	return strings.Contains(normalized, ".app/Contents/MacOS/") ||
		strings.HasSuffix(normalized, ".app/Contents/MacOS")
}
