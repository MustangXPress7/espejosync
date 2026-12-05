package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"espejosync/internal/db"
)

func setupResetFixture(t *testing.T) (int64, *db.Database) {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	op, err := d.CreateUser("op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	d.SetSetting("server_mode", "1")
	d.SetSetting("server_data_dir", t.TempDir())
	d.SetSetting("sync_toast_silenced", "1")
	d.SetSetting("log_retention_days", "45")
	if _, err := d.UpsertContactByDID(op.ID, "did:example:owner", "Owner", "tc", "http://x"); err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(t.TempDir(), "hosted")
	os.MkdirAll(projDir, 0755)
	if _, err := d.CreateProject("hosted", "", projDir, op.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://x", "remote", 42, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	bs := &db.BridgeState{ProjectID: 1, BridgeInstanceID: "inst"}
	if err := d.SetBridgeState(bs); err != nil {
		t.Fatal(err)
	}
	return op.ID, d
}

func TestResetInstance(t *testing.T) {
	opID, d := setupResetFixture(t)
	s := &Server{database: d}

	// confirm != RESET -> 400
	bad := map[string]string{"confirm": "NOPE"}
	bb, _ := json.Marshal(bad)
	req := httptest.NewRequest("POST", "/api/server/reset", bytes.NewReader(bb))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, opID)
	rec := httptest.NewRecorder()
	s.handleResetInstance(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad confirm, got %d: %s", rec.Code, rec.Body.String())
	}

	// non-operator -> 403
	user, _ := d.CreateUser("user", "pass", "user", 0)
	okBody := map[string]string{"confirm": "RESET"}
	ob, _ := json.Marshal(okBody)
	req2 := httptest.NewRequest("POST", "/api/server/reset", bytes.NewReader(ob))
	req2.Header.Set("Content-Type", "application/json")
	req2 = withUserID(req2, user.ID)
	rec2 := httptest.NewRecorder()
	s.handleResetInstance(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-op, got %d: %s", rec2.Code, rec2.Body.String())
	}

	// valid reset
	b3, _ := json.Marshal(okBody)
	req3 := httptest.NewRequest("POST", "/api/server/reset", bytes.NewReader(b3))
	req3.Header.Set("Content-Type", "application/json")
	req3 = withUserID(req3, opID)
	rec3 := httptest.NewRecorder()
	s.handleResetInstance(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec3.Code, rec3.Body.String())
	}

	// backup created
	matches, _ := filepath.Glob(filepath.Join(".espejosync", "backup", "pre-reset-*.db"))
	if len(matches) == 0 {
		matches2, _ := filepath.Glob(filepath.Join(filepath.Dir(d.Path()), ".espejosync", "backup", "pre-reset-*.db"))
		if len(matches2) == 0 {
			t.Fatal("backup not created")
		}
	}

	// contacts preserved
	contacts, err := d.GetContacts(opID)
	if err != nil {
		t.Fatal(err)
	}
	if len(contacts) == 0 {
		t.Fatal("contacts not preserved")
	}

	// remote_projects empty
	rps, err := d.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(rps) != 0 {
		t.Fatalf("remote_projects not empty: %d", len(rps))
	}

	// hosted projects gone
	projs, err := d.ListProjects(opID)
	if err != nil {
		t.Fatal(err)
	}
	if len(projs) != 0 {
		t.Fatalf("hosted projects not deleted: %d", len(projs))
	}

	// server_mode=0
	v, err := d.GetSetting("server_mode")
	if err != nil || v != "0" {
		t.Fatalf("server_mode not 0: %q err=%v", v, err)
	}

	// server_data_dir deleted
	if _, err := d.GetSetting("server_data_dir"); err == nil {
		t.Fatal("server_data_dir should be deleted")
	}

	// log_retention_days deleted
	if _, err := d.GetSetting("log_retention_days"); err == nil {
		t.Fatal("log_retention_days should be deleted")
	}
}

func TestResetBackupLocationAndPerms(t *testing.T) {
	opID, d := setupResetFixture(t)
	s := &Server{database: d}
	s.config.Storage.RootPath = t.TempDir()

	okBody := map[string]string{"confirm": "RESET"}
	ob, _ := json.Marshal(okBody)
	req := httptest.NewRequest("POST", "/api/server/reset", bytes.NewReader(ob))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, opID)
	rec := httptest.NewRecorder()
	s.handleResetInstance(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Existe exactamente un pre-reset-*.db bajo <dataDir>/.espejosync/backup.
	matches, err := filepath.Glob(filepath.Join(s.config.Storage.RootPath, ".espejosync", "backup", "pre-reset-*.db"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected exactly one backup, got %d: %v", len(matches), matches)
	}
	info, err := os.Stat(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("backup is empty")
	}
	// En sistemas no-Windows los permisos son 0600.
	if runtime.GOOS != "windows" {
		if mode := info.Mode().Perm(); mode != 0600 {
			t.Fatalf("expected 0600 perms, got %o", mode)
		}
	}
}

func TestResetBackupCollision(t *testing.T) {
	opID, d := setupResetFixture(t)
	s := &Server{database: d}
	s.config.Storage.RootPath = t.TempDir()

	// Dos resets en el mismo segundo deben producir dos ficheros distintos
	// (nombre con 4 bytes aleatorios, sin sobrescribir).
	for i := 0; i < 2; i++ {
		okBody := map[string]string{"confirm": "RESET"}
		ob, _ := json.Marshal(okBody)
		req := httptest.NewRequest("POST", "/api/server/reset", bytes.NewReader(ob))
		req.Header.Set("Content-Type", "application/json")
		req = withUserID(req, opID)
		rec := httptest.NewRecorder()
		s.handleResetInstance(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("reset %d: expected 200, got %d: %s", i, rec.Code, rec.Body.String())
		}
	}

	matches, err := filepath.Glob(filepath.Join(s.config.Storage.RootPath, ".espejosync", "backup", "pre-reset-*.db"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 2 {
		t.Fatalf("expected 2 backups (no collision), got %d: %v", len(matches), matches)
	}
}

func TestResetQuarantinesHostedDirs(t *testing.T) {
	dataDir := t.TempDir()
	d, err := db.New(filepath.Join(dataDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	op, err := d.CreateUser("op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	d.SetSetting("server_mode", "1")

	projDir := filepath.Join(dataDir, "projects", "hosted-1")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatal(err)
	}
	keepFile := filepath.Join(projDir, "keep.txt")
	if err := os.WriteFile(keepFile, []byte("contenido-valioso"), 0644); err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("hosted", "", projDir, op.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, op.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.UpsertContactByDID(op.ID, "did:example:owner", "Owner", "tc", "http://x"); err != nil {
		t.Fatal(err)
	}

	s := &Server{database: d}
	s.config.Storage.RootPath = dataDir

	okBody := map[string]string{"confirm": "RESET"}
	ob, _ := json.Marshal(okBody)
	req := httptest.NewRequest("POST", "/api/server/reset", bytes.NewReader(ob))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, op.ID)
	rec := httptest.NewRecorder()
	s.handleResetInstance(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// El directorio original ya no existe.
	if _, err := os.Stat(projDir); !os.IsNotExist(err) {
		t.Fatalf("directorio original no eliminado: err=%v", err)
	}

	// El fichero aparece bajo .reset-quarantine/<ts>/<id>-<base>/keep.txt.
	qGlob := filepath.Join(dataDir, ".reset-quarantine", "*", strconv.FormatInt(proj.ID, 10)+"-"+filepath.Base(projDir), "keep.txt")
	qMatches, err := filepath.Glob(qGlob)
	if err != nil {
		t.Fatal(err)
	}
	if len(qMatches) != 1 {
		t.Fatalf("expected keep.txt en cuarentena, got %d: %v", len(qMatches), qMatches)
	}
	content, err := os.ReadFile(qMatches[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "contenido-valioso" {
		t.Fatalf("contenido cuarentenado incorrecto: %q", content)
	}
}

func TestResetQuarantineFailureKeepsData(t *testing.T) {
	dataDir := t.TempDir()
	d, err := db.New(filepath.Join(dataDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	op, err := d.CreateUser("op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	d.SetSetting("server_mode", "1")

	projDir := filepath.Join(dataDir, "projects", "hosted-1")
	os.MkdirAll(projDir, 0755)
	os.WriteFile(filepath.Join(projDir, "keep.txt"), []byte("contenido"), 0644)
	proj, _ := d.CreateProject("hosted", "", projDir, op.ID)
	d.AddProjectMember(proj.ID, op.ID, "/", "rw")
	d.UpsertContactByDID(op.ID, "did:example:owner", "Owner", "tc", "http://x")

	// Seam: forzar fallo de renombrado; el reset no debe tumbarse y los datos
	// del proyecto deben conservarse en su sitio.
	oldRename := quarantineRename
	quarantineRename = func(src, dst string) error { return errors.New("forced rename failure") }
	defer func() { quarantineRename = oldRename }()

	s := &Server{database: d}
	s.config.Storage.RootPath = dataDir

	okBody := map[string]string{"confirm": "RESET"}
	ob, _ := json.Marshal(okBody)
	req := httptest.NewRequest("POST", "/api/server/reset", bytes.NewReader(ob))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, op.ID)
	rec := httptest.NewRecorder()
	s.handleResetInstance(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 despite quarantine failure, got %d: %s", rec.Code, rec.Body.String())
	}

	// El directorio original conserva sus ficheros (no se borró).
	content, err := os.ReadFile(filepath.Join(projDir, "keep.txt"))
	if err != nil {
		t.Fatalf("directorio original perdió sus ficheros: %v", err)
	}
	if string(content) != "contenido" {
		t.Fatalf("contenido modificado: %q", content)
	}

	// La respuesta incluye quarantined: false.
	var resp struct {
		Quarantined bool `json:"quarantined"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("respuesta no es JSON: %v", err)
	}
	if resp.Quarantined {
		t.Fatalf("esperaba quarantined=false con fallo de renombrado")
	}
}