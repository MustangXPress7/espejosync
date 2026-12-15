package server

// qt5 Task 3: a DID revoked by the owner is fenced (403) on the custodian
// for token push/pull/file/manifest once the hub revoke_member order drains;
// approved members keep working; and a collaborator token pull never acks
// the owner's collaborator->owner parked queue. Token requests go through
// the real registerRoutes mux + ReadTokenAuth chain over httptest.NewServer;
// the hub order drains through drainRevokeMember exactly like the
// delete_hosted_copy precedent in hosted_delete_test.go.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
	"espejosync/internal/sync"
)

type qt5TokenRig struct {
	srv         *Server
	ts          *httptest.Server
	projectID   int64
	gid         string
	ownerDID    string
	collabDID   string
	ownerToken  string
	collabToken string
}

const qt5TokenProjectID int64 = 9202

func bootQt5TokenRig(t *testing.T) *qt5TokenRig {
	t.Helper()
	srv := bootReadinessServer(t)

	ownerIdent, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	collabIdent, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	ownerDID := ownerIdent.UserID
	collabDID := collabIdent.UserID

	tree := t.TempDir()
	if err := os.WriteFile(filepath.Join(tree, "clip.mov"), []byte("qt5-hosted-tree"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Synthetic hosted project: only a remote_projects row (no local
	// projects row), exactly like a custodian-hosted copy.
	if err := srv.database.AddRemoteProject("http://custodio.test", "qt5-hosted", qt5TokenProjectID, "/", "rw", "hosted_9202", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := srv.database.GetRemoteProjectByProjectID(qt5TokenProjectID)
	if err != nil || rp == nil {
		t.Fatalf("custodian remote row missing: %v", err)
	}
	gid := db.GenerateGlobalProjectID()
	if err := srv.database.SetRemoteProjectGlobalID(int64(rp.ID), gid); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.UpdateRemoteProjectLocalPath(int64(rp.ID), tree); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetHostedProjectOwnerDID(qt5TokenProjectID, ownerDID); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetHostedProjectOwnerDIDGlobal(gid, ownerDID); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProjectMember(qt5TokenProjectID, nil, ownerDID, "owner", "approved"); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProjectMember(qt5TokenProjectID, nil, collabDID, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.database.CreateUser("hosted_9202", "pass", "user", 0); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	return &qt5TokenRig{
		srv:         srv,
		ts:          ts,
		projectID:   qt5TokenProjectID,
		gid:         gid,
		ownerDID:    ownerDID,
		collabDID:   collabDID,
		ownerToken:  mintReadToken(t, ownerIdent, qt5TokenProjectID, ownerDID, ts.URL),
		collabToken: mintReadToken(t, ownerIdent, qt5TokenProjectID, collabDID, ts.URL),
	}
}

func qt5TokenDo(t *testing.T, method, url string, body io.Reader, token string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

func qt5TokenPull(t *testing.T, rig *qt5TokenRig, token string) (int, string) {
	t.Helper()
	body := `{"project_id":` + strconv.FormatInt(rig.projectID, 10) + `,"since":""}`
	return qt5TokenDo(t, http.MethodPost, rig.ts.URL+"/api/sync/pull", strings.NewReader(body), token)
}

func qt5TokenPush(t *testing.T, rig *qt5TokenRig, token, path, content string) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("project_id", strconv.FormatInt(rig.projectID, 10))
	_ = mw.WriteField("instance_id", "inst-qt5")
	_ = mw.WriteField("instance_name", "Qt5")
	ops, _ := json.Marshal([]sync.Op{{Type: "upload", Path: path, Size: int64(len(content))}})
	_ = mw.WriteField("ops", string(ops))
	manifest := sync.Manifest{path: {Hash: "qt5hash", Size: int64(len(content)), MTime: 1}}
	_ = mw.WriteField("manifest", manifest.Marshal())
	part, err := mw.CreateFormFile(path, path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte(content))
	_ = mw.Close()

	req, err := http.NewRequest(http.MethodPost, rig.ts.URL+"/api/sync/push", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

// qt5DrainRevokeOrder enqueues one owner revoke_member hub command (the
// delete_hosted_copy precedent) and drains it through the executor.
func qt5DrainRevokeOrder(t *testing.T, rig *qt5TokenRig, memberDID, originOwnerDID string) bool {
	t.Helper()
	payload, _ := json.Marshal(map[string]interface{}{
		"global_project_id": rig.gid,
		"project_id":        rig.projectID,
		"member_did":        memberDID,
		"owner_did":         originOwnerDID,
	})
	id, err := rig.srv.database.EnqueueChange(rig.projectID, originOwnerDID, "hub", "owner", "revoke_member", string(payload), timeFuture())
	if err != nil {
		t.Fatal(err)
	}
	entry := db.InboxEntry{
		ID:        id,
		ProjectID: rig.projectID,
		Kind:      "revoke_member",
		Payload:   string(payload),
		DestDID:   "hub",
		Actor:     "owner",
		OriginDID: originOwnerDID,
	}
	return drainRevokeMember(rig.srv.database, entry)
}

func qt5MemberStatus(t *testing.T, rig *qt5TokenRig, did string) string {
	t.Helper()
	m, err := rig.srv.database.GetRemoteProjectMember(rig.projectID, did)
	if err != nil || m == nil {
		t.Fatalf("member row for %q missing: %v", did, err)
	}
	return m.Status
}

func TestQt5TokenFenceApprovedMemberStillWorks(t *testing.T) {
	rig := bootQt5TokenRig(t)

	status, body := qt5TokenPull(t, rig, rig.collabToken)
	if status != http.StatusOK {
		t.Fatalf("approved member token pull = %d: %s", status, body)
	}
	if !strings.Contains(body, "clip.mov") {
		t.Fatalf("approved member pull did not serve the granted tree: %s", body)
	}

	status, body = qt5TokenPush(t, rig, rig.collabToken, "approved-change.txt", "hola")
	if status != http.StatusOK {
		t.Fatalf("approved member token push = %d: %s", status, body)
	}
	pending, err := rig.srv.database.GetPendingChanges(rig.projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("approved member push parked %d changes, want 1", len(pending))
	}
}

func TestQt5TokenFenceRevokedPush403(t *testing.T) {
	rig := bootQt5TokenRig(t)
	if !qt5DrainRevokeOrder(t, rig, rig.collabDID, rig.ownerDID) {
		t.Fatal("revoke_member order refused for the bound owner DID")
	}
	if got := qt5MemberStatus(t, rig, rig.collabDID); got != "revoked" {
		t.Fatalf("member status after drain = %q, want revoked", got)
	}

	status, body := qt5TokenPush(t, rig, rig.collabToken, "revoked-change.txt", "no")
	if status != http.StatusForbidden {
		t.Fatalf("revoked member token push = %d (%s), want 403", status, body)
	}
	pending, err := rig.srv.database.GetPendingChanges(rig.projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("revoked push parked %d changes, want 0 (no register/auto-approve write)", len(pending))
	}
	if got := qt5MemberStatus(t, rig, rig.collabDID); got != "revoked" {
		t.Fatalf("revoked push resurrected membership: status = %q, want revoked", got)
	}
}

func TestQt5TokenFenceRevokedPull403(t *testing.T) {
	rig := bootQt5TokenRig(t)
	if !qt5DrainRevokeOrder(t, rig, rig.collabDID, rig.ownerDID) {
		t.Fatal("revoke_member order refused for the bound owner DID")
	}

	status, body := qt5TokenPull(t, rig, rig.collabToken)
	if status != http.StatusForbidden {
		t.Fatalf("revoked member token pull = %d (%s), want 403", status, body)
	}

	status, body = qt5TokenDo(t, http.MethodGet,
		rig.ts.URL+"/api/sync/manifest?project_id="+strconv.FormatInt(rig.projectID, 10), nil, rig.collabToken)
	if status != http.StatusForbidden {
		t.Fatalf("revoked member token manifest = %d (%s), want 403", status, body)
	}

	status, body = qt5TokenDo(t, http.MethodGet,
		rig.ts.URL+"/api/sync/file?project_id="+strconv.FormatInt(rig.projectID, 10)+"&path=clip.mov", nil, rig.collabToken)
	if status != http.StatusForbidden {
		t.Fatalf("revoked member token file = %d (%s), want 403", status, body)
	}
}

func TestQt5RevokeMemberDrainMarksRevokedAndTombstone(t *testing.T) {
	rig := bootQt5TokenRig(t)

	// Existing approved member: marked revoked, idempotent on re-drain.
	if !qt5DrainRevokeOrder(t, rig, rig.collabDID, rig.ownerDID) {
		t.Fatal("first drain refused")
	}
	if got := qt5MemberStatus(t, rig, rig.collabDID); got != "revoked" {
		t.Fatalf("status after drain = %q, want revoked", got)
	}
	if !qt5DrainRevokeOrder(t, rig, rig.collabDID, rig.ownerDID) {
		t.Fatal("idempotent re-drain refused")
	}
	if got := qt5MemberStatus(t, rig, rig.collabDID); got != "revoked" {
		t.Fatalf("status after re-drain = %q, want revoked", got)
	}

	// A DID with no custodian row gets a revoked tombstone, so a later
	// first push cannot auto-register over it.
	stranger, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if !qt5DrainRevokeOrder(t, rig, stranger.UserID, rig.ownerDID) {
		t.Fatal("tombstone drain refused")
	}
	if got := qt5MemberStatus(t, rig, stranger.UserID); got != "revoked" {
		t.Fatalf("tombstone status = %q, want revoked", got)
	}

	// A forged order (origin is not the bound owner DID) fails closed.
	victim, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if err := rig.srv.database.AddRemoteProjectMember(rig.projectID, nil, victim.UserID, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	if qt5DrainRevokeOrder(t, rig, victim.UserID, rig.collabDID) {
		t.Fatal("forged-owner revoke order was accepted")
	}
	if got := qt5MemberStatus(t, rig, victim.UserID); got != "approved" {
		t.Fatalf("forged order changed status to %q, want approved", got)
	}
}

func TestQt5HostedPullDoesNotAckOwnerQueue(t *testing.T) {
	rig := bootQt5TokenRig(t)

	// The collaborator parks a change on the custodian via token push.
	status, body := qt5TokenPush(t, rig, rig.collabToken, "cambio.txt", "datos")
	if status != http.StatusOK {
		t.Fatalf("collaborator token push = %d: %s", status, body)
	}
	pending, err := rig.srv.database.GetPendingChanges(rig.projectID)
	if err != nil || len(pending) != 1 {
		t.Fatalf("parked changes after push = %v (err %v), want 1", pending, err)
	}
	changeID := pending[0].ID

	// Collaborator token pull: must NOT receive or ack the owner's queue.
	status, body = qt5TokenPull(t, rig, rig.collabToken)
	if status != http.StatusOK {
		t.Fatalf("collaborator token pull = %d: %s", status, body)
	}
	var collabPull struct {
		CollaboratorChanges []map[string]interface{} `json:"collaborator_changes"`
	}
	if err := json.Unmarshal([]byte(body), &collabPull); err != nil {
		t.Fatalf("decode collaborator pull: %v (%s)", err, body)
	}
	if len(collabPull.CollaboratorChanges) != 0 {
		t.Fatalf("collaborator pull received owner-queue rows: %v", collabPull.CollaboratorChanges)
	}
	pending, err = rig.srv.database.GetPendingChanges(rig.projectID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, pc := range pending {
		if pc.ID == changeID {
			found = true
		}
	}
	if !found {
		t.Fatal("collaborator pull acked the owner's parked change")
	}

	// The strict owner's pull still sees it, and only that pull acks it.
	status, body = qt5TokenPull(t, rig, rig.ownerToken)
	if status != http.StatusOK {
		t.Fatalf("owner token pull = %d: %s", status, body)
	}
	var ownerPull struct {
		CollaboratorChanges []map[string]interface{} `json:"collaborator_changes"`
	}
	if err := json.Unmarshal([]byte(body), &ownerPull); err != nil {
		t.Fatalf("decode owner pull: %v (%s)", err, body)
	}
	found = false
	for _, c := range ownerPull.CollaboratorChanges {
		if id, ok := c["id"].(float64); ok && int64(id) == changeID {
			found = true
		}
	}
	if !found {
		t.Fatalf("owner pull did not receive the parked change: %s", body)
	}
	pending, err = rig.srv.database.GetPendingChanges(rig.projectID)
	if err != nil {
		t.Fatal(err)
	}
	for _, pc := range pending {
		if pc.ID == changeID {
			t.Fatal("owner pull did not ack the parked change")
		}
	}
}

// TestQt5OwnerRevokeEnqueuesHubOrder: the owner's DID revoke (real mux +
// gate cookie) keeps the subject-node member_revoked notice AND additionally
// parks the revoke_member hub order for the custodian.
func TestQt5OwnerRevokeEnqueuesHubOrder(t *testing.T) {
	srv, mux, cookie, opID := reviewTestServer(t)
	projDir := filepath.Join(t.TempDir(), "qt5revokeorder")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("qt5revokeorder", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProjectMember(project.ID, nil, memberAddedSubjectDID, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}

	rec := authed(t, mux, cookie, "DELETE",
		fmt.Sprintf("/api/projects/members?project_id=%d&did=%s", project.ID, url.QueryEscape(memberAddedSubjectDID)), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner revoke by DID = %d (%s)", rec.Code, rec.Body.String())
	}

	var payload, dest, actor string
	err = srv.database.QueryRow(
		`SELECT payload, dest_did, actor FROM parking WHERE kind = 'revoke_member' AND project_id = ? ORDER BY id DESC LIMIT 1`,
		project.ID,
	).Scan(&payload, &dest, &actor)
	if err != nil {
		t.Fatalf("revoke_member order not parked: %v", err)
	}
	if dest != "hub" || actor != "owner" {
		t.Fatalf("revoke_member order addressed dest=%q actor=%q, want hub/owner", dest, actor)
	}
	var p struct {
		GlobalProjectID string `json:"global_project_id"`
		ProjectID       int64  `json:"project_id"`
		MemberDID       string `json:"member_did"`
		OwnerDID        string `json:"owner_did"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		t.Fatalf("decode revoke_member payload: %v", err)
	}
	gid, err := srv.database.GlobalIDForProject(project.ID)
	if err != nil || strings.TrimSpace(gid) == "" {
		t.Fatalf("project global id: %q err=%v", gid, err)
	}
	if p.GlobalProjectID != gid || p.ProjectID != project.ID {
		t.Fatalf("payload identity gid=%q project=%d, want %q/%d", p.GlobalProjectID, p.ProjectID, gid, project.ID)
	}
	if normalizeInviteDID(p.MemberDID) != normalizeInviteDID(memberAddedSubjectDID) {
		t.Fatalf("payload member_did = %q, want %q", p.MemberDID, memberAddedSubjectDID)
	}

	// The pre-existing subject-node flow is unbroken.
	var notices int
	if err := srv.database.QueryRow(
		`SELECT COUNT(*) FROM parking WHERE kind = 'member_revoked' AND origin_did = ? AND project_id = ?`,
		memberAddedSubjectDID, project.ID,
	).Scan(&notices); err != nil {
		t.Fatal(err)
	}
	if notices != 1 {
		t.Fatalf("member_revoked notices parked = %d, want 1", notices)
	}
}
