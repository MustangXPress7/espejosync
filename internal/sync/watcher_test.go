package sync

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeWorkspaceFile(t *testing.T, dir, rel, content string) string {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", rel, err)
	}
	return path
}

func assertOps(t *testing.T, changes []WorkspaceChange, want map[string]string) {
	t.Helper()
	got := make(map[string]string, len(changes))
	for _, ch := range changes {
		if _, dup := got[ch.Path]; dup {
			t.Fatalf("evento duplicado para %s: %+v", ch.Path, changes)
		}
		got[ch.Path] = ch.Op
	}
	if len(got) != len(want) {
		t.Fatalf("eventos: got %+v, want %+v", got, want)
	}
	for path, op := range want {
		if got[path] != op {
			t.Errorf("evento de %s: got %q, want %q (todos: %+v)", path, got[path], op, got)
		}
	}
}

func TestWatcherDetectsCreateModifyDelete(t *testing.T) {
	root := t.TempDir()
	// El fichero previo entra en la instantanea inicial: no debe notificarse.
	writeWorkspaceFile(t, root, "already-here.mov", "base")

	var notified []WorkspaceChange
	w, err := WatchWorkspace(root, func(relPath, op string) {
		notified = append(notified, WorkspaceChange{Path: relPath, Op: op})
	})
	if err != nil {
		t.Fatalf("WatchWorkspace: %v", err)
	}
	if got := w.Scan(nil); len(got) != 0 {
		t.Fatalf("primer barrido sin cambios: got %+v", got)
	}

	writeWorkspaceFile(t, root, "take01/clip.mov", "v1")
	changes := w.Scan(nil)
	assertOps(t, changes, map[string]string{"take01/clip.mov": WorkspaceOpCreate})
	if len(notified) != 1 || notified[0].Path != "take01/clip.mov" || notified[0].Op != WorkspaceOpCreate {
		t.Fatalf("callback no recibio el create: %+v", notified)
	}

	// mtime explicito: el test no depende de la resolucion temporal del FS.
	clip := filepath.Join(root, "take01", "clip.mov")
	later := time.Unix(1_700_000_100, 0)
	if err := os.Chtimes(clip, later, later); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	if err := os.WriteFile(clip, []byte("v2-con-cambio"), 0o644); err != nil {
		t.Fatalf("WriteFile modify: %v", err)
	}
	assertOps(t, w.Scan(nil), map[string]string{"take01/clip.mov": WorkspaceOpModify})

	if err := os.Remove(clip); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	assertOps(t, w.Scan(nil), map[string]string{"take01/clip.mov": WorkspaceOpDelete})

	// Tras aplicar la instantanea, un barrido repetido no reemitie eventos.
	if got := w.Scan(nil); len(got) != 0 {
		t.Fatalf("barrido repetido: got %+v", got)
	}
}

func TestWatcherExcludesInternalAndConfiguredPaths(t *testing.T) {
	root := t.TempDir()
	w, err := NewWorkspaceWatcher(root, func(relPath string) bool {
		return relPath == "descartes/temp.tmp"
	})
	if err != nil {
		t.Fatalf("NewWorkspaceWatcher: %v", err)
	}

	for _, rel := range []string{
		".git/config",
		".pending/inbox/chunk.part",
		".espejosync/cache.db",
		"descartes/temp.tmp",
		"visible/proyecto.prproj",
	} {
		writeWorkspaceFile(t, root, rel, "x")
	}
	assertOps(t, w.Scan(nil), map[string]string{"visible/proyecto.prproj": WorkspaceOpCreate})
}

func TestNewWorkspaceWatcherRejectsMissingRoot(t *testing.T) {
	if _, err := NewWorkspaceWatcher(filepath.Join(t.TempDir(), "no-existe"), nil); err == nil {
		t.Fatal("se esperaba error con una raiz inexistente")
	}
}
