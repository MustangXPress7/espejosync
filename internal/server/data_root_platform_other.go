//go:build !darwin && !linux

package server

// PlatformDataRoot returns the platform-default data root for a packaged
// install. On Windows and every other platform there is no bundle/AppImage
// packaging in this phase, so the historical beside-exe default is kept
// untouched: always "". The pure core is deliberately not consulted.
func PlatformDataRoot(exeDir string) string {
	return ""
}
