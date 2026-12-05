//go:build !windows
// +build !windows

package server

// diskUsage returns free and total bytes for the volume containing path.
func diskUsage(path string) (uint64, uint64, error) {
	return 0, 0, nil
}
