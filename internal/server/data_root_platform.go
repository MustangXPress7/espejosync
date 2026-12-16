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
	if goos == "darwin" && inAppBundleMacOS(exeDir) {
		// WR-01 (24.16 review): an empty/relative home must never yield a
		// cwd-relative root; "" lets the caller fall back explicitly.
		if home == "" || !isAbsoluteAnyOS(home) {
			return ""
		}
		return filepath.Join(home, "Library", "Application Support", "EspejoSync")
	}
	if goos == "linux" && appImageEnv != "" {
		// XDG spec: a relative XDG_DATA_HOME is invalid and ignored. When
		// neither an absolute XDG nor an absolute home is available the
		// branch needs a home it does not have → "" instead of the
		// cwd-relative ".local/share/espejosync" the old code produced.
		if xdgDataHome != "" && isAbsoluteAnyOS(xdgDataHome) {
			return filepath.Join(xdgDataHome, "espejosync")
		}
		if home == "" || !isAbsoluteAnyOS(home) {
			return ""
		}
		return filepath.Join(home, ".local", "share", "espejosync")
	}
	return ""
}

// isAbsoluteAnyOS reports whether p is absolute on Unix (leading "/") or on
// Windows (filepath.IsAbs), regardless of the host running the test binary.
// The pure core is exercised cross-GOOS on the Windows dev machine, where
// filepath.IsAbs alone would reject the Unix-shaped homes the darwin/linux
// wrappers pass at runtime.
func isAbsoluteAnyOS(p string) bool {
	if filepath.IsAbs(p) {
		return true
	}
	return strings.HasPrefix(strings.ReplaceAll(p, "\\", "/"), "/")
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
