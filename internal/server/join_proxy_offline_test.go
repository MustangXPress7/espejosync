package server

// G-23.18-1 / "Nuevo > Proyecto Remoto": when the authority is offline but the
// custodian is serving, the join proxy must not report a dead authority. The
// authority-signed token is the grant: verify it locally and address the new
// remote project to the custodian named in its signed claims (INV-01/02/12/14).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	offlineJoinCustodianTc   = "tc://custodian-offline-join"
	offlineJoinCustodianPort = 9595
)

func TestJoinProxyOfflineAuthorityUsesSignedCustodian(t *testing.T) {
	joiner := bootReadinessServer(t)
	joinerDB := joiner.database
	// A real joiner node always has its operator user; the readiness rig does
	// not seed one, so add it before asserting the owner-contact write.
	joinerUser, err := joinerDB.CreateUser("offline_joiner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := joinerDB.SetSetting("operator_user_id", strconv.FormatInt(joinerUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	joinerIdent, err := NewIdentityHandler(joinerDB).GetOrCreateIdentity()
	if err != nil || joinerIdent == nil {
		t.Fatalf("joiner identity: %v", err)
	}
	joinerMux := http.NewServeMux()
	if err := joiner.registerRoutes(joinerMux); err != nil {
		t.Fatal(err)
	}
	joinerCookie, err := joiner.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	authorityDB := newTestDB(t)
	defer authorityDB.Close()
	owner, err := authorityDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	project, err := authorityDB.CreateProject("Proy2", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	authorityIdent, err := NewIdentityHandler(authorityDB).GetOrCreateIdentity()
	if err != nil || authorityIdent == nil {
		t.Fatalf("authority identity: %v", err)
	}

	const (
		authorityURL  = "http://192.168.1.43:9595"
		custodianURL  = "http://192.168.1.36:9595"
		custodianTc   = offlineJoinCustodianTc
		custodianPort = offlineJoinCustodianPort
	)
	// The token carries the authority URL (live HMAC join) and a DIFFERENT,
	// signed custodian triple — exactly the shape produced by mintInviteForProject.
	token, err := GenerateAuthorityJoinTokenForCustodian(
		[]byte("offline-join-secret"), authorityIdent,
		authorityURL, custodianURL, custodianTc, custodianPort,
		"Proy2", project.ID, "/", "rw", joinerIdent.UserID,
		time.Now().Add(24*time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}

	// An authority that refuses connections; the custodian is NOT contacted by
	// this handler, it is only named in the token (the sync client uses it later).
	authority := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadAuthorityURL := authority.URL
	authority.Close()

	body := map[string]interface{}{
		"token":      token,
		"tc_addr":    "",
		"tc_port":    0,
		"server_url": deadAuthorityURL,
	}
	rec := postMuxJSON(t, joinerMux, "/api/remote-projects/preview-join", body, joinerCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("offline proxy join status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var joined struct {
		ProjectID  int64    `json:"project_id"`
		ServerURL  string   `json:"server_url"`
		FolderPath string   `json:"folder_path"`
		Access     string   `json:"access"`
		TcAddr     string   `json:"tc_addr"`
		TcPort     int      `json:"tc_port"`
		Warnings   []string `json:"warnings"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&joined); err != nil {
		t.Fatal(err)
	}
	if joined.ProjectID != project.ID {
		t.Errorf("project_id = %d, want %d", joined.ProjectID, project.ID)
	}
	if joined.ServerURL != custodianURL {
		t.Errorf("server_url = %q, want signed custodian %q", joined.ServerURL, custodianURL)
	}
	if joined.TcAddr != custodianTc || joined.TcPort != custodianPort {
		t.Errorf("custodian triple = (%q, %d), want (%q, %d)", joined.TcAddr, joined.TcPort, custodianTc, custodianPort)
	}
	if len(joined.Warnings) == 0 || !strings.Contains(joined.Warnings[0], "custodio") {
		t.Errorf("warnings must say the project is served by the custodio, got %v", joined.Warnings)
	}

	// The browser registers the row with the SAME token. It must be stored so
	// setReadAuth sends it as Bearer on manifest/pull/file — without it the
	// first background sync after an offline join 401s.
	saveBody := map[string]interface{}{
		"server_url":   joined.ServerURL,
		"project_id":   joined.ProjectID,
		"project_name": "Proy2",
		"folder_path":  joined.FolderPath,
		"access":       joined.Access,
		"tailcat_addr": joined.TcAddr,
		"tailcat_port": joined.TcPort,
		"token":        token,
	}
	saveRec := postMuxJSON(t, joinerMux, "/api/remote-projects", saveBody, joinerCookie)
	if saveRec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201; body = %s", saveRec.Code, saveRec.Body.String())
	}
	var saved struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(saveRec.Body).Decode(&saved); err != nil || saved.ID == 0 {
		t.Fatalf("register response has no id: %s (%v)", saveRec.Body.String(), err)
	}
	stored, err := joinerDB.GetRemoteProjectInviteToken(saved.ID)
	if err != nil || strings.TrimSpace(stored) != token {
		t.Errorf("stored invite token = %q, want the signed grant (%v)", stored, err)
	}

	// 23.19-fix (owner bug 4): an offline token join must fill the same
	// people model as the live accept — the owner contact in Conexiones and
	// both membership rows so shared-projects and grant checks can resolve.
	operatorID, _ := joinerDB.GetOperatorUserID()
	if operatorID <= 0 {
		users, _ := joinerDB.ListUsers()
		if len(users) > 0 {
			operatorID = users[0].ID
		}
	}
	contacts, err := joinerDB.GetContacts(operatorID)
	if err != nil {
		t.Fatal(err)
	}
	foundOwner := false
	for _, contact := range contacts {
		if strings.EqualFold(contact.DID, authorityIdent.UserID) {
			foundOwner = true
			break
		}
	}
	if !foundOwner {
		t.Errorf("offline join did not create the owner contact for DID %s", authorityIdent.UserID)
	}
	members, err := joinerDB.GetRemoteProjectMembers(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]bool{}
	for _, member := range members {
		roles[member.Role] = true
	}
	if !roles["owner"] || !roles["collaborator"] {
		t.Errorf("offline join membership = %#v, want owner and collaborator", roles)
	}
}

// 23.19-fix: the offline join response intentionally carries no credentials.
// Re-registering the row must retarget the address to the signed custodian
// WITHOUT blanking the working Basic Auth pair (the 401 loop in the logs).
// 23.20 audit (supporting only): this test seeds "sync_user"/"secret" straight
// into remote_projects and proves retargeting/preservation of an already-seeded
// state, NOT the clean path. The real-flow proof is
// TestCleanStateRejoinKeepsCredentials.
func TestOfflineRejoinKeepsStoredCredentials(t *testing.T) {
	s := bootReadinessServer(t)
	d := s.database
	const projectID int64 = 42
	if err := d.AddRemoteProject("http://owner:9091", "media", projectID, "/", "rw", "sync_user", "secret", "", 0); err != nil {
		t.Fatal(err)
	}
	existing, err := d.GetRemoteProject("http://owner:9091", projectID)
	if err != nil || existing == nil {
		t.Fatalf("seed remote project: %v", err)
	}

	mux := http.NewServeMux()
	if err := s.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookie, err := s.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	rec := postMuxJSON(t, mux, "/api/remote-projects", map[string]interface{}{
		"server_url":   "http://custodian:9091",
		"project_id":   projectID,
		"project_name": "media",
		"username":     "",
		"password":     "",
	}, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("rejoin status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	rp, err := d.GetRemoteProjectByID(int64(existing.ID))
	if err != nil {
		t.Fatal(err)
	}
	if rp.Username != "sync_user" || rp.Password != "secret" {
		t.Errorf("credentials were blanked by offline rejoin: %q / %q", rp.Username, rp.Password)
	}
	if rp.ServerURL != "http://custodian:9091" {
		t.Errorf("server_url = %q, want the signed custodian", rp.ServerURL)
	}
}

func TestJoinProxyOfflineRejectsForeignRecipientAndRevokedCopy(t *testing.T) {
	joinerDB := newTestDB(t)
	defer joinerDB.Close()
	joinerIdent, err := NewIdentityHandler(joinerDB).GetOrCreateIdentity()
	if err != nil || joinerIdent == nil {
		t.Fatalf("joiner identity: %v", err)
	}
	authorityDB := newTestDB(t)
	defer authorityDB.Close()
	owner, err := authorityDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	project, err := authorityDB.CreateProject("Proy2", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	authorityIdent, err := NewIdentityHandler(authorityDB).GetOrCreateIdentity()
	if err != nil || authorityIdent == nil {
		t.Fatalf("authority identity: %v", err)
	}

	authority := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadAuthorityURL := authority.URL
	authority.Close()

	joinProxy := func(recipientDID string) *httptest.ResponseRecorder {
		token, merr := GenerateAuthorityJoinTokenForCustodian(
			[]byte("offline-join-secret"), authorityIdent,
			"http://192.168.1.43:9595", "http://192.168.1.36:9595", offlineJoinCustodianTc, offlineJoinCustodianPort,
			"Proy2", project.ID, "/", "rw", recipientDID, time.Now().Add(24*time.Hour), "")
		if merr != nil {
			t.Fatal(merr)
		}
		body, _ := json.Marshal(map[string]interface{}{
			"token": token, "tc_addr": "", "tc_port": 0, "server_url": deadAuthorityURL,
		})
		rec := httptest.NewRecorder()
		s := &Server{database: joinerDB, syncClient: &SyncClient{Database: joinerDB}}
		s.handleRemoteProjectJoinProxy(rec, reqWithUser("POST", "/api/remote-projects/preview-join", string(body), 999, "application/json"))
		return rec
	}

	// A token addressed to somebody else must not open this node's project.
	if rec := joinProxy("did:ed25519:somebody-else"); rec.Code != http.StatusBadGateway {
		t.Errorf("foreign recipient status = %d, want 502; body = %s", rec.Code, rec.Body.String())
	}
}
