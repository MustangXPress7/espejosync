package sync

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanProjectExtensions(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("MkdirAll(%s): %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("WriteFile(%s): %v", rel, err)
		}
	}

	write("a/b/clip.MP4", "v")
	write("a/b/otro.mp4", "v")
	write("proj.prproj", "p")
	write("notas.txt", "n")
	write("sin_extension", "x")
	// ignorados por directorio interno
	write(".git/config", "g")
	write(".pending/tmp.bin", "p")
	write(".espejosync/meta.json", "m")

	got, err := ScanProjectExtensions(root)
	if err != nil {
		t.Fatalf("ScanProjectExtensions: %v", err)
	}

	want := map[string]int{
		".mp4":    2,
		".prproj": 1,
		".txt":    1,
		"":        1,
	}
	if len(got) != len(want) {
		t.Fatalf("len: got %#v, want %#v", got, want)
	}
	for ext, n := range want {
		if got[ext] != n {
			t.Errorf("ext %q: got %d, want %d (all=%#v)", ext, got[ext], n, got)
		}
	}
	for _, ignored := range []string{".bin", ".json"} {
		if _, ok := got[ignored]; ok {
			t.Errorf("extensión de dir interno no debe aparecer: %s en %#v", ignored, got)
		}
	}
}
