package server

// Regression for the members-modal invitations gap: the current share-link
// flow (join-token) must persist invitations so the owner's Gestión de
// Miembros lists them (Pendiente/Vencida/Usada), and accepting must flip the
// row to used. Legacy targeted invites must keep working untouched.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestCreateInvitePersisted_ListedAndMarkedUsed(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("invitepersist", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	inviteHandler := &ProjectInviteHandler{
		Database:   d,
		JoinSecret: []byte("secret"),
		ServerURL:  "http://192.0.2.7:8090",
	}

	// 1. Owner generates a share-link invitation.
	body := `{"project_id":` + strconv.FormatInt(proj.ID, 10) + `,"folder_path":"/","access":"rw","expires_days":7}`
	req := reqWithUser("POST", "/api/projects/invites", body, owner.ID, "application/json")
	rec := httptest.NewRecorder()
	inviteHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invite: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.Token == "" {
		t.Fatal("create invite returned empty token")
	}

	// 2. The members modal's data source must contain the persisted invite,
	// with its share-link server URL and unused.
	list, err := d.ListProjectInvites(proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 stored invite, got %d", len(list))
	}
	inv := list[0]
	if inv.Token != created.Token {
		t.Errorf("stored token does not match returned token")
	}
	if inv.ServerURL != "http://192.0.2.7:8090" {
		t.Errorf("expected server_url persisted, got %q", inv.ServerURL)
	}
	if inv.Used {
		t.Error("fresh invite must not be marked used")
	}
	if inv.FolderPath != "/" || inv.Access != "rw" {
		t.Errorf("unexpected folder/access: %q %q", inv.FolderPath, inv.Access)
	}

	// 3. Accepting the token marks the row as used.
	accept := &ProjectJoinAcceptHandler{Database: d, JoinSecret: []byte("secret")}
	acceptBody, _ := json.Marshal(map[string]string{"token": created.Token})
	acceptReq := httptest.NewRequest("POST", "/api/project/join/accept", bytes.NewReader(acceptBody))
	acceptReq.Header.Set("Content-Type", "application/json")
	acceptRec := httptest.NewRecorder()
	accept.ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("join/accept: expected 200, got %d: %s", acceptRec.Code, acceptRec.Body.String())
	}

	list2, err := d.ListProjectInvites(proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list2) != 1 {
		t.Fatalf("expected 1 invite row after accept, got %d", len(list2))
	}
	if !list2[0].Used {
		t.Error("invite must be marked used after the token is accepted")
	}

	// 4. Legacy targeted invites keep working: their row has NO server_url
	// and must not be broken by the new column.
	if _, err := d.CreateProjectInvite(proj.ID, owner.ID, nil, "/footage", "ro", time.Now().AddDate(0, 0, 3)); err != nil {
		t.Fatal(err)
	}
	all, err := d.ListAllProjectInvites()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 2 {
		t.Fatalf("expected share-link + legacy invites, got %d", len(all))
	}
	for _, pi := range all {
		if pi.Token == created.Token && pi.ServerURL == "" {
			t.Error("share-link invite lost its server_url")
		}
		if pi.FolderPath == "/footage" && pi.ServerURL != "" {
			t.Error("legacy invite unexpectedly gained a server_url")
		}
	}
}

// D-30/B2: the legacy targeted-invite accept handler and its route were
// retired. The self-accept guard now lives in the route's absence: an owner
// can no longer self-accept through /api/invites/accept, and the share-link
// token flow remains the only join path. The ghost-row regression is asserted
// through the real mux and gate cookie (never a deleted handler directly).
func TestAcceptInviteRejectsSelfAccept(t *testing.T) {
	srv, mux, cookie, opID := admissionTestServer(t)
	d := srv.database

	proj, err := d.CreateProject("selfaccept", "", "", opID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddShareInvite("tok-self", proj.ID, opID, "/", "rw", time.Now().AddDate(0, 0, 7), "http://192.0.2.7:8090"); err != nil {
		t.Fatal(err)
	}
	list, err := d.ListProjectInvites(proj.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 stored invite, got %v, err=%v", len(list), err)
	}

	membersBefore, err := d.GetProjectMembers(proj.ID, opID)
	if err != nil {
		t.Fatal(err)
	}
	remotesBefore, err := d.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}

	body := `{"invite_id":` + strconv.FormatInt(list[0].ID, 10) + `}`
	req := httptest.NewRequest("POST", "/api/invites/accept", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("legacy self-accept route must be gone: expected 404, got %d: %s", rec.Code, rec.Body.String())
	}

	members, err := d.GetProjectMembers(proj.ID, opID)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != len(membersBefore) {
		t.Errorf("self-accept changed member rows %d -> %d, want unchanged", len(membersBefore), len(members))
	}
	remotes, err := d.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(remotes) != len(remotesBefore) {
		t.Errorf("self-accept changed remote rows %d -> %d, want unchanged", len(remotesBefore), len(remotes))
	}
}