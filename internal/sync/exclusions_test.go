package sync

import (
	"os"
	"path/filepath"
	"sort"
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

func TestExclusionPatterns(t *testing.T) {
	cases := []struct {
		name string
		kind string // "file" or "dir"
		want bool
	}{
		{"Thumbs.db", "file", true},
		{"thumbs.db", "file", true},
		{"~$archivo.xlsx", "file", true},
		{"~$budget.docx", "file", true},
		{".DS_Store", "file", true},
		{"desktop.ini", "file", true},
		{"clip.mp4", "file", false},
		{"proyecto.prproj", "file", false},
		{"notes.txt", "file", false},
		{"Media Cache", "dir", true},
		{"Media Cache Files", "dir", true},
		{"Adobe Premiere Pro Video Previews", "dir", true},
		{"Adobe After Effects Disk Cache", "dir", true},
		{".git", "dir", true},
		{".pending", "dir", true},
		{".espejosync", "dir", true},
		{"footage", "dir", false},
		{"src", "dir", false},
	}
	for _, tc := range cases {
		var got bool
		if tc.kind == "dir" {
			got = ShouldIgnoreDirName(tc.name)
		} else {
			got = ShouldIgnoreFileName(tc.name)
		}
		if got != tc.want {
			t.Errorf("%s %q: got %v want %v", tc.kind, tc.name, got, tc.want)
		}
	}
}

func TestShouldIgnoreRelPath(t *testing.T) {
	if !ShouldIgnoreRelPath("media/Thumbs.db") {
		t.Error("Thumbs.db debe excluirse")
	}
	if !ShouldIgnoreRelPath("sub/~$archivo.xlsx") {
		t.Error("~$archivo.xlsx debe excluirse")
	}
	if !ShouldIgnoreRelPath("Media Cache Files/something.cfa") {
		t.Error("archivos dentro de Media Cache Files deben excluirse")
	}
	if ShouldIgnoreRelPath("media/clip.mp4") {
		t.Error("clip.mp4 no debe excluirse")
	}
}

func TestManifestExcludesPatterns(t *testing.T) {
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

	write("media/clip.mp4", "video")
	write("media/Thumbs.db", "thumbs")
	write("docs/~$archivo.xlsx", "tmp")
	write("docs/real.xlsx", "ok")
	write(".DS_Store", "ds")
	write("Media Cache Files/cache.cfa", "cache")
	write("sub/Adobe Premiere Pro Video Previews/preview.pek", "pek")

	m, err := ComputeManifest(root)
	if err != nil {
		t.Fatalf("ComputeManifest: %v", err)
	}

	mustHave := []string{"media/clip.mp4", "docs/real.xlsx"}
	for _, p := range mustHave {
		if _, ok := m[p]; !ok {
			keys := make([]string, 0, len(m))
			for k := range m { keys = append(keys, k) }
			sort.Strings(keys)
			t.Errorf("debería estar en manifiesto: %s (got=%v)", p, keys)
		}
	}
	mustNot := []string{
		"media/Thumbs.db",
		"docs/~$archivo.xlsx",
		".DS_Store",
		"Media Cache Files/cache.cfa",
		"sub/Adobe Premiere Pro Video Previews/preview.pek",
	}
	for _, p := range mustNot {
		if _, ok := m[p]; ok {
			t.Errorf("no debería estar en manifiesto: %s", p)
		}
	}
}
