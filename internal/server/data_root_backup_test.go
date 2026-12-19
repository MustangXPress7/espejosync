package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// TestSafetyBackupUnderDataRoot: backup created under data_root/projects/<name>/.espejosync/backups/, not projectDir.
func TestSafetyBackupUnderDataRoot(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, _, projDir := setupProject(t, d)

	// Create a target file that needs a safety backup.
	if err := os.WriteFile(filepath.Join(projDir, "doc.txt"), []byte("owner local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	incomingHash := "different-hash"
	if err := h.createSafetyBackupIfNeeded(projDir, projectID, "doc.txt", incomingHash); err != nil {
		t.Fatalf("createSafetyBackupIfNeeded: %v", err)
	}

	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	backupDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "backups")
	if _, err := os.Stat(backupDir); err != nil {
		t.Fatalf("backup dir not found under data_root: %v", err)
	}
	// No backup under projectDir.
	if _, err := os.Stat(filepath.Join(projDir, ".espejosync", "backups")); !os.IsNotExist(err) {
		t.Fatalf("backup must not be created under projectDir")
	}
}

// TestReviewSnapshotUnderDataRoot: snapshot created under data_root/projects/<name>/.espejosync/review/.
func TestReviewSnapshotUnderDataRoot(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)

	// Stage collaborator file under data_root staging.
	userPendingDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", fmt.Sprintf("%d", collabID))
	if err := os.MkdirAll(userPendingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userPendingDir, "nuevo.txt"), []byte("hola"), 0o644); err != nil {
		t.Fatal(err)
	}
	changeID, err := d.CreatePendingChangeFull(projectID, collabID, "upload", "", "nuevo.txt", "Subir nuevo.txt", "instA", "PC-Collab", "")
	if err != nil {
		t.Fatal(err)
	}
	snapshotDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "review", "1")
	if err := d.MarkPendingChangeApplied(changeID, filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "review", "1"))); err != nil {
		t.Fatal(err)
	}
	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	if err := h.applyChange(projDir, &db.PendingChange{Action: "upload", UserID: collabID, TargetPath: "nuevo.txt"}, snapshotDir, projectID, ownerID); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if _, err := os.ReadFile(filepath.Join(projDir, "nuevo.txt")); err != nil {
		t.Fatalf("apply did not place file: %v", err)
	}
}

// TestStagingUnderDataRoot: staged file under data_root/projects/<name>/.espejosync/staging/, not projectDir/.pending.
func TestStagingUnderDataRoot(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
	mw.WriteField("instance_id", "inst-tracer")
	mw.WriteField("instance_name", "TracerTest")
	ops := []sync.Op{{Type: "upload", Path: "tracer/new.txt", Size: 5}}
	opsJSON, _ := json.Marshal(ops)
	mw.WriteField("ops", string(opsJSON))
	manifest := sync.Manifest{"tracer/new.txt": {Hash: "abc", Size: 5}}
	mw.WriteField("manifest", manifest.Marshal())
	part, _ := mw.CreateFormFile("tracer/new.txt", "new.txt")
	part.Write([]byte("hello"))
	mw.Close()

	pushReq := httptest.NewRequest("POST", "/api/sync/push", &body)
	pushReq.Header.Set("Content-Type", mw.FormDataContentType())
	ctx := context.WithValue(pushReq.Context(), UserIDKey, collab.ID)
	pushReq = pushReq.WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, pushReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("push failed: %d %s", rec.Code, rec.Body.String())
	}
	staged, err := stagedFile(project.ID, projDir, h.StorageRoot, h.TempDir, collab.ID, "tracer/new.txt", "")
	if err != nil {
		t.Fatalf("staged file not found under data_root: %v", err)
	}
	if !strings.Contains(staged, ".espejosync"+string(filepath.Separator)+"staging") {
		t.Fatalf("staged path not under .espejosync/staging: %s", staged)
	}
	// No .pending under projectDir.
	if _, err := os.Stat(filepath.Join(projDir, ".pending")); !os.IsNotExist(err) {
		// .pending may be created by other mechanisms; ensure no staged file there.
		if _, err := os.Stat(filepath.Join(projDir, ".pending", strconv.FormatInt(collab.ID, 10), "tracer", "new.txt")); !os.IsNotExist(err) {
			t.Fatalf("staged file must not be under projectDir/.pending")
		}
	}
}

// TestRevertReadsFromDataRoot: revert reads snapshot from data_root.
func TestRevertReadsFromDataRoot(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)

	os.WriteFile(filepath.Join(projDir, "doc.txt"), []byte("original"), 0o644)
	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	changeID, _ := d.CreatePendingChangeFull(projectID, collabID, "upload", "", "doc.txt", "Sobrescribir doc.txt", "instA", "PC-Collab", "")
	userPendingDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", fmt.Sprintf("%d", collabID))
	os.MkdirAll(userPendingDir, 0o755)
	os.WriteFile(filepath.Join(userPendingDir, "doc.txt"), []byte("nuevo"), 0o644)
	snapshotDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "review", "3")
	d.MarkPendingChangeApplied(changeID, filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "review", "3")))
	change, _ := d.GetPendingChange(changeID)
	change.SnapshotPath = filepath.ToSlash(filepath.Join("projects", projectName, ".espejosync", "review", "3"))
	if err := h.applyChange(projDir, change, snapshotDir, projectID, ownerID); err != nil {
		t.Fatal(err)
	}
	change, _ = d.GetPendingChange(changeID)
	if err := h.revertChange(projDir, change); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(projDir, "doc.txt"))
	if string(got) != "original" {
		t.Fatalf("expected original restored, got %q", got)
	}
}

// TestNoWriteToProjectDir: metadata paths don't write into projectDir.
func TestNoWriteToProjectDir(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, _, projDir := setupProject(t, d)

	if err := os.WriteFile(filepath.Join(projDir, "doc.txt"), []byte("owner local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	if err := h.createSafetyBackupIfNeeded(projDir, projectID, "doc.txt", "different-hash"); err != nil {
		t.Fatal(err)
	}
	// projectDir must not contain .espejosync.
	if _, err := os.Stat(filepath.Join(projDir, ".espejosync")); !os.IsNotExist(err) {
		t.Fatalf(".espejosync must not be created under projectDir")
	}
}

// TestAllMetadataPathsPassResolvePath: metadata paths pass pathguard.
func TestAllMetadataPathsPassResolvePath(t *testing.T) {
	dataRoot := t.TempDir()
	projectName := "mi-proyecto"
	paths := []string{
		filepath.Join("projects", projectName, ".espejosync", "backups", "20260101-000000", "f.txt"),
		filepath.Join("projects", projectName, ".espejosync", "review", "1"),
		filepath.Join("projects", projectName, ".espejosync", "staging", "2", "f.txt"),
		filepath.Join("temp", "espejosync-staging", "1", "2", "f.txt"),
	}
	for _, rel := range paths {
		absTarget, relPath, err := ResolvePath(dataRoot, rel)
		if err != nil {
			t.Fatalf("ResolvePath(%q) failed: %v", rel, err)
		}
		if relPath == ".." || strings.HasPrefix(relPath, ".."+string(filepath.Separator)) {
			t.Fatalf("path escapes data_root: %s", absTarget)
		}
	}
}

// TestPromptMissingProjectFolder: prompt when parent folder missing.
func TestPromptMissingProjectFolder(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, ownerID, collabID, projDir := setupProject(t, d)

	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	// Stage the file under data_root staging.
	stagingDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", fmt.Sprintf("%d", collabID))
	os.MkdirAll(stagingDir, 0o755)
	os.WriteFile(filepath.Join(stagingDir, "doc.txt"), []byte("nuevo"), 0o644)

	changeID, _ := d.CreatePendingChangeFull(projectID, collabID, "upload", "", "doc.txt", "Subir doc.txt", "instA", "PC-Collab", "")

	// Remove projectDir to simulate missing folder.
	os.RemoveAll(projDir)

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	change, _ := d.GetPendingChange(changeID)
	err := h.applyChange(projDir, change, filepath.Join(dataRoot, "projects", projectName, ".espejosync", "review", "1"), projectID, ownerID)
	if err == nil {
		t.Fatal("expected error when project folder missing")
	}
	if !strings.Contains(err.Error(), "No se ha detectado la carpeta del proyecto") {
		t.Fatalf("expected prompt message, got: %v", err)
	}
}
// TestCreateSafetyBackupUsesContentStore verifica que el backup de seguridad
// guarda el hash en local_backups.content_hash y deduplica en el almacén (24.19-07).
func TestCreateSafetyBackupUsesContentStore(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, _, projDir := setupProject(t, d)

	content := []byte("owner local\n")
	if err := os.WriteFile(filepath.Join(projDir, "doc.txt"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	if err := h.createSafetyBackupIfNeeded(projDir, projectID, "doc.txt", "different-hash"); err != nil {
		t.Fatalf("createSafetyBackupIfNeeded: %v", err)
	}

	backups, err := d.ListLocalBackups(projectID)
	if err != nil {
		t.Fatalf("ListLocalBackups: %v", err)
	}
	if len(backups) == 0 {
		t.Fatalf("expected at least one local backup row")
	}
	b := backups[0]
	if b.ContentHash == "" {
		t.Fatalf("expected content_hash to be set on local backup row")
	}
	entry, err := d.ContentStoreGet(b.ContentHash)
	if err != nil {
		t.Fatalf("ContentStoreGet: %v", err)
	}
	if entry == nil {
		t.Fatalf("expected content_store entry for hash %s", b.ContentHash)
	}
	dataRoot := filepath.Dir(filepath.Dir(projDir))
	storePath := filepath.Join(dataRoot, "storage", "content", b.ContentHash[:2], b.ContentHash)
	if _, err := os.Stat(storePath); err != nil {
		t.Fatalf("expected content store file at %s: %v", storePath, err)
	}

	// Segunda copia del mismo contenido: no debe crear otro archivo físico en el almacén.
	if err := os.WriteFile(filepath.Join(projDir, "doc2.txt"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := h.createSafetyBackupIfNeeded(projDir, projectID, "doc2.txt", "different-hash-2"); err != nil {
		t.Fatalf("createSafetyBackupIfNeeded second: %v", err)
	}
	backups2, err := d.ListLocalBackups(projectID)
	if err != nil {
		t.Fatalf("ListLocalBackups: %v", err)
	}
	if len(backups2) != 2 {
		t.Fatalf("expected 2 backup rows, got %d", len(backups2))
	}
	// Ambos deben apuntar al mismo hash (mismo contenido).
	hashes := map[string]bool{}
	for _, bk := range backups2 {
		if bk.ContentHash == "" {
			t.Fatalf("expected content_hash set")
		}
		hashes[bk.ContentHash] = true
	}
	if len(hashes) != 1 {
		t.Fatalf("expected same content_hash for identical content, got %v", hashes)
	}
	// Solo un archivo físico en el almacén.
	storeDir := filepath.Join(dataRoot, "storage", "content")
	count := 0
	_ = filepath.WalkDir(storeDir, func(_ string, de os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !de.IsDir() {
			count++
		}
		return nil
	})
	if count != 1 {
		t.Fatalf("expected 1 physical file in content store, got %d", count)
	}
}

// TestPreserveStagedAsBackupUsesContentStore verifica que el backup del staged
// (rechazo de cambio no aplicado) usa el almacén por hash (24.19-07).
func TestPreserveStagedAsBackupUsesContentStore(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, collabID, projDir := setupProject(t, d)

	dataRoot := filepath.Dir(filepath.Dir(projDir))
	projectName := filepath.Base(projDir)
	stagingDir := filepath.Join(dataRoot, "projects", projectName, ".espejosync", "staging", fmt.Sprintf("%d", collabID))
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := []byte("staged content")
	if err := os.WriteFile(filepath.Join(stagingDir, "scene.txt"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}
	change := &db.PendingChange{ProjectID: projectID, UserID: collabID, TargetPath: "scene.txt"}
	backupRel := h.preserveStagedAsBackup(projDir, change)
	if backupRel == "" {
		t.Fatalf("expected backupRel, got empty")
	}
	backupAbs := filepath.Join(dataRoot, filepath.FromSlash(backupRel))
	got, err := os.ReadFile(backupAbs)
	if err != nil {
		t.Fatalf("backup file not readable: %v", err)
	}
	if string(got) != string(content) {
		t.Fatalf("backup content mismatch: %q", got)
	}

	backups, err := d.ListLocalBackups(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 || backups[0].ContentHash == "" {
		t.Fatalf("expected 1 local backup with content_hash, got %+v", backups)
	}
	entry, err := d.ContentStoreGet(backups[0].ContentHash)
	if err != nil || entry == nil {
		t.Fatalf("expected content_store entry, err=%v entry=%v", err, entry)
	}
}
