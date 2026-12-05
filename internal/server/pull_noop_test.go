package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"espejosync/internal/sync"
)

// TestPullSkipsIdenticalUploads pins the no-op suppression in PullChanges: an
// upload the local folder already matches (same content hash) must not be
// re-staged. Otherwise a pull after a manifest desync floods the incoming
// panel with no-op changes and trips the conflict path for files that are
// actually identical.
func TestPullSkipsIdenticalUploads(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	localDir := t.TempDir()

	ownerTree := map[string]string{"a.txt": "contenido"}
	ownerMux := http.NewServeMux()
	// Manifest endpoint never answers 304 so the ETag fast path passes
	// through to the full pull on the second call.
	ownerMux.HandleFunc("/api/sync/manifest", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	ownerMux.HandleFunc("/api/sync/pull", func(w http.ResponseWriter, r *http.Request) {
		m := sync.Manifest{}
		for p, content := range ownerTree {
			m[p] = sync.FileMeta{Hash: hashOf(content), Size: int64(len(content)), MTime: 1}
		}
		ops := []sync.Op{{Type: "upload", Path: "a.txt", Size: int64(len(ownerTree["a.txt"]))}}
		json.NewEncoder(w).Encode(map[string]interface{}{"manifest": m.Marshal(), "ops": ops})
	})
	ownerMux.HandleFunc("/api/sync/file", func(w http.ResponseWriter, r *http.Request) {
		content, ok := ownerTree[r.URL.Query().Get("path")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(content))
	})
	owner := httptest.NewServer(ownerMux)
	t.Cleanup(owner.Close)

	if err := d.AddRemoteProject(owner.URL, "proj", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(owner.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	c := &SyncClient{Database: d}

	// 1. Local folder already matches the owner → the pull is a no-op.
	if err := os.WriteFile(filepath.Join(localDir, "a.txt"), []byte("contenido"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := c.PullChanges(rp, collab.ID)
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if n != 0 {
		t.Fatalf("identical file must not be staged, got %d", n)
	}
	changes, _ := d.ListIncomingChanges(1)
	if len(changes) != 0 {
		t.Fatalf("identical file must not create incoming changes, got %d", len(changes))
	}
	if _, err := os.Stat(filepath.Join(localDir, ".espejosync", "inbox", "a.txt")); !os.IsNotExist(err) {
		t.Fatal("identical file must not be downloaded to the inbox")
	}

	// 2. Local edition differs → the upload is staged and delivered.
	if err := os.WriteFile(filepath.Join(localDir, "a.txt"), []byte("mi version"), 0o644); err != nil {
		t.Fatal(err)
	}
	rp2, _ := d.GetRemoteProject(owner.URL, 42)
	n, err = c.PullChanges(rp2, collab.ID)
	if err != nil {
		t.Fatalf("second pull failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("differing file must be staged, got %d", n)
	}
	if b, _ := os.ReadFile(filepath.Join(localDir, "a.txt")); string(b) != "mi version" {
		t.Fatalf("local folder must stay untouched until acceptance, got %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(localDir, ".espejosync", "inbox", "a.txt")); string(b) != "contenido" {
		t.Fatalf("inbox must hold the owner copy, got %q", b)
	}
}

