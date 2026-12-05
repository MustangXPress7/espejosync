package sync

import (
	"os"
	"path/filepath"
	"testing"
)

func TestApplyDeltaDeleteParksFileInTrash(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "escenas", "final.mp4"), "contenido")

	trashed, err := ApplyDeltaWithTrash(root, "", []Op{{Type: "delete", Path: "escenas/final.mp4"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(trashed) != 1 {
		t.Fatalf("expected 1 trashed file, got %v", trashed)
	}

	if _, err := os.Stat(filepath.Join(root, "escenas", "final.mp4")); !os.IsNotExist(err) {
		t.Fatalf("original path must be gone from the tree: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "escenas")); !os.IsNotExist(err) {
		t.Fatalf("empty parent directory must be pruned: %v", err)
	}

	entry := trashed[0]
	if entry.OriginalPath != "escenas/final.mp4" {
		t.Errorf("original path = %q", entry.OriginalPath)
	}
	if !IsTrashPath(filepath.Join(root, filepath.FromSlash(entry.TrashPath))) {
		t.Errorf("trash path %q is not inside the trash", entry.TrashPath)
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(entry.TrashPath)))
	if err != nil || string(data) != "contenido" {
		t.Fatalf("content not preserved: %v %q", err, data)
	}

	// The trash lives under .espejosync, which the manifest excludes, so a
	// parked file can never come back as live content on the next pull.
	m, err := ComputeManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 0 {
		t.Errorf("trashed file leaked into the manifest: %v", m)
	}
}

func TestApplyDeltaDeleteOfMissingFileRegistersNothing(t *testing.T) {
	root := t.TempDir()
	trashed, err := ApplyDeltaWithTrash(root, "", []Op{{Type: "delete", Path: "nunca-existio.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(trashed) != 0 {
		t.Fatalf("a missing file must not leave a trash entry, got %v", trashed)
	}
}

func TestTrashKeepsBothDeletionsOfTheSamePath(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "v1")

	first, err := ApplyDeltaWithTrash(root, "", []Op{{Type: "delete", Path: "a.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "v2")
	second, err := ApplyDeltaWithTrash(root, "", []Op{{Type: "delete", Path: "a.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("expected one entry per delete, got %v and %v", first, second)
	}
	if first[0].TrashPath == second[0].TrashPath {
		t.Fatalf("the second delete overwrote the first: %q", first[0].TrashPath)
	}
	for i, entry := range []TrashedFile{first[0], second[0]} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(entry.TrashPath)))
		if err != nil {
			t.Fatalf("entry %d unreadable: %v", i, err)
		}
		want := "v1"
		if i == 1 {
			want = "v2"
		}
		if string(data) != want {
			t.Errorf("entry %d holds %q, want %q", i, data, want)
		}
	}
}

func TestApplyDeltaDeleteStillRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	if _, err := ApplyDeltaWithTrash(root, "", []Op{{Type: "delete", Path: "../../etc/passwd"}}); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
}

func TestRestoreFromTrashMovesBackAndRenamesOnConflict(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "escenas", "a.mp4"), "viejo")

	trashed, err := ApplyDeltaWithTrash(root, "", []Op{{Type: "delete", Path: "escenas/a.mp4"}})
	if err != nil {
		t.Fatal(err)
	}

	// Nothing in the way: the restore lands on the original path.
	restored, err := RestoreFromTrash(root, trashed[0].TrashPath, trashed[0].OriginalPath)
	if err != nil {
		t.Fatal(err)
	}
	if restored != "escenas/a.mp4" {
		t.Fatalf("restored to %q, want the original path", restored)
	}
	if _, err := os.Stat(filepath.Join(root, "escenas", "a.mp4")); err != nil {
		t.Fatalf("restore did not put the file back: %v", err)
	}

	// Something took the path meanwhile: the restore lands beside it.
	writeFile(t, filepath.Join(root, "escenas", "a.mp4"), "nuevo")
	trashed2, err := ApplyDeltaWithTrash(root, "", []Op{{Type: "delete", Path: "escenas/a.mp4"}})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "escenas", "a.mp4"), "llega-tarde")
	restored2, err := RestoreFromTrash(root, trashed2[0].TrashPath, trashed2[0].OriginalPath)
	if err != nil {
		t.Fatal(err)
	}
	if restored2 == "escenas/a.mp4" {
		t.Fatal("restore overwrote the file that arrived meanwhile")
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(restored2)))
	if err != nil || string(data) != "nuevo" {
		t.Fatalf("restored content wrong: %v %q", err, data)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "escenas", "a.mp4")); string(data) != "llega-tarde" {
		t.Fatalf("the later file was clobbered: %q", data)
	}
}

func TestPurgeFromTrashRefusesPathsOutsideTheTrash(t *testing.T) {
	root := t.TempDir()
	victim := filepath.Join(root, "documentos", "importante.txt")
	writeFile(t, victim, "no tocar")
	if err := PurgeFromTrash(victim); err == nil {
		t.Fatal("expected the purge guard to refuse a live path")
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("the refused purge deleted the file anyway: %v", err)
	}

	trashed, err := ApplyDeltaWithTrash(root, "", []Op{{Type: "delete", Path: "documentos/importante.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(root, filepath.FromSlash(trashed[0].TrashPath))
	if err := PurgeFromTrash(abs); err != nil {
		t.Fatalf("purge of a real trash file failed: %v", err)
	}
	if _, err := os.Stat(abs); !os.IsNotExist(err) {
		t.Fatalf("trashed file still on disk: %v", err)
	}
	// Purging again is not an error: the purge job must not wedge on a file
	// somebody already removed by hand.
	if err := PurgeFromTrash(abs); err != nil {
		t.Fatalf("second purge should be a no-op, got %v", err)
	}
}
