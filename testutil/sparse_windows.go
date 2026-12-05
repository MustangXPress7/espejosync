//go:build windows

package testutil

// createSparsePlatform is implemented in sparse_windows.go.
func createSparsePlatform(path string, size int64) error {
	return errNotImplemented
}
