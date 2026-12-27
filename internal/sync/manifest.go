package sync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FileCategory represents the fingerprint category of a file.
type FileCategory string

const (
	CategoryProyecto FileCategory = "proyecto"
	CategoryRecurso  FileCategory = "recurso"
)

// categorizeExtension returns the fingerprint category for a file extension.
// Empty or unknown extensions default to the provided defaultCat parameter.
func CategorizeExtension(path string, defaultCat string) FileCategory {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".mp4", ".mov", ".avi", ".mkv", ".webm", ".mp3", ".wav", ".flac", ".pdf", ".psd", ".ai", ".eps",
		".jpg", ".jpeg", ".png", ".tiff", ".tif", ".webp", ".bmp", ".gif", ".m4a", ".aac", ".raw", ".braw", ".r3d", ".mxf", ".exr", ".dng":
		return CategoryRecurso
	case ".prproj", ".drp", ".fcpxml", ".xml", ".aep", ".kdenlive", ".veg", ".tscproj", ".cpr", ".npr",
		".blend", ".ma", ".mb", ".max", ".c4d", ".hip", ".nk", ".comp":
		return CategoryProyecto
	default:
		if defaultCat == "proyecto" {
			return CategoryProyecto
		}
		return CategoryRecurso
	}
}

// IgnoredDirs are never part of a project tree nor sync'd.
var IgnoredDirs = map[string]bool{
	".pending":   true,
	".espejosync": true,
	".git":       true,
}

// FileMeta describes a single file in a manifest.
type FileMeta struct {
	Hash  string `json:"h"`
	Size  int64  `json:"s"`
	MTime int64  `json:"m"`
}

// Manifest maps relative slash paths to file metadata.
type Manifest map[string]FileMeta

// Marshal serializes the manifest deterministically (sorted keys).
func (m Manifest) Marshal() string {
	if m == nil {
		return "{}"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		fm, _ := json.Marshal(m[k])
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(fm)
	}
	b.WriteByte('}')
	return b.String()
}

// LoadManifest parses a manifest from its serialized form.
func LoadManifest(data string) (Manifest, error) {
	m := Manifest{}
	if strings.TrimSpace(data) == "" {
		return m, nil
	}
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		return nil, err
	}
	return m, nil
}

// HashFile returns the SHA-256 of a file's contents.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := CopyLarge(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// CleanRel normalizes an absolute path into a relative slash path and guards
// against path traversal outside root.
func CleanRel(root, abs string) (string, error) {
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	if rel == "." {
		return "", nil
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("path escapes root: %s", rel)
	}
	return rel, nil
}

// SanitizeFilename replaces characters that are invalid in Windows filenames
// with safe alternatives. The invalid characters are: < > : " / \ | ? *
// and control characters (0-31). This ensures .part files can be created
// on Windows even when the original filename contains problematic characters.
func SanitizeFilename(name string) string {
	// Replace invalid Windows filename characters
	replacer := strings.NewReplacer(
		"<", "＜",
		">", "＞",
		":", "：",
		"\"", "＂",
		"/", "／",
		"\\", "＼",
		"|", "｜",
		"?", "？",
		"*", "＊",
	)
	result := replacer.Replace(name)
	// Remove control characters (0-31)
	var b strings.Builder
	b.Grow(len(result))
	for _, r := range result {
		if r >= 32 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ComputeManifest walks root and builds a manifest of all files, ignoring
// sync metadata dirs.
func ComputeManifest(root string) (Manifest, error) {
	return ComputeManifestCached(root, nil)
}

// HashCacheMinSize is the size from which a file may reuse the baseline hash
// when size and mtime (seconds) match. Files smaller than this are always
// re-hashed: they are cheap to read, and a same-size edit inside the same
// second would otherwise be invisible to ComputeDelta — the collaborator then
// reports 0 changes forever because a zero-op push never advances the baseline.
// Large media keeps the size+mtime fast path (tens of GB would be unbearable).
const HashCacheMinSize int64 = 1 << 20

// ComputeManifestCached walks root and builds a manifest of all files, ignoring
// sync metadata dirs and default name/pattern exclusions. For files whose size
// and modification time match the baseline manifest the stored hash is reused,
// so only new or changed files are re-hashed. This is a large win for trees
// with big media files that rarely change.
func ComputeManifestCached(root string, baseline Manifest) (Manifest, error) {
	m := Manifest{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if path != root && ShouldIgnoreDirName(info.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if ShouldIgnoreFileName(info.Name()) {
			return nil
		}
		rel, err := CleanRel(root, path)
		if err != nil || rel == "" {
			return nil
		}
		if b, ok := baseline[rel]; ok && b.Size == info.Size() && b.MTime == info.ModTime().Unix() && info.Size() >= HashCacheMinSize {
			m[rel] = b
			return nil
		}
		hash, err := HashFile(path)
		if err != nil {
			return err
		}
		m[rel] = FileMeta{Hash: hash, Size: info.Size(), MTime: info.ModTime().Unix()}
		return nil
	})
	return m, err
}
