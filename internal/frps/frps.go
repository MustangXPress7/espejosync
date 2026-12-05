package frps

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

var (
	extractedPath string
	extractOnce   sync.Once
	extractErr    error
)

// Extract writes the embedded frps binary to a temp location and returns its
// path. The binary is extracted only once per process lifetime; if a previous
// run already left it there (e.g. another EspejoSync instance), it is reused so
// an in-use exe never blocks startup.
func Extract() (string, error) {
	extractOnce.Do(func() {
		tmpDir := os.TempDir()
		name := "espejosync-frps"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		dst := filepath.Join(tmpDir, name)

		if fi, err := os.Stat(dst); err == nil && fi.Size() == int64(len(binary)) {
			extractedPath = dst
			return
		}
		if err := os.WriteFile(dst, binary, 0755); err != nil {
			extractErr = fmt.Errorf("failed to write frps binary: %w", err)
			return
		}
		extractedPath = dst
	})
	return extractedPath, extractErr
}