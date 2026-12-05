//go:build windows
// +build windows

package server

import "golang.org/x/sys/windows"

// diskUsage returns free and total bytes for the volume containing path.
func diskUsage(path string) (uint64, uint64, error) {
	var freeBytesAvailable, totalNumberOfBytes, totalNumberOfFreeBytes uint64
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeBytesAvailable, &totalNumberOfBytes, &totalNumberOfFreeBytes); err != nil {
		return 0, 0, err
	}
	return freeBytesAvailable, totalNumberOfBytes, nil
}
