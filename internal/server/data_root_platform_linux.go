package server

import "os"

// PlatformDataRoot returns the platform-default data root for a packaged
// install (linux wrapper of platformDefaultRoot, 24.16-01/D-24.16-03):
// under $APPIMAGE it is ${XDG_DATA_HOME:-~/.local/share}/espejosync, so
// data never lands in the ephemeral AppImage mount point.
func PlatformDataRoot(exeDir string) string {
	home, _ := os.UserHomeDir()
	return platformDefaultRoot("linux", exeDir, os.Getenv("APPIMAGE"), home, os.Getenv("XDG_DATA_HOME"))
}
