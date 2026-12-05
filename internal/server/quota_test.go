package server

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"espejosync/internal/sync"
)

func TestProjectUsedBytes(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(root, "b.bin"), make([]byte, 1024), 0o644)
	os.MkdirAll(filepath.Join(root, "dir", "sub"), 0o755)
	os.WriteFile(filepath.Join(root, "dir", "c.txt"), []byte("x"), 0o644)

	// Internal .espejosync must be excluded
	os.MkdirAll(filepath.Join(root, ".espejosync", "uploads"), 0o755)
	os.WriteFile(filepath.Join(root, ".espejosync", "uploads", "big.bin"), make([]byte, 5*1024), 0o644)

	got, err := projectUsedBytes(root)
	if err != nil {
		t.Fatal(err)
	}
	// a.txt(5) + b.bin(1024) + c.txt(1) = 1030
	want := int64(5 + 1024 + 1)
	if got != want {
		t.Fatalf("used = %d, want %d", got, want)
	}
}

func TestPushQuotaEnforced(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	os.WriteFile(filepath.Join(projDir, "big.txt"), bytes.Repeat([]byte{0}, 100), 0o644)

	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")

	limit := int64(200)
	d.UpdateProjectQuota(project.ID, &limit, "hosted")

	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	// New file pushes total above quota → expect 403
	{
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
		mw.WriteField("instance_id", "test")
		ops := []sync.Op{{Type: "upload", Path: "new.txt", Size: 250}}
		opsJSON, _ := json.Marshal(ops)
		mw.WriteField("ops", string(opsJSON))
		manifest := sync.Manifest{"new.txt": {Hash: "a", Size: 250}}
		mw.WriteField("manifest", manifest.Marshal())
		part, _ := mw.CreateFormFile("new.txt", "new.txt")
		part.Write(bytes.Repeat([]byte{0}, 250))
		mw.Close()

		pushReq := httptest.NewRequest("POST", "/api/sync/push", &body)
		pushReq.Header.Set("Content-Type", mw.FormDataContentType())
		pushReq = pushReq.WithContext(context.WithValue(pushReq.Context(), UserIDKey, collab.ID))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, pushReq)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for over-quota push, got %d: %s", rec.Code, rec.Body.String())
		}
		if !bytes.Contains(rec.Body.Bytes(), []byte("cuota del proyecto")) {
			t.Fatalf("expected Spanish quota error, got: %s", rec.Body.String())
		}
	}

	// Overwriting existing file (growth = delta within quota) → allowed
	{
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
		mw.WriteField("instance_id", "test")
		ops := []sync.Op{{Type: "upload", Path: "big.txt", Size: 110}}
		opsJSON, _ := json.Marshal(ops)
		mw.WriteField("ops", string(opsJSON))
		manifest := sync.Manifest{"big.txt": {Hash: "b", Size: 110}}
		mw.WriteField("manifest", manifest.Marshal())
		part, _ := mw.CreateFormFile("big.txt", "big.txt")
		part.Write(bytes.Repeat([]byte{0}, 110))
		mw.Close()

		pushReq := httptest.NewRequest("POST", "/api/sync/push", &body)
		pushReq.Header.Set("Content-Type", mw.FormDataContentType())
		pushReq = pushReq.WithContext(context.WithValue(pushReq.Context(), UserIDKey, collab.ID))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, pushReq)

		if rec.Code != http.StatusOK {
			t.Fatalf("overwrite should be allowed, got %d: %s", rec.Code, rec.Body.String())
		}
	}
}

func TestPushQuotaUnlimited(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	collab, _ := d.CreateUser("collab", "pass", "user", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)
	d.AddProjectMember(project.ID, collab.ID, "/", "rw")
	// No quota set (nil) → unlimited
	h := &SyncHandler{StorageRoot: filepath.Dir(projDir), Database: d}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
	mw.WriteField("instance_id", "test")
	ops := []sync.Op{{Type: "upload", Path: "big.bin", Size: 10000}}
	opsJSON, _ := json.Marshal(ops)
	mw.WriteField("ops", string(opsJSON))
	manifest := sync.Manifest{"big.bin": {Hash: "h", Size: 10000}}
	mw.WriteField("manifest", manifest.Marshal())
	part, _ := mw.CreateFormFile("big.bin", "big.bin")
	part.Write(make([]byte, 10000))
	mw.Close()

	pushReq := httptest.NewRequest("POST", "/api/sync/push", &body)
	pushReq.Header.Set("Content-Type", mw.FormDataContentType())
	pushReq = pushReq.WithContext(context.WithValue(pushReq.Context(), UserIDKey, collab.ID))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, pushReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("unlimited quota should allow any push, got %d: %s", rec.Code, rec.Body.String())
	}
}
