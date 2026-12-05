package server

import (
	"fmt"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// projectUsedBytes returns the total size of regular files under projectDir,
// excluding the internal .espejosync workspace (upload blobs, review snapshots).
func projectUsedBytes(projectDir string) (int64, error) {
	var total int64
	err := filepath.Walk(projectDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if info.IsDir() {
			if path != projectDir && info.Name() == ".espejosync" {
				return filepath.SkipDir
			}
			return nil
		}
		total += info.Size()
		return nil
	})
	return total, err
}

// pushDeltaBytes computes the net growth in bytes from an incoming push.
// For each upload/move op it compares the uploaded file size against the
// existing destination on disk; overwrites contribute only the difference.
func pushDeltaBytes(projectDir string, ops []sync.Op, form *multipart.Form) (int64, error) {
	var growth int64
	for _, op := range ops {
		if op.Type != "upload" && op.Type != "move" {
			continue
		}
		rel := strings.TrimPrefix(filepath.ToSlash(op.Path), "/")
		var partSize int64
		if form != nil && form.File != nil {
			if parts := form.File[rel]; len(parts) > 0 {
				partSize = parts[0].Size
			}
		}
		existing := int64(0)
		if rel != "" {
			if info, err := os.Stat(filepath.Join(projectDir, filepath.FromSlash(rel))); err == nil && !info.IsDir() {
				existing = info.Size()
			}
		}
		if d := partSize - existing; d > 0 {
			growth += d
		}
	}
	return growth, nil
}

// enforceProjectQuota checks that adding growthBytes to a project stays
// within its configured quota (nil = unlimited). Returns a user-facing
// Spanish error if the quota would be exceeded.
func enforceProjectQuota(project *db.Project, projectDir string, growthBytes int64) error {
	if project.QuotaBytes == nil || *project.QuotaBytes <= 0 || growthBytes <= 0 {
		return nil
	}
	used, err := projectUsedBytes(projectDir)
	if err != nil {
		// Quota accounting is best-effort; never block on stat errors.
		return nil
	}
	if used+growthBytes > *project.QuotaBytes {
		return fmt.Errorf("cuota del proyecto '%s' superada: el envío añadirá %s y el límite es %s",
			project.Name, humanIBytes(growthBytes), humanIBytes(*project.QuotaBytes))
	}
	return nil
}
