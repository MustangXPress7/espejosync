package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"espejosync/internal/sync"
)

// Bug C (GRAVE): after receiving and accepting incoming changes, the
// collaborator could no longer push its own local edits — the backend computed
// ops=0. This test drives the REAL mux behind gateMW (cookie auth) for both the
// accept and the push, against a real owner server with Basic Auth sync.
//
// The edit happens BEFORE the accept: AcceptIncomingChanges used to refresh the
// outgoing manifest from a full-tree scan, folding that un-pushed edit into the
// baseline so ComputeDelta no longer saw it.
func TestPushAfterAcceptKeepsUnpushedEdit(t *testing.T) {
	owner := newMoveLargeOwner(t)
	collab := newTestServerWithWiring(t)

	mux := http.NewServeMux()
	if err := collab.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookieVal, err := collab.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	withCookie := func(req *http.Request) *http.Request {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
		return req
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("AAAA"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(localDir, "clip.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := sync.HashFile(filepath.Join(localDir, "clip.mp4"))
	initial := sync.Manifest{"clip.mp4": {Hash: hash, Size: info.Size(), MTime: info.ModTime().Unix()}}

	if err := collab.database.AddRemoteProject(owner.server.URL, "media", owner.project.ID, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := collab.database.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	if err := collab.database.SetRemoteProjectOutgoingManifest(1, initial.Marshal()); err != nil {
		t.Fatal(err)
	}
	rp, err := collab.database.GetRemoteProject(owner.server.URL, owner.project.ID)
	if err != nil {
		t.Fatal(err)
	}

	// 1) Edit locally without pushing. Different size isolates this from the
	//    same-size/same-second cache false negative covered separately.
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("BBBBBB"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2) Stage an incoming change from the owner with its REAL hash, then
	//    accept it through the real mux + cookie.
	inbox := filepath.Join(localDir, ".espejosync", "inbox")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	ownerBytes := []byte("contenido del owner")
	hashFile := filepath.Join(t.TempDir(), "owner.bin")
	if err := os.WriteFile(hashFile, ownerBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	ownerHash, _ := sync.HashFile(hashFile)
	if err := os.WriteFile(filepath.Join(inbox, "nuevo.txt"), ownerBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := collab.database.CreateIncomingChange(int64(rp.ID), "upload", "nuevo.txt", "", int64(len(ownerBytes)), time.Now().Unix(), ownerHash)
	if err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]interface{}{
		"id": id, "decision": "accept", "conflict_resolution": "overwrite",
	})
	req := withCookie(httptest.NewRequest("POST", "/api/remote-projects/incoming/decide", bytes.NewReader(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("incoming/decide: %d %s", rec.Code, rec.Body.String())
	}

	// 3) Push through the real mux + cookie: the earlier edit must be sent.
	req2 := withCookie(httptest.NewRequest("POST", fmt.Sprintf("/api/remote-projects/push?id=%d", rp.ID), nil))
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("push: %d %s", rec2.Code, rec2.Body.String())
	}
	var resp struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Count != 1 {
		t.Fatalf("push after accept = %d changes, want 1 (the un-pushed local edit); body: %s", resp.Count, rec2.Body.String())
	}
}

// The documented order (accept, then edit) must keep working. This is the
// control that distinguishes H1 (edit-before-accept) from H2 (same-second).
func TestAcceptThenEditStillPushes(t *testing.T) {
	o := newMoveLargeOwner(t)
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("AAAA"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(filepath.Join(localDir, "clip.mp4"))
	hash, _ := sync.HashFile(filepath.Join(localDir, "clip.mp4"))
	initial := sync.Manifest{"clip.mp4": {Hash: hash, Size: info.Size(), MTime: info.ModTime().Unix()}}
	c, rp := o.addCollaboratorClient(t, localDir, &initial)

	inbox := filepath.Join(localDir, ".espejosync", "inbox")
	os.MkdirAll(inbox, 0o755)
	os.WriteFile(filepath.Join(inbox, "nuevo.txt"), []byte("owner"), 0o644)
	ownerHashFile := filepath.Join(t.TempDir(), "h")
	os.WriteFile(ownerHashFile, []byte("owner"), 0o644)
	ownerHash, _ := sync.HashFile(ownerHashFile)
	id, err := o.database.CreateIncomingChange(int64(rp.ID), "upload", "nuevo.txt", "", 5, time.Now().Unix(), ownerHash)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := c.AcceptIncomingChanges(rp, []int64{id}, "overwrite"); err != nil || n != 1 {
		t.Fatalf("accept: n=%d err=%v", n, err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("BBBBBB"), 0o644); err != nil {
		t.Fatal(err)
	}
	rpAfter, _ := o.database.GetRemoteProjectByID(int64(rp.ID))
	n, err := c.PushChanges(rpAfter)
	if err != nil || n != 1 {
		t.Fatalf("accept-then-edit push = %d, err %v; want 1", n, err)
	}
}

// INV-08: a keep_both "Copia" is workspace-local and must never be re-sent as
// a change. The selective outgoing advancement must mark it known.
func TestKeepBothCopyIsNeverRepushed(t *testing.T) {
	o := newMoveLargeOwner(t)
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), []byte("VERSION LOCAL"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(filepath.Join(localDir, "clip.mp4"))
	hash, _ := sync.HashFile(filepath.Join(localDir, "clip.mp4"))
	initial := sync.Manifest{"clip.mp4": {Hash: hash, Size: info.Size(), MTime: info.ModTime().Unix()}}
	c, rp := o.addCollaboratorClient(t, localDir, &initial)

	inbox := filepath.Join(localDir, ".espejosync", "inbox")
	os.MkdirAll(inbox, 0o755)
	os.WriteFile(filepath.Join(inbox, "clip.mp4"), []byte("VERSION OWNER"), 0o644)
	hf := filepath.Join(t.TempDir(), "h")
	os.WriteFile(hf, []byte("VERSION OWNER"), 0o644)
	ownerHash, _ := sync.HashFile(hf)
	id, err := o.database.CreateIncomingChange(int64(rp.ID), "upload", "clip.mp4", "", 13, time.Now().Unix(), ownerHash)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := c.AcceptIncomingChanges(rp, []int64{id}, "keep_both"); err != nil || n != 1 {
		t.Fatalf("keep_both accept: n=%d err=%v", n, err)
	}

	rpAfter, _ := o.database.GetRemoteProjectByID(int64(rp.ID))
	base, _ := sync.LoadManifest(rpAfter.OutgoingManifest)
	local, err := sync.ComputeManifestCached(localDir, base)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range sync.ComputeDelta(local, base) {
		if strings.Contains(op.Path, "_local_") {
			t.Fatalf("INV-08 violated: keep_both copy %q appears in the outgoing delta", op.Path)
		}
	}
	n, err := c.PushChanges(rpAfter)
	if err != nil || n != 0 {
		t.Fatalf("after keep_both accept push = %d, err %v; want 0 (all paths known)", n, err)
	}
}
