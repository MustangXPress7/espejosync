package sync

import (
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ParseProjectFile reads a project file (.prproj, .fcpxml, .kdenlive) and
// returns the referenced media paths (clips/audio) it contains. It is
// best-effort: on parse errors or unknown formats it returns (nil, nil) so the
// caller can degrade gracefully without blocking the send (INV-04: local
// validation only).
func ParseProjectFile(path string) ([]string, error) {
	lower := strings.ToLower(filepath.Ext(path))
	switch lower {
	case ".prproj", ".fcpxml", ".kdenlive", ".xml":
		return parseXMLProjectFile(path)
	default:
		return nil, nil
	}
}

func parseXMLProjectFile(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// .prproj files are often gzip-compressed XML.
	if len(b) >= 2 && b[0] == 0x1f && b[1] == 0x8b {
		zr, zerr := gzip.NewReader(bytes.NewReader(b))
		if zerr == nil {
			decompressed, rerr := io.ReadAll(io.LimitReader(zr, 32<<20)) // cap at 32MB
			_ = zr.Close()
			if rerr == nil {
				b = decompressed
			}
		}
	}
	// If it still doesn't look like XML, give up gracefully.
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 || (trimmed[0] != '<' && !bytes.Contains(trimmed[:minInt(256, len(trimmed))], []byte("<?xml"))) {
		return nil, nil
	}
	return extractMediaRefsFromXML(bytes.NewReader(trimmed)), nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// extractMediaRefsFromXML walks XML tokens and collects values that look like
// media file references (path/relativePath/url attributes and character data
// for path-like elements). It never errors; malformed XML just yields what was
// parsed so far.
func extractMediaRefsFromXML(r io.Reader) []string {
	dec := xml.NewDecoder(r)
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	seen := map[string]struct{}{}
	var out []string

	add := func(v string) {
		v = cleanMediaRef(v)
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}

	pathAttrNames := map[string]bool{
		"path": true, "filepath": true, "file": true, "src": true, "url": true,
		"relativepath": true, "fullpath": true, "absolutepath": true,
		"resource": true, "media": true, "clip": true,
	}
	pathElemNames := map[string]bool{
		"pathurl": true, "path": true, "filepath": true, "file": true,
		"relativepath": true, "media": true, "clip": true,
	}

	var currentElem string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			currentElem = strings.ToLower(t.Name.Local)
			for _, a := range t.Attr {
				name := strings.ToLower(a.Name.Local)
				if pathAttrNames[name] || looksLikeMediaPath(a.Value) {
					add(a.Value)
				}
			}
		case xml.CharData:
			text := string(t)
			if pathElemNames[currentElem] || looksLikeMediaPath(text) {
				add(text)
			}
		case xml.EndElement:
			currentElem = ""
		}
	}
	return out
}

func cleanMediaRef(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	// Strip file:// URL prefix.
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "file://") {
		v = v[len("file://"):]
		// Windows file:///C:/...
		v = strings.TrimPrefix(v, "/")
	}
	// Decode very common URL-encoded space.
	v = strings.ReplaceAll(v, "%20", " ")
	v = strings.TrimSpace(v)
	// Ignore obvious non-paths / internal ids.
	if v == "" || strings.HasPrefix(v, "#") {
		return ""
	}
	// Must look like a media path to avoid capturing random XML values.
	if !looksLikeMediaPath(v) {
		return ""
	}
	// Normalize slashes.
	v = strings.ReplaceAll(v, "\\", "/")
	return v
}

var mediaExts = map[string]bool{
	".mp4": true, ".mov": true, ".avi": true, ".mkv": true, ".webm": true,
	".mxf": true, ".mp3": true, ".wav": true, ".flac": true, ".aac": true,
	".m4a": true, ".jpg": true, ".jpeg": true, ".png": true, ".tif": true,
	".tiff": true, ".webp": true, ".bmp": true, ".gif": true, ".psd": true,
	".ai": true, ".exr": true, ".dng": true, ".raw": true, ".braw": true,
	".r3d": true, ".crm": true, ".ari": true,
}

func looksLikeMediaPath(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "file://") {
		lower = strings.ReplaceAll(lower, "%20", " ")
	}
	ext := strings.ToLower(filepath.Ext(strings.ReplaceAll(lower, "\\", "/")))
	if ext == "" {
		return false
	}
	return mediaExts[ext]
}

// FindMissingMedia compares referenced media paths against files actually
// present under projectRoot. It returns the referenced values (normalized for
// display) that could not be resolved to an existing file. Comparison is
// best-effort and never errors fatally: unreadable entries are skipped.
func FindMissingMedia(projectRoot string, referenced []string) ([]string, error) {
	if len(referenced) == 0 {
		return nil, nil
	}
	// Build a set of existing relative paths (lowercased) and basenames for fallback.
	existingRel := map[string]bool{}
	existingBase := map[string]int{}
	_ = filepath.Walk(projectRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if path != projectRoot && IgnoredDirs[info.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := CleanRel(projectRoot, path)
		if rerr != nil || rel == "" {
			return nil
		}
		rel = strings.ToLower(rel)
		existingRel[rel] = true
		base := strings.ToLower(filepath.Base(rel))
		existingBase[base]++
		return nil
	})

	seen := map[string]struct{}{}
	var missing []string
	for _, ref := range referenced {
		norm := strings.ReplaceAll(strings.TrimSpace(ref), "\\", "/")
		if norm == "" {
			continue
		}
		// Try relative-to-root resolution (also when ref is absolute, try its tail).
		candidates := candidateRelPaths(projectRoot, norm)
		found := false
		for _, c := range candidates {
			if existingRel[strings.ToLower(c)] {
				found = true
				break
			}
		}
		if !found {
			// Fallback: unique basename match counts as present.
			base := strings.ToLower(filepath.Base(norm))
			if base != "" && existingBase[base] == 1 {
				found = true
			}
		}
		if found {
			continue
		}
		display := norm
		// Prefer a short display: basename when absolute/long.
		if filepath.IsAbs(ref) || strings.Contains(norm, ":/") {
			display = filepath.Base(norm)
		}
		key := strings.ToLower(display)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		missing = append(missing, display)
	}
	return missing, nil
}

func candidateRelPaths(projectRoot, ref string) []string {
	ref = strings.TrimPrefix(ref, "./")
	var out []string
	// As-is relative.
	out = append(out, strings.TrimPrefix(ref, "/"))
	// If absolute, try to strip projectRoot prefix.
	cleanRoot := filepath.ToSlash(filepath.Clean(projectRoot))
	cleanRef := ref
	if strings.HasPrefix(strings.ToLower(cleanRef), strings.ToLower(cleanRoot)+"/") {
		out = append(out, cleanRef[len(cleanRoot)+1:])
	}
	// Handle Windows absolute like C:/...
	if len(cleanRef) > 2 && cleanRef[1] == ':' {
		parts := strings.Split(strings.TrimPrefix(cleanRef[2:], "/"), "/")
		for i := 1; i < len(parts); i++ {
			out = append(out, strings.Join(parts[i:], "/"))
		}
	}
	return out
}

// CheckProjectMediaMissing scans project files present in the local changes
// (or all project files in the tree) and reports media references that are
// missing under projectRoot. It never returns a fatal error for parse issues;
// it returns what it could determine.
func CheckProjectMediaMissing(projectRoot string, changedPaths []string) ([]string, error) {
	// Collect project files to inspect.
	toScan := map[string]bool{}
	for _, p := range changedPaths {
		if isProjectFile(p) {
			toScan[p] = true
		}
	}
	// Also scan project files already in the tree (a changed/missing clip may be
	// referenced by an existing .prproj).
	_ = filepath.Walk(projectRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if path != projectRoot && IgnoredDirs[info.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := CleanRel(projectRoot, path)
		if rerr != nil || rel == "" {
			return nil
		}
		if isProjectFile(rel) {
			toScan[rel] = true
		}
		return nil
	})
	if len(toScan) == 0 {
		return nil, nil
	}
	var refs []string
	for rel := range toScan {
		abs := filepath.Join(projectRoot, filepath.FromSlash(rel))
		r, err := ParseProjectFile(abs)
		if err != nil {
			// Graceful degradation: unreadable/unparseable project file -> no block.
			continue
		}
		refs = append(refs, r...)
	}
	return FindMissingMedia(projectRoot, refs)
}

func isProjectFile(rel string) bool {
	ext := strings.ToLower(filepath.Ext(rel))
	switch ext {
	case ".prproj", ".fcpxml", ".kdenlive":
		return true
	default:
		return false
	}
}
