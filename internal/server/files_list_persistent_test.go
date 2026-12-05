package server

import (
	"net/http"
	"testing"

	"espejosync/internal/db"
)

// TestFilesListPersistent is the F-26 (D-08) handler contract: listings carry
// a per-row persistent/project flag from a single batched query, never per-row
// lookups. A marked file reports kind "persistent", a marked dir reports kind
// "project_file", and an unmarked sibling reports no flag at all.
//
// The leading-slash case is the Pitfall 1 regression: bulk marks store the
// path the UI sent ("suelto.txt", no slash) while a root listing builds
// "/suelto.txt". Without one normalization point the row silently renders the
// fallback label, so the test pins both spellings.
func TestFilesListPersistent(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "cancion.mp3")
	f.writeFile(t, "material/carpeta.txt")
	f.writeFile(t, "suelto.txt")

	// Marked through the real bulk path (stores "cancion.mp3" / "material").
	if code, _ := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       db.PersistentKindOrdinary,
		"paths":      []string{"cancion.mp3"},
	}); code != http.StatusOK {
		t.Fatalf("marking the file failed with %d", code)
	}
	if code, _ := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       db.PersistentKindProjectFile,
		"paths":      []string{"material"},
	}); code != http.StatusOK {
		t.Fatalf("marking the dir failed with %d", code)
	}
	// Stored with a leading slash on purpose: the listing must still match it.
	if err := f.database.MarkPersistentWithKind(f.project.ID, "/suelto.txt", db.PersistentKindOrdinary, true, f.ownerID); err != nil {
		t.Fatalf("marking the slashed path failed: %v", err)
	}

	code, files := f.list(t, f.ownerID, "/")
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	byName := map[string]FileEntry{}
	for _, e := range files {
		byName[e.Name] = e
	}

	file, ok := byName["cancion.mp3"]
	if !ok {
		t.Fatalf("expected cancion.mp3 in the listing, got %v", names(files))
	}
	if file.PersistentKind != db.PersistentKindOrdinary {
		t.Errorf("cancion.mp3 should report kind %q, got %q", db.PersistentKindOrdinary, file.PersistentKind)
	}

	dir, ok := byName["material"]
	if !ok {
		t.Fatalf("expected material in the listing, got %v", names(files))
	}
	if !dir.IsDir {
		t.Errorf("material should list as a directory")
	}
	if dir.PersistentKind != db.PersistentKindProjectFile {
		t.Errorf("material should report kind %q, got %q", db.PersistentKindProjectFile, dir.PersistentKind)
	}

	loose, ok := byName["suelto.txt"]
	if !ok {
		t.Fatalf("expected suelto.txt in the listing, got %v", names(files))
	}
	if loose.PersistentKind != db.PersistentKindOrdinary {
		t.Errorf("suelto.txt (stored with leading slash) should report kind %q, got %q", db.PersistentKindOrdinary, loose.PersistentKind)
	}
}

// TestFilesListPersistentUnmarkedSibling pins the negative: a file nobody
// marked carries no flag, so the frontend falls back to getFileType instead of
// rendering a wrong badge.
func TestFilesListPersistentUnmarkedSibling(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "marcado.mp3")
	f.writeFile(t, "libre.txt")

	if code, _ := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       db.PersistentKindOrdinary,
		"paths":      []string{"marcado.mp3"},
	}); code != http.StatusOK {
		t.Fatalf("marking failed with %d", code)
	}

	code, files := f.list(t, f.collabID, "/")
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	for _, e := range files {
		switch e.Name {
		case "marcado.mp3":
			if e.PersistentKind == "" {
				t.Errorf("marcado.mp3 should carry a persistent flag")
			}
		case "libre.txt":
			if e.PersistentKind != "" {
				t.Errorf("libre.txt is unmarked but reported kind %q", e.PersistentKind)
			}
		}
	}
}

// TestFilesListPersistentSubdir pins the annotation inside a subdirectory
// listing: the lookup key is the full relative entry path, not the bare name.
func TestFilesListPersistentSubdir(t *testing.T) {
	f := newFilesFixture(t)
	f.writeFile(t, "material/carpeta.txt")
	f.writeFile(t, "material/otro.txt")

	if code, _ := f.bulk(t, f.ownerID, map[string]interface{}{
		"project_id": f.project.ID,
		"action":     "edit",
		"kind":       db.PersistentKindOrdinary,
		"paths":      []string{"material/carpeta.txt"},
	}); code != http.StatusOK {
		t.Fatalf("marking failed with %d", code)
	}

	code, files := f.list(t, f.ownerID, "/material")
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	byName := map[string]FileEntry{}
	for _, e := range files {
		byName[e.Name] = e
	}
	if got := byName["carpeta.txt"].PersistentKind; got != db.PersistentKindOrdinary {
		t.Errorf("carpeta.txt should report kind %q, got %q", db.PersistentKindOrdinary, got)
	}
	if got := byName["otro.txt"].PersistentKind; got != "" {
		t.Errorf("otro.txt is unmarked but reported kind %q", got)
	}
}
