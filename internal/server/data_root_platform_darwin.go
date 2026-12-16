package server

import "os"

// PlatformDataRoot returns the platform-default data root for a packaged
// install (darwin wrapper of platformDefaultRoot, 24.16-01/D-24.16-03):
// inside a .app bundle it is ~/Library/Application Support/EspejoSync.
// APPIMAGE/XDG inputs are meaningless on macOS and stay empty.
func PlatformDataRoot(exeDir string) string {
	home, _ := os.UserHomeDir()
	return platformDefaultRoot("darwin", exeDir, "", home, "")
}
