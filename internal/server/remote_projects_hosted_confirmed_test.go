package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 24.15-06 (G-24.15-3c): hosted_confirmed is the custodian's independent
// signal. The owner side persists hosted credentials ONLY when the custodian
// accepts in server mode and the join/accept callback lands
// (settings hosted_sync_user:<id> / hosted_sync_pass:<id>); the auto-created
// own-register tracking row must never be able to produce it. The GET
// /api/remote-projects view therefore exposes only the boolean — never the
// credential values — and revoke-local supersedes the settings to empty so
// a recreated tracking row cannot resurrect a stale confirmation.

const (
	hostedConfirmedUser = "hosted-user-secret"
	hostedConfirmedPass = "hosted-pass-secret"
)

type hostedConfirmedFixtureT struct {
	s           *Server
	operID      int64
	confirmedID int64
	plainID     int64
	partialID   int64
}

func hostedConfirmedFixture(t *testing.T) hostedConfirmedFixtureT {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	oper, err := d.CreateUser("oper", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", fmt.Sprintf("%d", oper.ID)); err != nil {
		t.Fatal(err)
	}
	mkProject := func(name string) int64 {
		t.Helper()
		dir := filepath.Join(t.TempDir(), name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		p, err := d.CreateProject(name, "", dir, oper.ID)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	mkRow := func(projectID int64) {
		t.Helper()
		// Own-register shape: folder_path '/', never a local_path.
		if err := d.AddRemoteProject("http://custodio:9091", "Proj", projectID, "/", "rw", "owner", "", "", 0); err != nil {
			t.Fatal(err)
		}
	}
	f := hostedConfirmedFixtureT{s: &Server{database: d}, operID: oper.ID}
	f.confirmedID = mkProject("confirmado")
	f.plainID = mkProject("sin-confirmar")
	f.partialID = mkProject("parcial")
	mkRow(f.confirmedID)
	mkRow(f.plainID)
	mkRow(f.partialID)

	if err := d.SetSetting(hostedSyncUserKey(f.confirmedID), hostedConfirmedUser); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting(hostedSyncPassKey(f.confirmedID), hostedConfirmedPass); err != nil {
		t.Fatal(err)
	}
	// Only the user half persisted: no confirmation (both halves required).
	if err := d.SetSetting(hostedSyncUserKey(f.partialID), hostedConfirmedUser); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f hostedConfirmedFixtureT) get(t *testing.T) (map[int64]bool, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	f.s.handleRemoteProjects(rec, reqWithUser("GET", "/api/remote-projects", "", f.operID, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/remote-projects: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var rows []struct {
		ProjectID       int64 `json:"project_id"`
		HostedConfirmed bool  `json:"hosted_confirmed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatalf("GET /api/remote-projects: invalid JSON: %v", err)
	}
	out := make(map[int64]bool, len(rows))
	for _, r := range rows {
		out[r.ProjectID] = r.HostedConfirmed
	}
	return out, rec.Body.String()
}

func TestRemoteProjectsHostedConfirmedReflectsPersistedCredentials(t *testing.T) {
	f := hostedConfirmedFixture(t)

	got, body := f.get(t)

	if !got[f.confirmedID] {
		t.Errorf("project with both hosted settings persisted: hosted_confirmed = false, want true")
	}
	if got[f.plainID] {
		t.Errorf("project without hosted settings: hosted_confirmed = true, want false (auto-register alone never confirms)")
	}
	if got[f.partialID] {
		t.Errorf("project with only the user half persisted: hosted_confirmed = true, want false (both halves required)")
	}
	// Only the boolean travels: credential values never serialize.
	if strings.Contains(body, hostedConfirmedUser) || strings.Contains(body, hostedConfirmedPass) {
		t.Errorf("payload leaks hosted credential values: %s", body)
	}
}

func TestRemoteProjectsHostedConfirmedRevokedLocalSupersedesSettings(t *testing.T) {
	f := hostedConfirmedFixture(t)
	// Complete the plain project's settings too, so the test can prove
	// revoke-local only supersedes the revoked project's pair.
	if err := f.s.database.SetSetting(hostedSyncUserKey(f.plainID), hostedConfirmedUser); err != nil {
		t.Fatal(err)
	}
	if err := f.s.database.SetSetting(hostedSyncPassKey(f.plainID), hostedConfirmedPass); err != nil {
		t.Fatal(err)
	}

	// The revoke notice would otherwise dial the fake custodian URL.
	originalNotify := ownerNotifyDo
	defer func() { ownerNotifyDo = originalNotify }()
	ownerNotifyDo = func(string, int64, string) error { return nil }

	before, _ := f.get(t)
	if !before[f.confirmedID] || !before[f.plainID] {
		t.Fatalf("precondition: both projects confirmed, got %v", before)
	}

	body, _ := json.Marshal(map[string]interface{}{"project_id": f.confirmedID})
	req := httptest.NewRequest("POST", "/api/remote-projects/revoke-local", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), UserIDKey, f.operID))
	rec := httptest.NewRecorder()
	f.s.handleRemoteProjectRevokeLocal(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke-local: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	// Recreate the tracking row exactly as a re-send would (INSERT OR
	// REPLACE on (server_url, project_id) revives it unrevoked).
	if err := f.s.database.AddRemoteProject("http://custodio:9091", "Proj", f.confirmedID, "/", "rw", "owner", "", "", 0); err != nil {
		t.Fatal(err)
	}

	after, _ := f.get(t)
	if after[f.confirmedID] {
		t.Errorf("after revoke-local + recreated own-register row: hosted_confirmed = true, want false (stale confirmation resurrected)")
	}
	if !after[f.plainID] {
		t.Errorf("other project's settings were touched by revoke-local: hosted_confirmed = false, want true")
	}
}
