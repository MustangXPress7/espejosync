//go:build !windows

package sync

import "os"

func verifyHandleIdentityPlatform(f *os.File, expectedPath string) bool {
	return verifyHandleIdentityUnix(f, expectedPath)
}
