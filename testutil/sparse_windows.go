//go:build windows

package testutil

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// fileEndOfFileInfo mirrors FILE_END_OF_FILE_INFO for SetFileInformationByHandle.
type fileEndOfFileInfo struct {
	EndOfFile int64
}

// createSparsePlatform creates a sparse file on Windows. The handle is marked
// sparse (FSCTL_SET_SPARSE) so unwritten ranges allocate no blocks, then its
// end of file is set with SetFileInformationByHandle (FileEndOfFileInfo); no
// content is written. The handle is always closed.
func createSparsePlatform(path string, size int64) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("testutil: create sparse file: %w", err)
	}
	defer f.Close()

	h := windows.Handle(f.Fd())

	var bytesReturned uint32
	if err := windows.DeviceIoControl(h, windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &bytesReturned, nil); err != nil {
		return fmt.Errorf("testutil: FSCTL_SET_SPARSE: %w", err)
	}

	info := fileEndOfFileInfo{EndOfFile: size}
	if err := windows.SetFileInformationByHandle(h, windows.FileEndOfFileInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return fmt.Errorf("testutil: SetFileInformationByHandle FileEndOfFileInfo: %w", err)
	}
	return nil
}
