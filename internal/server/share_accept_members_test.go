package server

// Full-chain reproduction of the LAN share flow end-to-end:
// token minted by handleShare → join/accept on the owner → the
// collaborator must appear in GetProjectMembers. Guards against a
// regression where a successful accept syncs but never registers a
// visible member on the owner.

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func TestShareAcceptChain_RegistersVisibleMember(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("sharechain", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	const joinSecret = "chainscret"
	token, err := GenerateJoinToken([]byte(joinSecret), "http://192.168.1.10:8090", "sharechain", proj.ID, "/", "rw", time.Now().Add(30*time.Minute), "")
	if err != nil {
		t.Fatal(err)
	}

	// Step 1: the owner stores the invite (handleShare → share-incoming).
	if _, err := d.CreateIncomingShare(token, "PC-A", "http://192.168.1.10:8090", proj.ID, "sharechain", "/", "rw", time.Now().Add(30*time.Minute), "", 0); err != nil {
		t.Fatal(err)
	}

	// Step 2: B accepts — the exact hop handleAcceptShare performs, but
	// without display_name (current LAN share payload shape).
	acceptBody, _ := json.Marshal(map[string]string{"token": token})
	acceptReq := httptest.NewRequest("POST", "/api/project/join/accept", bytes.NewReader(acceptBody))
	acceptReq.Header.Set("Content-Type", "application/json")
	acceptRec := httptest.NewRecorder()
	h := &ProjectJoinAcceptHandler{Database: d, JoinSecret: []byte(joinSecret)}
	h.ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("join/accept: expected 200, got %d: %s", acceptRec.Code, acceptRec.Body.String())
	}

	var joined struct {
		UserID int64 `json:"user_id"`
	}
	if err := json.NewDecoder(acceptRec.Body).Decode(&joined); err != nil {
		t.Fatal(err)
	}
	if joined.UserID == 0 {
		t.Fatal("join/accept did not return a user_id")
	}

	// Step 3: the owner's member list must contain the collaborator.
	members, err := d.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range members {
		if m.UserID == joined.UserID {
			found = true
			if m.Access != "rw" {
				t.Errorf("expected collaborator access=rw, got %q", m.Access)
			}
			if m.Username == "" && m.DisplayName == "" {
				t.Errorf("member %d has no usable identity (username/display_name empty)", joined.UserID)
			}
			t.Logf("member visible: user_id=%d username=%q display_name=%q folder=%q access=%q",
				m.UserID, m.Username, m.DisplayName, m.FolderPath, m.Access)
		}
	}
	if !found {
		t.Fatalf("collaborator user_id=%d NOT present in project members list (rows=%d)", joined.UserID, len(members))
	}
}

// TestShareAcceptChain_DedupeAcrossAccepts verifies repeated accepts for the
// same (project, folder, access) keep one member row (EnsureCollaboratorUser
// reuses the user) and that a later accept WITH a display name refreshes the
// member's visible identity (recovery for rows created anhydrously).
func TestShareAcceptChain_DedupeAcrossAccepts(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("dedupechain", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	const joinSecret = "dedupsec"
	h := &ProjectJoinAcceptHandler{Database: d, JoinSecret: []byte(joinSecret)}

	firstUserID := int64(0)
	for i := 0; i < 2; i++ {
		token, err := GenerateJoinToken([]byte(joinSecret), "http://192.168.1.10:8090", "dedupechain", proj.ID, "/", "rw", time.Now().Add(30*time.Minute), "")
		if err != nil {
			t.Fatal(err)
		}
		body := map[string]string{"token": token}
		if i == 1 {
			// Second accept comes from the fixed flow carrying the identity.
			body["display_name"] = "PC-B"
		}
		acceptBody, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/project/join/accept", bytes.NewReader(acceptBody))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("accept #%d: expected 200, got %d: %s", i+1, rec.Code, rec.Body.String())
		}
		var joined struct {
			UserID int64 `json:"user_id"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&joined); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstUserID = joined.UserID
		} else if joined.UserID != firstUserID {
			t.Errorf("expected same collaborator user on repeated accept, got %d then %d", firstUserID, joined.UserID)
		}
	}

	members, err := d.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	collabRows := 0
	for _, m := range members {
		if m.UserID == firstUserID {
			collabRows++
			if m.DisplayName != "PC-B" {
				t.Errorf("expected member display_name to refresh to \"PC-B\", got %q", m.DisplayName)
			}
			t.Logf("member visible: user_id=%d display_name=%q access=%q", m.UserID, m.DisplayName, m.Access)
		}
	}
	if collabRows != 1 {
		t.Errorf("expected exactly 1 member row for the collaborator after repeated accepts, got %d", collabRows)
	}
}

// TestShareAcceptChain_WarningsVisibleEndToEnd is the 22.10-01 tracer test
// (D-06): the owner-side contact step is warn-only, and its warning must
// stay visible end-to-end. Fresh test DBs carry no operator_user_id setting,
// so GetOperatorUserID fails and the contact step is skipped — the exact
// fully-silent branch F-22.10-01 reported. The test asserts the warnings
// key is present on the 200 owner accept response AND that the joiner
// handleAcceptShare carries it through verbatim.
func TestShareAcceptChain_WarningsVisibleEndToEnd(t *testing.T) {
	ownerDB := newTestDB(t)
	defer ownerDB.Close()

	owner, err := ownerDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := ownerDB.CreateProject("warnchain", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	const joinSecret = "warnsecret"
	ownerMux := http.NewServeMux()
	ownerMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{Database: ownerDB, JoinSecret: []byte(joinSecret)})
	ownerSrv := httptest.NewServer(ownerMux)
	defer ownerSrv.Close()

	// Pair half 1 — owner handler direct: with no operator configured the
	// operator fallback (2370cdc3) registers the contact successfully, so the
	// warnings array may legitimately be empty here. Its presence is the contract.
	token, err := GenerateJoinToken([]byte(joinSecret), ownerSrv.URL, "warnchain", proj.ID, "/", "rw", time.Now().Add(30*time.Minute), "")
	if err != nil {
		t.Fatal(err)
	}
	acceptBody, _ := json.Marshal(map[string]string{"token": token})
	acceptReq := httptest.NewRequest("POST", "/api/project/join/accept", bytes.NewReader(acceptBody))
	acceptReq.Header.Set("Content-Type", "application/json")
	acceptRec := httptest.NewRecorder()
	(&ProjectJoinAcceptHandler{Database: ownerDB, JoinSecret: []byte(joinSecret)}).ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("owner join/accept: expected 200, got %d: %s", acceptRec.Code, acceptRec.Body.String())
	}
	var ownerResp struct {
		UserID   int64    `json:"user_id"`
		Warnings []string `json:"warnings"`
	}
	rawOwner := map[string]interface{}{}
	if err := json.NewDecoder(acceptRec.Body).Decode(&rawOwner); err != nil {
		t.Fatal(err)
	}
	if _, ok := rawOwner["warnings"]; !ok {
		t.Fatalf("owner join/accept 200 is missing the warnings key: %v", rawOwner)
	}
	if _, ok := rawOwner["warnings"].([]interface{}); !ok {
		t.Fatalf("owner warnings is not an array: %v", rawOwner["warnings"])
	}
	if err := json.Unmarshal(mustJSONMap(t, rawOwner), &ownerResp); err != nil {
		t.Fatal(err)
	}
	if ownerResp.UserID == 0 {
		t.Fatal("owner join/accept did not return a user_id")
	}

	// Pair half 2 — joiner handleAcceptShare against the live owner above:
	// its 200 must surface a Spanish warning from the chain.
	joinerDB := newTestDB(t)
	defer joinerDB.Close()
	share, err := joinerDB.CreateIncomingShare(token, "PC-A", ownerSrv.URL, proj.ID, "warnchain", "/", "rw", time.Now().Add(30*time.Minute), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	joinerBody, _ := json.Marshal(map[string]interface{}{
		"share_id":   share.ID,
		"local_path": mustAcceptDir(t, "warncopy"),
	})
	joinerReq := httptest.NewRequest("POST", "/api/network/shares/accept", bytes.NewReader(joinerBody))
	joinerReq.Header.Set("Content-Type", "application/json")
	joinerRec := httptest.NewRecorder()
	(&NetworkHandler{database: joinerDB}).handleAcceptShare(joinerRec, joinerReq)
	if joinerRec.Code != http.StatusOK {
		t.Fatalf("joiner shares/accept: expected 200, got %d: %s", joinerRec.Code, joinerRec.Body.String())
	}
	var joinerResp struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.NewDecoder(joinerRec.Body).Decode(&joinerResp); err != nil {
		t.Fatal(err)
	}
	// 22.12-12 (G-22.12-2-1): the joiner writes the owner contact synchronously
	// and emits its OWN gate warning when its DB carries no operator (this fresh
	// test DB). Owner warnings are re-emitted when the owner produced any, but
	// the operator fallback (2370cdc3) means the owner side may be warning-free.
	// The end-to-end contract is that the joiner surfaces a Spanish warning.
	foundWarning := false
	for _, w := range joinerResp.Warnings {
		if strings.Contains(w, "contacto") {
			foundWarning = true
		}
	}
	if !foundWarning {
		t.Fatalf("joiner response must surface a Spanish contact warning, got %q", joinerResp.Warnings)
	}
}

func mustJSONMap(t *testing.T, v map[string]interface{}) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestShareAccept_BothDBsContactByDID is the 22.10-02 E1 trigger test
// (D-05): one accept leaves a member row plus a contact row in the owner DB
// and a DID-keyed contact row in the joiner DB, both responses carrying the
// same owner_did. F-UAT-09 (owner UAT 2026-10-13): the joiner's own DID now
// rides the accept body, so the owner-side contact row binds it at accept
// (BindContactDID finally has a caller) and stamps verified on this first
// authenticated exchange — the old "empty DID pending-first-encounter"
// contract is superseded.
func TestShareAccept_BothDBsContactByDID(t *testing.T) {
	ownerDB := newTestDB(t)
	defer ownerDB.Close()

	owner, err := ownerDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := ownerDB.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	proj, err := ownerDB.CreateProject("bothdbs", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	ownerIdent, err := NewIdentityHandler(ownerDB).GetOrCreateIdentity()
	if err != nil {
		t.Fatalf("owner identity: %v", err)
	}
	if ownerIdent.UserID == "" {
		t.Fatal("owner identity has an empty DID")
	}

	const joinSecret = "bothdbssecret"
	ownerMux := http.NewServeMux()
	ownerMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{Database: ownerDB, JoinSecret: []byte(joinSecret)})
	ownerSrv := httptest.NewServer(ownerMux)
	defer ownerSrv.Close()

	joinerDB := newTestDB(t)
	defer joinerDB.Close()
	joinerOp, err := joinerDB.CreateUser("joiner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := joinerDB.SetSetting("operator_user_id", strconv.FormatInt(joinerOp.ID, 10)); err != nil {
		t.Fatal(err)
	}
	// F-UAT-09: the joiner's own DID rides the accept body so the owner can
	// bind it to the collaborator row. Create the identity before accepting.
	joinerIdent, err := NewIdentityHandler(joinerDB).GetOrCreateIdentity()
	if err != nil {
		t.Fatalf("joiner identity: %v", err)
	}
	if joinerIdent.UserID == "" {
		t.Fatal("joiner identity has an empty DID")
	}


	token, err := GenerateJoinToken([]byte(joinSecret), ownerSrv.URL, "bothdbs", proj.ID, "/", "rw", time.Now().Add(30*time.Minute), "")
	if err != nil {
		t.Fatal(err)
	}
	share, err := joinerDB.CreateIncomingShare(token, "OwnerPC", ownerSrv.URL, proj.ID, "bothdbs", "/", "rw", time.Now().Add(30*time.Minute), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	joinerBody, _ := json.Marshal(map[string]interface{}{
		"share_id":    share.ID,
		"local_path":  mustAcceptDir(t, "bothdbscopy"),
		"joiner_did":  joinerIdent.UserID,
	})
	joinerReq := httptest.NewRequest("POST", "/api/network/shares/accept", bytes.NewReader(joinerBody))
	joinerReq.Header.Set("Content-Type", "application/json")
	joinerRec := httptest.NewRecorder()
	(&NetworkHandler{database: joinerDB}).handleAcceptShare(joinerRec, joinerReq)
	if joinerRec.Code != http.StatusOK {
		t.Fatalf("joiner shares/accept: expected 200, got %d: %s", joinerRec.Code, joinerRec.Body.String())
	}
	var joinerResp struct {
		Warnings []string `json:"warnings"`
		OwnerDID string   `json:"owner_did"`
	}
	rawJoiner := map[string]interface{}{}
	if err := json.NewDecoder(joinerRec.Body).Decode(&rawJoiner); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(mustJSONMap(t, rawJoiner), &joinerResp); err != nil {
		t.Fatal(err)
	}
	if joinerResp.OwnerDID != ownerIdent.UserID {
		t.Errorf("joiner owner_did = %q, want owner identity %q", joinerResp.OwnerDID, ownerIdent.UserID)
	}
	if len(joinerResp.Warnings) != 0 {
		t.Errorf("clean accept should carry zero warnings, got %q", joinerResp.Warnings)
	}

	// Owner DB: one non-owner member plus the operator's contact row for it.
	members, err := ownerDB.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	var collabID int64
	for _, m := range members {
		if m.UserID != owner.ID {
			collabID = m.UserID
		}
	}
	if collabID == 0 {
		t.Fatal("owner has no collaborator member row after accept")
	}
	ownerContacts, err := ownerDB.GetContacts(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	// F-UAT-09: the owner row binds the joiner's DID at accept and stamps
	// verified on this first authenticated exchange. (joinerIdent created
	// before the accept above.)
	foundOwnerContact := false
	for _, c := range ownerContacts {
		if c.DID == joinerIdent.UserID {
			foundOwnerContact = true
			if c.VerifiedAt == "" {
				t.Errorf("owner contact row keyed by joiner DID %q is unverified after accept (F-UAT-09)", joinerIdent.UserID)
			}
		}
	}
	if !foundOwnerContact {
		t.Errorf("owner DB has no contact row for collaborator %d (contacts=%d)", collabID, len(ownerContacts))
	}

	// Joiner DB: one contact row keyed by the owner DID (D-05).
	joinerContacts, err := joinerDB.GetContacts(joinerOp.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundJoinerContact := false
	for _, c := range joinerContacts {
		if c.DID == ownerIdent.UserID {
			foundJoinerContact = true
			if c.DisplayName != "OwnerPC" {
				t.Errorf("joiner contact display_name = %q, want share from_name %q", c.DisplayName, "OwnerPC")
			}
			t.Logf("joiner contact: did=%q display=%q", c.DID, c.DisplayName)
		}
	}
	if !foundJoinerContact {
		t.Errorf("joiner DB has no contact row keyed by owner DID %q (contacts=%d)", ownerIdent.UserID, len(joinerContacts))
	}
}

// TestShareAccept_FullWarningsPerFailedStep is the 22.10-02 D-06/D-08 test:
// every post-member step fails, the join still returns 200, and the response
// carries owner_did plus exactly one Spanish plain-language warning per
// failed step, in chain order, with no raw error text. Failures are forced by
// dropping the three warn-only tables on a scratch file DB opened beside the
// migrated handle.
func TestShareAccept_FullWarningsPerFailedStep(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "warnfull.db")
	d, err := db.New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("warnfull", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Sabotage: drop every table a warn-only step writes. The member chain
	// (users, project_members, projects, settings) stays intact.
	// 22.10-GAP-GHOST-REMOTE: the owner-side remote row no longer exists,
	// so remote_projects is not a warn site and is left intact.
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, tbl := range []string{"project_invites", "activity_log", "contacts"} {
		if _, err := raw.Exec(`DROP TABLE IF EXISTS ` + tbl); err != nil {
			t.Fatalf("drop %s: %v", tbl, err)
		}
	}
	raw.Close()

	const joinSecret = "warnfullsecret"
	token, err := GenerateJoinToken([]byte(joinSecret), "http://192.168.1.99:8090", "warnfull", proj.ID, "/", "rw", time.Now().Add(30*time.Minute), "")
	if err != nil {
		t.Fatal(err)
	}
	acceptBody, _ := json.Marshal(map[string]string{"token": token})
	acceptReq := httptest.NewRequest("POST", "/api/project/join/accept", bytes.NewReader(acceptBody))
	acceptReq.Header.Set("Content-Type", "application/json")
	acceptRec := httptest.NewRecorder()
	(&ProjectJoinAcceptHandler{Database: d, JoinSecret: []byte(joinSecret)}).ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("join/accept with all post-member steps failing: expected 200, got %d: %s", acceptRec.Code, acceptRec.Body.String())
	}
	var resp struct {
		UserID   int64    `json:"user_id"`
		Warnings []string `json:"warnings"`
		OwnerDID string   `json:"owner_did"`
	}
	rawResp := map[string]interface{}{}
	if err := json.NewDecoder(acceptRec.Body).Decode(&rawResp); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(mustJSONMap(t, rawResp), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.UserID == 0 {
		t.Fatal("join/accept did not return a user_id even though the member write succeeded")
	}
	if resp.OwnerDID == "" {
		t.Error("join/accept 200 is missing owner_did on the all-failing path")
	}
	// One entry per failed post-member step, in chain order: invite-mark,
	// activity-log, contact write. (22.10-GAP-GHOST-REMOTE removed the
	// owner-side remote-project warn site: the row pointed at self.)
	wantKeywords := []string{"invitación", "actividad", "contacto"}
	if len(resp.Warnings) != len(wantKeywords) {
		t.Fatalf("expected %d warnings (one per failed step), got %d: %q", len(wantKeywords), len(resp.Warnings), resp.Warnings)
	}
	for i, kw := range wantKeywords {
		w := resp.Warnings[i]
		if !strings.Contains(w, kw) {
			t.Errorf("warning %d should name its step (%q), got %q", i, kw, w)
		}
		for _, leaked := range []string{"no such table", "SQL", "sqlite", "UNIQUE", "constraint", "error:"} {
			if strings.Contains(w, leaked) {
				t.Errorf("warning %d leaks raw error text (%q): %q", i, leaked, w)
			}
		}
	}
}
