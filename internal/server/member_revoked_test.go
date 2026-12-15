package server

// Regression coverage (owner UAT): a remote-synthesized collaborator (the
// row that appears in the owner's member list after materializing
// member_added) could not be revoked — the dashboard suppressed Revocar for
// remote rows and handleRemove accepted only a numeric local user_id. The
// owner now revokes by DID in direct and hosted projects alike: the remote
// membership is marked revoked, it leaves the member list, and a
// member_revoked notice is parked for the subject, whose own node revokes
// its remote project row on import.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func listMemberDIDs(t *testing.T, mux http.Handler, cookie string, projectID int64) []string {
	t.Helper()
	rec := authed(t, mux, cookie, "GET", fmt.Sprintf("/api/projects/members?project_id=%d", projectID), nil)
	if rec.Code != 200 {
		t.Fatalf("members list = %d (%s)", rec.Code, rec.Body.String())
	}
	var members []map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &members); err != nil {
		t.Fatal(err)
	}
	var dids []string
	for _, m := range members {
		if d, ok := m["did"].(string); ok && d != "" {
			dids = append(dids, d)
		}
	}
	return dids
}

func TestRemoteMemberRevokeByDIDViaMux(t *testing.T) {
	srv, mux, cookie, opID := reviewTestServer(t)
	_ = opID
	projDir := filepath.Join(t.TempDir(), "projrevoke")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("revokeproj", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProjectMember(project.ID, nil, memberAddedSubjectDID, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	if dids := listMemberDIDs(t, mux, cookie, project.ID); !containsStr(dids, memberAddedSubjectDID) {
		t.Fatalf("member must be listed before revoke, dids=%v", dids)
	}

	// Invalid DID shape is refused before anything changes.
	bad := authed(t, mux, cookie, "DELETE", fmt.Sprintf("/api/projects/members?project_id=%d&did=%s", project.ID, url.QueryEscape("not-a-did")), nil)
	if bad.Code != 400 {
		t.Fatalf("revoke with malformed DID = %d (%s), want 400", bad.Code, bad.Body.String())
	}

	rec := authed(t, mux, cookie, "DELETE", fmt.Sprintf("/api/projects/members?project_id=%d&did=%s", project.ID, url.QueryEscape(memberAddedSubjectDID)), nil)
	if rec.Code != 200 {
		t.Fatalf("revoke by DID = %d (%s), want 200", rec.Code, rec.Body.String())
	}
	rm, err := srv.database.GetRemoteProjectMember(project.ID, memberAddedSubjectDID)
	if err != nil || rm == nil {
		t.Fatalf("remote member row must be kept after revoke: rm=%v err=%v", rm, err)
	}
	if rm.Status != "revoked" {
		t.Fatalf("remote member status = %q, want revoked", rm.Status)
	}
	if dids := listMemberDIDs(t, mux, cookie, project.ID); containsStr(dids, memberAddedSubjectDID) {
		t.Fatalf("revoked member must leave the owner's list, dids=%v", dids)
	}
	var notices int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'member_revoked' AND origin_did = ? AND project_id = ?`, memberAddedSubjectDID, project.ID).Scan(&notices); err != nil {
		t.Fatal(err)
	}
	if notices != 1 {
		t.Fatalf("member_revoked notices parked = %d, want 1", notices)
	}
}

func TestMemberRevokedImportRevokesSubjectRemoteRow(t *testing.T) {
	srv, _, _, opID := reviewTestServer(t)
	projDir := filepath.Join(t.TempDir(), "projrevokeimport")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("revokeimportproj", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}
	gid, err := srv.database.GlobalIDForProject(project.ID)
	if err != nil || strings.TrimSpace(gid) == "" {
		t.Fatalf("project global id: %q err=%v", gid, err)
	}
	if err := srv.database.AddRemoteProject("http://owner:9091", "revokeimportproj", project.ID, t.TempDir(), "rw", "sync_machine", "secret", "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.database.Exec(`UPDATE remote_projects SET global_project_id = ? WHERE project_id = ?`, gid, project.ID); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"project_id":        project.ID,
		"member_did":        memberAddedSubjectDID,
		"global_project_id": gid,
		"reason":            "member_revoked",
	})
	entry := db.InboxEntry{
		ID:        777,
		ProjectID: project.ID,
		Kind:      "member_revoked",
		OriginDID: memberAddedSubjectDID,
		Payload:   string(payload),
		ExpiresAt: time.Now().Add(24 * time.Hour).Format(time.RFC3339),
	}
	client := &SyncClient{Database: srv.database}

	// Another node's identity: the notice is not for this node.
	if err := srv.database.SetSetting("identity_user_id", "did:ed25519:some-other-node"); err != nil {
		t.Fatal(err)
	}
	if n := client.ImportDeferredInboxEntries([]db.InboxEntry{entry}); n != 0 {
		t.Fatalf("member_revoked must never park as inbox row, imported=%d", n)
	}
	rp, err := srv.database.GetRemoteProjectByGlobalID(gid)
	if err != nil || rp == nil {
		t.Fatalf("remote row by gid: %v err=%v", rp, err)
	}
	if rp.RevokedAt != nil {
		t.Fatal("non-subject node must not revoke the remote row")
	}

	// The subject's own node: the remote row is revoked.
	if err := srv.database.SetSetting("identity_user_id", memberAddedSubjectDID); err != nil {
		t.Fatal(err)
	}
	if n := client.ImportDeferredInboxEntries([]db.InboxEntry{entry}); n != 0 {
		t.Fatalf("member_revoked must never park as inbox row, imported=%d", n)
	}
	rp, err = srv.database.GetRemoteProjectByGlobalID(gid)
	if err != nil || rp == nil {
		t.Fatalf("remote row by gid after import: %v err=%v", rp, err)
	}
	if rp.RevokedAt == nil {
		t.Fatal("subject node must revoke its remote project row on member_revoked import")
	}
}

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
