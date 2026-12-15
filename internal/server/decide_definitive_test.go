package server

// Regression coverage for the hosted-project UAT failures:
//  1. Owner Aceptar/Rechazar did nothing: the frontend called the retired
//     POST /api/sync/review (404) before /api/sync/decide, and decide itself
//     refused still-pending rows with 409. Decide is now definitive in one
//     call, exercised here through the real mux + real gate cookie.
//  2. A voluntarily added collaborator never appeared in the owner's member
//     list: member_added notices were discarded on import and the members
//     endpoint only projected local project_members rows. The notice now
//     materializes an approved remote membership on the owner's node and
//     the endpoint merges it into the list.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

// seedPendingUpload creates one pending upload row plus its staged bytes at
// the exact location the decide/apply path reads.
func seedPendingUpload(t *testing.T, srv *Server, project *db.Project, projDir string, collabID int64, target, content string) int64 {
	t.Helper()
	sum := sha256.Sum256([]byte(content))
	id, err := srv.database.CreatePendingChangeFull(project.ID, collabID, "upload", target, target, "", "inst-collab", "Colaborador", hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	change, err := srv.database.GetPendingChange(id)
	if err != nil {
		t.Fatal(err)
	}
	staged := stagedPendingPath(srv.sync.StorageRoot, projDir, srv.sync.TempDir, change)
	if err := os.MkdirAll(filepath.Dir(staged), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDecidePendingApproveAppliesViaMux(t *testing.T) {
	srv, mux, cookie, opID := reviewTestServer(t)
	projDir := filepath.Join(t.TempDir(), "projdecide")
	if err := os.MkdirAll(filepath.Join(projDir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("decideproj", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := srv.database.CreateUser("decide_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	changeID := seedPendingUpload(t, srv, project, projDir, collab.ID, "docs/nuevo.txt", "hola dueño")

	body, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"change_id":  changeID,
		"decision":   "approve",
	})
	rec := authed(t, mux, cookie, "POST", "/api/sync/decide", body)
	if rec.Code != 200 {
		t.Fatalf("decide approve on pending row = %d (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"applied"`) {
		t.Fatalf("decide response must publish canonical state applied: %s", rec.Body.String())
	}
	got, err := os.ReadFile(filepath.Join(projDir, "docs", "nuevo.txt"))
	if err != nil || string(got) != "hola dueño" {
		t.Fatalf("approved staged bytes must land in the tree: %q err=%v", got, err)
	}
	if ch, err := srv.database.GetPendingChange(changeID); err == nil {
		t.Fatalf("approved change row must be finalized (deleted), still present: %+v", ch.Status)
	}
}

func TestDecidePendingRejectPreservesBackupViaMux(t *testing.T) {
	srv, mux, cookie, opID := reviewTestServer(t)
	projDir := filepath.Join(t.TempDir(), "projreject")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("rejectproj", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := srv.database.CreateUser("reject_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	changeID := seedPendingUpload(t, srv, project, projDir, collab.ID, "notouch.txt", "no debe entrar")

	body, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"change_id":  changeID,
		"decision":   "reject",
		"rejection_reason": "contenido no válido",
	})
	rec := authed(t, mux, cookie, "POST", "/api/sync/decide", body)
	if rec.Code != 200 {
		t.Fatalf("decide reject on pending row = %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(projDir, "notouch.txt")); !os.IsNotExist(err) {
		t.Fatalf("rejected pending change must never touch the tree (stat err=%v)", err)
	}
	ch, err := srv.database.GetPendingChange(changeID)
	if err != nil {
		t.Fatalf("rejected row must be kept for the collaborator: %v", err)
	}
	if ch.Status != "rejected" {
		t.Fatalf("change status = %q, want rejected", ch.Status)
	}
	// The staged version survives as a safety backup under .espejosync/backups.
	dataRoot := filepath.Dir(srv.sync.StorageRoot)
	found := false
	_ = filepath.Walk(filepath.Join(dataRoot, "projects"), func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && info.Name() == "notouch.txt" && strings.Contains(path, "backups") {
			found = true
		}
		return nil
	})
	if !found {
		t.Fatalf("rejected staged bytes must be preserved as a backup under %s/projects", dataRoot)
	}
}

func TestMemberAddedMaterializesAndListsViaMux(t *testing.T) {
	srv, mux, cookie, opID := reviewTestServer(t)
	projDir := filepath.Join(t.TempDir(), "projmembers")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("memberproj", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}
	gid, err := srv.database.GlobalIDForProject(project.ID)
	if err != nil || strings.TrimSpace(gid) == "" {
		t.Fatalf("project must carry a global identity: %q err=%v", gid, err)
	}
	// This node is the owner node, not the subject's node.
	if err := srv.database.SetSetting("identity_user_id", "did:ed25519:owner-node-identity"); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"project_id":         999, // custodian-local numeric id: must be ignored
		"member_did":         memberAddedSubjectDID,
		"member_name":        "Colaborador Uno",
		"global_project_id":  gid,
	})
	client := &SyncClient{Database: srv.database}
	entries := []db.InboxEntry{{
		ID:        4242,
		ProjectID: 999,
		Kind:      "member_added",
		OriginDID: memberAddedSubjectDID,
		DestDID:   "owner",
		Payload:   string(payload),
		ExpiresAt: time.Now().Add(24 * time.Hour).Format(time.RFC3339),
	}}
	if n := client.ImportDeferredInboxEntries(entries); n != 0 {
		t.Fatalf("member_added must never park as an inbox row, imported=%d", n)
	}
	rm, err := srv.database.GetRemoteProjectMember(project.ID, memberAddedSubjectDID)
	if err != nil || rm == nil {
		t.Fatalf("owner node must materialize the membership by global id: rm=%v err=%v", rm, err)
	}
	if rm.Status != "approved" || rm.Role != "collaborator" {
		t.Fatalf("materialized membership = status %q role %q, want approved/collaborator", rm.Status, rm.Role)
	}
	if _, err := srv.database.GetContactByDID(opID, memberAddedSubjectDID); err != nil {
		t.Fatalf("member contact must exist on the owner node: %v", err)
	}

	// The owner's member list (real mux + gate cookie) must show the
	// collaborator as a remote-synthesized row.
	rec := authed(t, mux, cookie, "GET", fmt.Sprintf("/api/projects/members?project_id=%d", project.ID), nil)
	if rec.Code != 200 {
		t.Fatalf("members list = %d (%s)", rec.Code, rec.Body.String())
	}
	var members []map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &members); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range members {
		if m["did"] == memberAddedSubjectDID {
			found = true
			if m["remote"] != true {
				t.Fatalf("synthesized member row must carry remote=true: %+v", m)
			}
			if m["display_name"] != "Colaborador Uno" {
				t.Fatalf("member display_name = %v, want Colaborador Uno", m["display_name"])
			}
		}
	}
	if !found {
		t.Fatalf("collaborator missing from owner's member list: %s", rec.Body.String())
	}
}
