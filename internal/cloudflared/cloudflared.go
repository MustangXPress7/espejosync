package cloudflared

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

//go:embed cloudflared.exe
var binary []byte

var (
	extractedPath string
	extractOnce   sync.Once
	extractErr    error
)

// Extract writes the embedded cloudflared.exe to a temp location and returns
// its path. The binary is extracted only once per process lifetime; if a
// previous run already left it there (e.g. another EspejoSync instance), it is
// reused instead of overwritten so an in-use exe never blocks startup.
func Extract() (string, error) {
	extractOnce.Do(func() {
		tmpDir := os.TempDir()
		dst := filepath.Join(tmpDir, "espejosync-cloudflared.exe")

		if fi, err := os.Stat(dst); err == nil && fi.Size() == int64(len(binary)) {
			extractedPath = dst
			return
		}
		if err := os.WriteFile(dst, binary, 0755); err != nil {
			extractErr = fmt.Errorf("failed to write cloudflared binary: %w", err)
			return
		}
		extractedPath = dst
	})
	return extractedPath, extractErr
}
