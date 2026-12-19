package sync

import (
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ParseProjectFile reads a Premiere/FCPXML/KdenLive project file and returns
// referenced media paths. It degrades gracefully: malformed or unsupported
// content returns no references and no error.
func ParseProjectFile(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return []string{}, nil
	}

	// Premiere .prproj files are commonly gzip-compressed XML.
	if isGzip(data) {
		zr, zerr := gzip.NewReader(bytes.NewReader(data))
		if zerr != nil {
			return []string{}, nil
		}
		defer zr.Close()
		decoded, rerr := io.ReadAll(io.LimitReader(zr, 32<<20))
		if rerr != nil && !errorsIsUnexpectedEOF(rerr) {
			return []string{}, nil
		}
		data = decoded
	}

	refs := extractMediaRefsFromXML(data)
	out := make([]string, 0, len(refs))
	seen := map[string]bool{}
	for _, ref := range refs {
		norm := normalizeReferencedPath(ref)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
	}
	return out, nil
}

func isGzip(data []byte) bool {
	return len(data) > 2 && data[0] == 0x1f && data[1] == 0x8b
}

func errorsIsUnexpectedEOF(err error) bool {
	return err == io.ErrUnexpectedEOF
}

func extractMediaRefsFromXML(data []byte) []string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity

	var refs []string
	for {
		tok, err := dec.Token()
		if err != nil {
			// Best-effort: if XML parsing fails mid-way, return what we found.
			return refs
		}
		switch t := tok.(type) {
		case xml.StartElement:
			local := strings.ToLower(t.Name.Local)
			// Capture common media attributes.
			for _, attr := range t.Attr {
				key := strings.ToLower(attr.Name.Local)
				val := strings.TrimSpace(attr.Value)
				if val == "" {
					continue
				}
				if isMediaAttr(local, key, val) {
					refs = append(refs, val)
				}
			}
			// Capture common media path tags / KdenLive property values.
			if isMediaTag(local) || local == "property" {
				var text string
				if err := dec.DecodeElement(&text, &t); err == nil {
					text = strings.TrimSpace(text)
					if text != "" && looksLikeMediaRef(text) {
						refs = append(refs, text)
					}
				}
			}
		}
	}
}

func isMediaTag(local string) bool {
	switch local {
	case "pathurl", "mediapath", "relativepath", "filepath", "actualmediapath", "path":
		return true
	default:
		return false
	}
}

func isMediaAttr(elementLocal, attrLocal, value string) bool {
	switch attrLocal {
	case "src", "resource", "pathurl", "filepath", "relativepath":
		return looksLikeMediaRef(value)
	case "id", "name", "uid", "format", "duration", "start", "tcformat", "lanes":
		return false
	}
	// FCPXML/KdenLive can carry file refs in generic attributes on media elements.
	if (elementLocal == "asset" || elementLocal == "media-rep" || elementLocal == "clipitem" ||
		elementLocal == "file" || elementLocal == "producer" || elementLocal == "property" ||
		elementLocal == "clip" || elementLocal == "asset-clip") && looksLikeMediaRef(value) {
		return true
	}
	return false
}

func looksLikeMediaRef(value string) bool {
	v := strings.TrimSpace(value)
	if v == "" {
		return false
	}
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "data:") {
		return false
	}
	// Reject obvious non-path IDs.
	if !strings.ContainsAny(v, `/\.`) && !strings.Contains(v, ":") {
		return false
	}
	// Common project/media extensions or path-like values.
	ext := strings.ToLower(filepath.Ext(cleanPathLikeValue(v)))
	if ext != "" {
		switch ext {
		case ".mp4", ".mov", ".avi", ".mkv", ".webm", ".mxf", ".r3d", ".braw", ".ari", ".dng", ".exr",
			".mp3", ".wav", ".flac", ".aac", ".m4a", ".aif", ".aiff",
			".jpg", ".jpeg", ".png", ".tif", ".tiff", ".webp", ".bmp", ".gif", ".psd", ".ai", ".pdf",
			".prproj", ".fcpxml", ".xml", ".kdenlive", ".aep", ".drp":
			return true
		}
	}
	// Allow explicit path-like refs without a known extension only when they clearly look like local paths.
	if strings.HasPrefix(v, "/") || strings.HasPrefix(v, "./") || strings.HasPrefix(v, "../") || strings.Contains(v, "\\") {
		return true
	}
	// file: URLs are local refs.
	if strings.HasPrefix(lower, "file://") {
		return true
	}
	return false
}

func cleanPathLikeValue(v string) string {
	v = strings.TrimSpace(v)
	v = strings.Trim(v, `"'`)
	v = strings.ReplaceAll(v, "\\", "/")
	// Strip file URL prefix.
	lower := strings.ToLower(v)
	switch {
	case strings.HasPrefix(lower, "file://localhost/"):
		v = v[len("file://localhost"):] // keep leading slash
	case strings.HasPrefix(lower, "file:///"):
		// file:///C:/foo or file:///Volumes/foo
		rest := v[len("file://"):] // keep /C:/... or /Volumes/...
		// Windows drive form /C:/...
		if len(rest) >= 3 && rest[0] == '/' && ((rest[1] >= 'a' && rest[1] <= 'z') || (rest[1] >= 'A' && rest[1] <= 'Z')) && rest[2] == ':' {
			v = rest[1:]
		} else {
			v = rest
		}
	case strings.HasPrefix(lower, "file://"):
		v = v[len("file://"):]
	}
	// Normalize accidental /C:/... to C:/...
	if len(v) >= 4 && v[0] == '/' && ((v[1] >= 'a' && v[1] <= 'z') || (v[1] >= 'A' && v[1] <= 'Z')) && v[2] == ':' && v[3] == '/' {
		v = v[1:]
	}
	// Drop query/fragment from URL-like refs.
	if i := strings.IndexAny(v, "?#"); i >= 0 {
		v = v[:i]
	}
	return v
}

func normalizeReferencedPath(ref string) string {
	v := cleanPathLikeValue(ref)
	if v == "" {
		return ""
	}
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "data:") {
		return ""
	}
	// Keep as slash path.
	v = strings.ReplaceAll(v, "\\", "/")
	// Windows absolute path like C:/foo/bar.mov -> keep full but normalized.
	// Also UNC paths //server/share.
	if isWindowsAbs(v) || strings.HasPrefix(v, "//") {
		return filepath.ToSlash(filepath.Clean(v))
	}
	// POSIX absolute path /foo/bar.mov: keep absolute (caller compares carefully).
	if strings.HasPrefix(v, "/") {
		return filepath.ToSlash(filepath.Clean(v))
	}
	// Relative path.
	clean := filepath.ToSlash(filepath.Clean(v))
	clean = strings.TrimPrefix(clean, "./")
	if clean == "." || clean == "" {
		return ""
	}
	return clean
}

func isWindowsAbs(v string) bool {
	if len(v) < 3 {
		return false
	}
	drive := v[0]
	return ((drive >= 'a' && drive <= 'z') || (drive >= 'A' && drive <= 'Z')) && v[1] == ':' && (v[2] == '/' || v[2] == '\\')
}

// FindMissingMedia compares referenced media paths against files present under
// projectRoot. It returns missing references (normalized, relative when possible).
// It degrades gracefully: empty input returns an empty list.
func FindMissingMedia(projectRoot string, referenced []string) ([]string, error) {
	if len(referenced) == 0 {
		return []string{}, nil
	}
	rootAbs, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}
	missing := make([]string, 0)
	seen := map[string]bool{}
	for _, ref := range referenced {
		norm := normalizeReferencedPath(ref)
		if norm == "" {
			continue
		}
		exists, display := referencedExists(rootAbs, norm)
		if exists {
			continue
		}
		if display == "" {
			display = norm
		}
		if seen[display] {
			continue
		}
		seen[display] = true
		missing = append(missing, display)
	}
	sort.Strings(missing)
	return missing, nil
}

func referencedExists(projectRootAbs, ref string) (bool, string) {
	// Absolute paths: check as-is.
	if filepath.IsAbs(ref) || isWindowsAbs(ref) || strings.HasPrefix(ref, "//") {
		candidate := filepath.FromSlash(ref)
		if _, err := os.Stat(candidate); err == nil {
			return true, filepath.ToSlash(ref)
		}
		// Also try mapping a foreign absolute path to basename under project root.
		base := filepath.Base(candidate)
		if base != "." && base != string(filepath.Separator) && base != "" {
			local := filepath.Join(projectRootAbs, base)
			if _, err := os.Stat(local); err == nil {
				return true, filepath.ToSlash(base)
			}
		}
		return false, filepath.ToSlash(ref)
	}

	cleanRel := filepath.Clean(filepath.FromSlash(ref))
	candidate := filepath.Join(projectRootAbs, cleanRel)
	if _, err := os.Stat(candidate); err == nil {
		rel, relErr := filepath.Rel(projectRootAbs, candidate)
		if relErr == nil {
			return true, filepath.ToSlash(rel)
		}
		return true, filepath.ToSlash(ref)
	}

	// Fallback: ignore leading ../ segments (common in project exports).
	trimmed := strings.TrimPrefix(filepath.ToSlash(cleanRel), "../")
	for strings.HasPrefix(trimmed, "../") {
		trimmed = strings.TrimPrefix(trimmed, "../")
	}
	if trimmed != "" && trimmed != filepath.ToSlash(cleanRel) {
		alt := filepath.Join(projectRootAbs, filepath.FromSlash(trimmed))
		if _, err := os.Stat(alt); err == nil {
			return true, filepath.ToSlash(trimmed)
		}
	}

	return false, filepath.ToSlash(filepath.Clean(filepath.FromSlash(ref)))
}
