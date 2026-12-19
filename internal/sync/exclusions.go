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
			if path != projectRoot && IgnoredDirs[info.Name()] {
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
