package sync

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ScanProjectExtensions recorre el árbol del proyecto y cuenta cuántos
// archivos hay por extensión. Las carpetas internas del sync (.git, .pending,
// .espejosync) se omiten. La clave es la extensión en minúsculas con punto
// (p. ej. ".mp4"); los archivos sin extensión usan "".
func ScanProjectExtensions(projectRoot string) (map[string]int, error) {
	counts := make(map[string]int)
	err := filepath.Walk(projectRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if path != projectRoot && ShouldIgnoreDirName(info.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(info.Name()))
		counts[ext]++
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

// SortedExtensionCounts devuelve las extensiones ordenadas por nombre para un
// mapa de recuentos. Útil para renderizado estable.
func SortedExtensionCounts(counts map[string]int) []string {
	exts := make([]string, 0, len(counts))
	for ext := range counts {
		exts = append(exts, ext)
	}
	sort.Strings(exts)
	return exts
}

// DefaultIgnoreFileNames son nombres de archivo (case-insensitive) que se
// excluyen por defecto: basura de SO/Office. No son reglas por colaborador ni
// "lista negra" global de hosting; son higiene local del espacio de trabajo.
var DefaultIgnoreFileNames = []string{
	"Thumbs.db",
	".DS_Store",
	"desktop.ini",
	".localized",
}

// DefaultIgnoreFilePatterns son patrones de nombre de archivo (globs simples,
// case-insensitive) excluidos por defecto.
var DefaultIgnoreFilePatterns = []string{
	"~$*", // temporales de Office
}

// DefaultIgnoreDirNames son carpetas de caché/basura excluidas por defecto.
// Incluye las internas del sync y cachés típicas de Adobe/NLE.
var DefaultIgnoreDirNames = []string{
	".pending",
	".espejosync",
	".git",
	"Media Cache",
	"Media Cache Files",
	"Adobe Premiere Pro Video Previews",
	"Adobe Premiere Pro Audio Previews",
	"Adobe Premiere Pro Captured Audio",
	"Adobe Premiere Pro Captured Video",
	"Adobe After Effects Disk Cache",
	"Team Projects Cache",
}

// DefaultIgnoreDirPatterns son patrones de carpeta (globs simples,
// case-insensitive) excluidos por defecto.
var DefaultIgnoreDirPatterns = []string{
	"Adobe * Cache*",
	"*_Previews",
}

// ShouldIgnoreFileName indica si un nombre de archivo debe excluirse por los
// patrones por defecto (nombre exacto o glob simple).
func ShouldIgnoreFileName(name string) bool {
	lower := strings.ToLower(name)
	for _, n := range DefaultIgnoreFileNames {
		if lower == strings.ToLower(n) {
			return true
		}
	}
	for _, p := range DefaultIgnoreFilePatterns {
		if matchSimpleGlob(strings.ToLower(p), lower) {
			return true
		}
	}
	return false
}

// ShouldIgnoreDirName indica si una carpeta debe excluirse por defecto (nombre
// interno del sync o carpeta de caché conocida/patrón).
func ShouldIgnoreDirName(name string) bool {
	if IgnoredDirs[name] {
		return true
	}
	lower := strings.ToLower(name)
	for _, n := range DefaultIgnoreDirNames {
		if lower == strings.ToLower(n) {
			return true
		}
	}
	for _, p := range DefaultIgnoreDirPatterns {
		if matchSimpleGlob(strings.ToLower(p), lower) {
			return true
		}
	}
	return false
}

// ShouldIgnoreRelPath indica si una ruta relativa (slash) debe excluirse por
// patrón de nombre de archivo o por carpeta en alguno de sus segmentos.
func ShouldIgnoreRelPath(rel string) bool {
	rel = filepath.ToSlash(rel)
	parts := strings.Split(rel, "/")
	for _, part := range parts[:len(parts)-1] {
		if ShouldIgnoreDirName(part) {
			return true
		}
	}
	base := parts[len(parts)-1]
	return ShouldIgnoreFileName(base)
}

// matchSimpleGlob hace matching case-sensitive sobre strings ya normalizadas
// (el llamador pasa minúsculas). Soporta solo '*' como comodín.
func matchSimpleGlob(pattern, value string) bool {
	if pattern == "*" {
		return true
	}
	if !strings.Contains(pattern, "*") {
		return pattern == value
	}
	parts := strings.Split(pattern, "*")
	// Debe empezar por el primer fragmento
	if parts[0] != "" {
		if !strings.HasPrefix(value, parts[0]) {
			return false
		}
		value = value[len(parts[0]):]
	}
	// y terminar por el último
	last := parts[len(parts)-1]
	if last != "" {
		if !strings.HasSuffix(value, last) {
			return false
		}
		value = value[:len(value)-len(last)]
	}
	// los intermedios deben aparecer en orden
	for _, mid := range parts[1 : len(parts)-1] {
		if mid == "" {
			continue
		}
		idx := strings.Index(value, mid)
		if idx < 0 {
			return false
		}
		value = value[idx+len(mid):]
	}
	return true
}
