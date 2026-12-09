package server

// Phase 24.6-02 (D-24.6-03/04/08/09/10/11): parked change + real author
// without `approved` membership surfaces a linked `pending_memberships`
// resolution in the existing member surface. `include` grants `approved`
// (change stays `parked`); `exclude` denies membership and rejects canonically
// with a logged reason. Contact, membership and change are separate; no
// cascade; no `approved` change state. Real mux + real gate + real project;
// no new route/kind/queue.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/crypto"
)

func membershipResolutionRig(t *testing.T, name string) (*Server, *http.ServeMux, string, int64, string, int64, string) {
	t.Helper()
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser(name+"_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject(name, "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	collab, _ := crypto.GenerateIdentity()
	collabDID := collab.UserID

	changeID, err := srv.database.CreatePendingChangeFullWithStagedKey(project.ID, owner.ID, "upload", "", "x.txt", "Subir x", "inst", "pc", "hash", "key-"+name)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetParkingAuthorDID(changeID, collabDID); err != nil {
		t.Fatal(err)
	}
	return srv, mux, cookie, project.ID, collabDID, changeID, ""
}

func parkingRawStatus(t *testing.T, srv *Server, id int64) string {
	t.Helper()
	var st string
	if err := srv.database.QueryRow(`SELECT raw_status FROM parking WHERE id=?`, id).Scan(&st); err != nil {
		t.Fatal(err)
	}
	return st
}

func remoteMemberStatus(t *testing.T, srv *Server, projectID int64, did string) string {
	t.Helper()
	m, _ := srv.database.GetRemoteProjectMember(projectID, did)
	if m == nil {
		return ""
	}
	return m.Status
}

func postResolveMembership(t *testing.T, mux *http.ServeMux, cookie string, body map[string]interface{}) (int, string) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/projects/members", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func matrixPendingMemberships(t *testing.T, mux *http.ServeMux, cookie string, projectID int64) []map[string]interface{} {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/sync/decision-matrix?project_id="+strconv.FormatInt(projectID, 10)+"&role=owner", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("matrix = %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		PendingMemberships []map[string]interface{} `json:"pending_memberships"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.PendingMemberships
}

func TestMembershipResolutionNoCascade(t *testing.T) {
	srv, mux, cookie, projectID, collabDID, changeID, _ := membershipResolutionRig(t, "m24_nocascade")

	// A linked contact exists; it must not be touched by membership resolution.
	op, _ := srv.database.GetOperatorUserID()
	if _, err := srv.database.UpsertContactByDID(op, collabDID, "Colab", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.MarkContactVerified(op, collabDID); err != nil {
		t.Fatal(err)
	}

	// Parked change with real author + no `approved` membership is detectable.
	pending := matrixPendingMemberships(t, mux, cookie, projectID)
	var hit map[string]interface{}
	for _, p := range pending {
		if p["did"] == collabDID || p["did"] == normalizeInviteDID(collabDID) {
			hit = p
		}
	}
	if hit == nil {
		t.Fatalf("no pending_membership for DID; got %+v", pending)
	}
	if hit["pending_count"].(float64) < 1 {
		t.Fatalf("pending_count = %v", hit["pending_count"])
	}
	if parkingRawStatus(t, srv, changeID) != "pending" {
		t.Fatalf("change not parked")
	}
	_ = changeID
	if remoteMemberStatus(t, srv, projectID, collabDID) == "approved" {
		t.Fatalf("member already approved")
	}
	// contact snapshot unchanged
	c1, _ := srv.database.GetContactByDID(op, collabDID)

	code, body := postResolveMembership(t, mux, cookie, map[string]interface{}{
		"project_id": projectID, "did": collabDID, "change_id": changeID,
		"action": "resolve_membership", "decision": "exclude",
	})
	if code < 200 || code >= 300 {
		t.Fatalf("exclude = %d %s", code, body)
	}
	c2, _ := srv.database.GetContactByDID(op, collabDID)
	if (c1 == nil) != (c2 == nil) || (c1 != nil && c1.VerifiedAt != c2.VerifiedAt) {
		t.Fatalf("contact changed across membership resolution")
	}
}

func TestIncludeLeavesChangeParked(t *testing.T) {
	srv, mux, cookie, projectID, collabDID, changeID, _ := membershipResolutionRig(t, "m24_include")

	code, body := postResolveMembership(t, mux, cookie, map[string]interface{}{
		"project_id": projectID, "did": collabDID, "change_id": changeID,
		"action": "resolve_membership", "decision": "include",
	})
	if code < 200 || code >= 300 {
		t.Fatalf("include = %d %s", code, body)
	}
	if remoteMemberStatus(t, srv, projectID, collabDID) != "approved" {
		t.Fatalf("member not approved")
	}
	if parkingRawStatus(t, srv, changeID) != "pending" {
		t.Fatalf("include changed change state to %s, want parked/pending", parkingRawStatus(t, srv, changeID))
	}
	// Pending membership disappears once `approved`.
	pending := matrixPendingMemberships(t, mux, cookie, projectID)
	for _, p := range pending {
		if p["did"] == collabDID {
			t.Fatalf("approved member still pending %+v", p)
		}
	}
}

func TestExcludeRejectsCanonically(t *testing.T) {
	srv, mux, cookie, projectID, collabDID, changeID, _ := membershipResolutionRig(t, "m24_exclude")

	code, body := postResolveMembership(t, mux, cookie, map[string]interface{}{
		"project_id": projectID, "did": collabDID, "change_id": changeID,
		"action": "resolve_membership", "decision": "exclude",
	})
	if code < 200 || code >= 300 {
		t.Fatalf("exclude = %d %s", code, body)
	}
	// RejectPendingChange writes `rejected` canonically and removes the
	// resolved parking row (23.13); the observable outcome is: no longer
	// `parked`, not retained `rejected`, rejection recorded in activity.
	var still int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE id=?`, changeID).Scan(&still); err != nil {
		t.Fatal(err)
	}
	if still != 0 {
		t.Fatalf("rejected change still in parking (status %s)", parkingRawStatus(t, srv, changeID))
	}
	if remoteMemberStatus(t, srv, projectID, collabDID) == "approved" {
		t.Fatalf("exclude created approved")
	}
	var logCount int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM activity_log WHERE action='membership_excluded'`).Scan(&logCount); err != nil {
		t.Fatal(err)
	}
	if logCount == 0 {
		t.Fatal("no membership_excluded activity row")
	}
}

func TestPendingMembershipsInMatrix(t *testing.T) {
	srv, mux, cookie, projectID, collabDID, _, _ := membershipResolutionRig(t, "m24_pending")

	// Second parked change for the same DID in the other spelling.
	id2, err := srv.database.CreatePendingChangeFullWithStagedKey(projectID, 1, "upload", "", "y.txt", "Subir y", "inst", "pc", "hash2", "key2")
	if err != nil {
		t.Fatal(err)
	}
	otherSpelling := collabDID
	// Convert canonical `did:ed25519:x` to underscore form `did_ed25519_x`.
	if len(collabDID) > len("did:ed25519:") {
		otherSpelling = "did_ed25519_" + collabDID[len("did:ed25519:"):]
	}
	if err := srv.database.SetParkingAuthorDID(id2, otherSpelling); err != nil {
		t.Fatal(err)
	}

	pending := matrixPendingMemberships(t, mux, cookie, projectID)
	var hit map[string]interface{}
	for _, p := range pending {
		if normalizeInviteDID(strings.TrimSpace(asString(p["did"]))) == collabDID || asString(p["did"]) == collabDID || asString(p["did"]) == otherSpelling {
			hit = p
		}
	}
	if hit == nil {
		t.Fatalf("no pending for DID; %+v", pending)
	}
	if hit["pending_count"].(float64) != 2 {
		t.Fatalf("pending_count = %v, want 2 (two spellings, same DID); hit=%+v", hit["pending_count"], hit)
	}
}

func asString(v interface{}) string {
	s, _ := v.(string)
	return s
}

func TestPendingMembershipsEmptyNotNull(t *testing.T) {
	srv, mux, cookie, projectID, _, _, _ := membershipResolutionRig(t, "m24_empty_keep")
	_ = srv
	// No parked changes scenario uses a fresh project; reuse rig but clear.
	if _, err := srv.database.Exec(`DELETE FROM parking WHERE project_id=?`, projectID); err != nil {
		t.Fatal(err)
	}
	out := matrixPendingMemberships(t, mux, cookie, projectID)
	if out == nil {
		t.Fatal("pending_memberships must be [] not null")
	}
	if len(out) != 0 {
		t.Fatalf("expected empty, got %+v", out)
	}
}
