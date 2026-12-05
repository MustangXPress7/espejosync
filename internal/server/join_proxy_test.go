package server

// The join proxy is the single cross-instance join path (LAN or Tailcat):
// with an empty tc_addr it dials the owner's server_url directly — a LAN
// join that runs server-side on B, so the browser never fetches a foreign
// origin (no CORS/mixed-content "Failed to fetch"). A malformed tailcat
// address is still rejected, never silently downgraded.
//
// Regression for: "failed to fetch" when adding the invitation token on B —
// the browser direct-join branch fetched the owner's server_url
// cross-origin and choked; the proxy path removes that dependency.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 23.20 audit (supporting only): uses handleRemoteProjectJoinProxy with an
// injected user context; supporting, not a real-flow proof.
func TestJoinProxy_LANViaEmptyTailcatAddr(t *testing.T) {
	ownerDB := newTestDB(t)
	defer ownerDB.Close()

	ownerUser, err := ownerDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := ownerDB.CreateProject("venus", "", "", ownerUser.ID)
	if err != nil {
		t.Fatal(err)
	}

	const joinSecret = "proxysec"
	token, err := GenerateJoinToken([]byte(joinSecret), "http://192.168.1.10:8090", "venus", proj.ID, "/", "rw", time.Now().Add(30*time.Minute), "")
	if err != nil {
		t.Fatal(err)
	}

	// Owner instance (A) answering /api/project/join + /accept directly —
	// the target of the proxy's server-to-server calls.
	ownerMux := http.NewServeMux()
	ownerMux.Handle("/api/project/join", &ProjectJoinHandler{Database: ownerDB, JoinSecret: []byte(joinSecret)})
	ownerMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{Database: ownerDB, JoinSecret: []byte(joinSecret)})
	owner := httptest.NewServer(ownerMux)
	defer owner.Close()

	// B: local instance proxying the join to the owner over plain HTTP.
	bDB := newTestDB(t)
	defer bDB.Close()
	s := &Server{database: bDB, syncClient: &SyncClient{Database: bDB}}

	body, _ := json.Marshal(map[string]interface{}{
		"token":      token,
		"tc_addr":    "",
		"tc_port":    9091,
		"server_url": owner.URL,
	})
	rec := httptest.NewRecorder()
	s.handleRemoteProjectJoinProxy(rec, reqWithUser("POST", "/api/remote-projects/preview-join", string(body), 999, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("LAN proxy join: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var joined struct {
		ProjectID   int64  `json:"project_id"`
		ProjectName string `json:"project_name"`
		ServerURL   string `json:"server_url"`
		Username    string `json:"username"`
		TcPort      int    `json:"tc_port"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&joined); err != nil {
		t.Fatal(err)
	}
	if joined.ProjectID != proj.ID || joined.ProjectName != "venus" {
		t.Fatalf("proxy join returned wrong project: %+v", joined)
	}
	if joined.ServerURL != owner.URL {
		t.Errorf("server_url = %q, want the owner's %q", joined.ServerURL, owner.URL)
	}
	if joined.Username == "" {
		t.Error("expected collaborator credentials from the owner")
	}
	if joined.TcPort != 9091 {
		t.Errorf("tc_port = %d, want 9091 (tailcat dial port must reach the client)", joined.TcPort)
	}

	// Malformed tailcat address is still rejected (no silent fallback).
	badBody, _ := json.Marshal(map[string]interface{}{
		"token":      token,
		"tc_addr":    "not-a-tc-address",
		"server_url": owner.URL,
	})
	rec2 := httptest.NewRecorder()
	s.handleRemoteProjectJoinProxy(rec2, reqWithUser("POST", "/api/remote-projects/preview-join", string(badBody), 999, "application/json"))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("malformed tc_addr: expected 400, got %d: %s", rec2.Code, rec2.Body.String())
	}
}

// TestJoinProxy_StampsServerDIDSingleVerifiedContact (22.12-08, G-22.12-1-5):
// the preview-join proxy stamps the joiner's TRUE DID — resolved server-side
// via GetOrCreateIdentity on the joining instance, never a client value —
// so the inviter-side accept unifies DID-first into exactly one verified
// owner-side contact row even when a LAN-leg DID row already exists (the
// inverted-leg duplicate-contact shape: no second permanently DID-less row,
// correct name kept per the D-06 guard).
func TestJoinProxy_StampsServerDIDSingleVerifiedContact(t *testing.T) {
	ownerDB := newTestDB(t)
	defer ownerDB.Close()

	ownerUser, err := ownerDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := ownerDB.SetSetting("operator_user_id", strconv.FormatInt(ownerUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	proj, err := ownerDB.CreateProject("venus", "", "", ownerUser.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Joining instance (B) with a deterministic operator display name — this
	// is the "correct name" the owner-side row must carry after the accept.
	joinerDB := newTestDB(t)
	defer joinerDB.Close()
	joinerOp, err := joinerDB.CreateUser("joiner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := joinerDB.SetSetting("operator_user_id", strconv.FormatInt(joinerOp.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if err := joinerDB.UpdateDisplayName(joinerOp.ID, "Maquina Colaboradora"); err != nil {
		t.Fatal(err)
	}
	joinerIdent, err := NewIdentityHandler(joinerDB).GetOrCreateIdentity()
	if err != nil {
		t.Fatalf("joiner identity: %v", err)
	}

	// Pre-existing LAN-leg row: the joiner's TRUE DID with an odd
	// FromName-derived name — the row the buggy proxy path orphaned beside
	// its DID-less duplicate.
	if _, err := ownerDB.UpsertContactByDID(ownerUser.ID, joinerIdent.UserID, "operator", "100.64.0.5:41641", ""); err != nil {
		t.Fatalf("seed LAN-leg DID row: %v", err)
	}

	const joinSecret = "proxysecdid"
	token, err := GenerateJoinToken([]byte(joinSecret), "http://192.168.1.10:8090", "venus", proj.ID, "/", "rw", time.Now().Add(30*time.Minute), "")
	if err != nil {
		t.Fatal(err)
	}

	ownerMux := http.NewServeMux()
	ownerMux.Handle("/api/project/join", &ProjectJoinHandler{Database: ownerDB, JoinSecret: []byte(joinSecret)})
	ownerMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{Database: ownerDB, JoinSecret: []byte(joinSecret)})
	owner := httptest.NewServer(ownerMux)
	defer owner.Close()

	s := &Server{database: joinerDB, syncClient: &SyncClient{Database: joinerDB}}

	body, _ := json.Marshal(map[string]interface{}{
		"token":      token,
		"tc_addr":    "",
		"tc_port":    9091,
		"server_url": owner.URL,
	})
	rec := httptest.NewRecorder()
	s.handleRemoteProjectJoinProxy(rec, reqWithUser("POST", "/api/remote-projects/preview-join", string(body), 999, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("LAN proxy join: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	contacts, err := ownerDB.GetContacts(ownerUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(contacts) != 1 {
		t.Fatalf("proxy accept left %d owner-side contact rows, want exactly 1 (no DID-less duplicate)", len(contacts))
	}
	c := contacts[0]
	if c.DID != joinerIdent.UserID {
		t.Errorf("owner contact did = %q, want joiner TRUE DID %q", c.DID, joinerIdent.UserID)
	}
	if c.VerifiedAt == "" {
		t.Error("owner contact row is unverified after proxy accept (first authenticated exchange must stamp it)")
	}
	if c.DisplayName != "Maquina Colaboradora" {
		t.Errorf("owner contact name = %q, want the correct joiner name (D-06 guard must not keep the odd LAN-leg name)", c.DisplayName)
	}
}

// TestJoinProxy_MergesStrandedDidlessRow (22.12-08, G-22.12-1-5): an
// already-stranded DID-less row (minted by a pre-fix DID-less accept for the
// live membership) folds one-way into the true-DID row when the inverted leg
// is redeemed through the proxy: exactly one verified owner-side contact,
// correct name kept, orphan dropped so no stale LAN card survives.
func TestJoinProxy_MergesStrandedDidlessRow(t *testing.T) {
	ownerDB := newTestDB(t)
	defer ownerDB.Close()

	ownerUser, err := ownerDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := ownerDB.SetSetting("operator_user_id", strconv.FormatInt(ownerUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	proj, err := ownerDB.CreateProject("venus", "", "", ownerUser.ID)
	if err != nil {
		t.Fatal(err)
	}

	joinerDB := newTestDB(t)
	defer joinerDB.Close()
	joinerOp, err := joinerDB.CreateUser("joiner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := joinerDB.SetSetting("operator_user_id", strconv.FormatInt(joinerOp.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if err := joinerDB.UpdateDisplayName(joinerOp.ID, "Maquina Colaboradora"); err != nil {
		t.Fatal(err)
	}
	joinerIdent, err := NewIdentityHandler(joinerDB).GetOrCreateIdentity()
	if err != nil {
		t.Fatalf("joiner identity: %v", err)
	}

	// The live membership this accept will re-adopt (EnsureCollaboratorUser
	// reuses the member row per project/folder/access, so the pre-fix
	// orphan shares its remote id).
	collab, err := ownerDB.CreateUser("stuckmember", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := ownerDB.AddProjectMember(proj.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	// History: LAN-leg DID row (odd name) plus the stranded DID-less row
	// with the correct name for the same membership.
	if _, err := ownerDB.UpsertContactByDID(ownerUser.ID, joinerIdent.UserID, "operator", "", ""); err != nil {
		t.Fatalf("seed survivor: %v", err)
	}
	if _, err := ownerDB.UpsertContact(ownerUser.ID, collab.ID, "Maquina Colaboradora", "100.64.0.9:41641", "http://colab:9091"); err != nil {
		t.Fatalf("seed orphan: %v", err)
	}

	const joinSecret = "proxysecmerge"
	token, err := GenerateJoinToken([]byte(joinSecret), "http://192.168.1.10:8090", "venus", proj.ID, "/", "rw", time.Now().Add(30*time.Minute), "")
	if err != nil {
		t.Fatal(err)
	}

	ownerMux := http.NewServeMux()
	ownerMux.Handle("/api/project/join", &ProjectJoinHandler{Database: ownerDB, JoinSecret: []byte(joinSecret)})
	ownerMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{Database: ownerDB, JoinSecret: []byte(joinSecret)})
	owner := httptest.NewServer(ownerMux)
	defer owner.Close()

	s := &Server{database: joinerDB, syncClient: &SyncClient{Database: joinerDB}}

	body, _ := json.Marshal(map[string]interface{}{
		"token":      token,
		"tc_addr":    "",
		"tc_port":    9091,
		"server_url": owner.URL,
	})
	rec := httptest.NewRecorder()
	s.handleRemoteProjectJoinProxy(rec, reqWithUser("POST", "/api/remote-projects/preview-join", string(body), 999, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("LAN proxy join: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	contacts, err := ownerDB.GetContacts(ownerUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(contacts) != 1 {
		t.Fatalf("proxy accept left %d owner-side contact rows, want exactly 1 (stranded orphan merged)", len(contacts))
	}
	c := contacts[0]
	if c.DID != joinerIdent.UserID {
		t.Errorf("owner contact did = %q, want joiner TRUE DID %q", c.DID, joinerIdent.UserID)
	}
	if c.VerifiedAt == "" {
		t.Error("owner contact row is unverified after proxy accept")
	}
	if c.DisplayName != "Maquina Colaboradora" {
		t.Errorf("owner contact name = %q, want the correct name kept (orphan dropped)", c.DisplayName)
	}
	if c.RemoteUserID != collab.ID {
		t.Errorf("owner contact remote_user_id = %d, want the live membership %d adopted", c.RemoteUserID, collab.ID)
	}
}

// TestJoinProxy_InvalidDisplayNameDoesNotStrandMembership (22.12-12,
// G-22.12-2-1, task 2): an accept carrying a separator-bearing display name no
// longer hard-400s AFTER the member row and the used-invite mark committed.
// Pre-fix the display-name step returned 400 with membership already
// committed — the exact "membership without contact" stranding shape. Now the
// name is skipped with a warning, and the member row, the used invite and the
// operator contact row all land on the same 200.
func TestJoinProxy_InvalidDisplayNameDoesNotStrandMembership(t *testing.T) {
	ownerDB := newTestDB(t)
	defer ownerDB.Close()

	owner, err := ownerDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := ownerDB.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	proj, err := ownerDB.CreateProject("strand", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	const joinSecret = "strandsec"
	token, err := GenerateJoinToken([]byte(joinSecret), "http://192.168.1.10:8090", "strand", proj.ID, "/", "rw", time.Now().Add(30*time.Minute), "")
	if err != nil {
		t.Fatal(err)
	}
	// Persist the HMAC token as a pending invite row so the accept's
	// MarkProjectInviteUsed has something to consume (the share-link flow's
	// shape; GenerateJoinToken alone mints no row).
	if err := ownerDB.AddShareInvite(token, proj.ID, owner.ID, "/", "rw", time.Now().Add(30*time.Minute), ""); err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]string{"token": token, "display_name": "Bad/Name"})
	rec := httptest.NewRecorder()
	(&ProjectJoinAcceptHandler{Database: ownerDB, JoinSecret: []byte(joinSecret)}).
		ServeHTTP(rec, reqWithUser("POST", "/api/project/join/accept", string(body), 0, "application/json"))

	if rec.Code != http.StatusOK {
		t.Fatalf("accept with separator display name: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		UserID   int64    `json:"user_id"`
		Warnings []string `json:"warnings"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.UserID == 0 {
		t.Fatal("accept did not return a user_id")
	}

	// The skip warning is present, naming the display-name step.
	warnJoined := strings.Join(resp.Warnings, " | ")
	if !strings.Contains(warnJoined, "nombre visible") {
		t.Errorf("warnings = %q, want the display-name skip warning", resp.Warnings)
	}

	// Membership landed.
	members, err := ownerDB.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundMember := false
	for _, m := range members {
		if m.UserID == resp.UserID {
			foundMember = true
		}
	}
	if !foundMember {
		t.Fatalf("collaborator %d not in members after 200", resp.UserID)
	}

	// The invite was consumed (ValidateProjectInvite only returns used=0 rows).
	if _, err := ownerDB.ValidateProjectInvite(token); err == nil {
		t.Error("invite still pending after accept: MarkProjectInviteUsed did not run")
	}

	// The operator contact row landed despite the rejected name.
	contacts, err := ownerDB.GetContacts(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundContact := false
	for _, c := range contacts {
		if c.RemoteUserID == resp.UserID {
			foundContact = true
		}
	}
	if !foundContact {
		t.Errorf("operator has no contact row for collaborator %d after accept (contacts=%d)", resp.UserID, len(contacts))
	}
}
