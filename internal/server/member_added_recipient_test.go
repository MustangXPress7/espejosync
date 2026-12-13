package server

// Bug 5 (UAT 2026-12-13): the collaborator's queue showed
// "Hispania Tests · Se ha unido un miembro" — the member_added notice about
// ITSELF. PRODUCT.md (deferred delivery 5) directs member_added to the
// project OWNER, never to the member who joined. Three fences enforce that:
// the sync pull serve path hands member_added only to the project owner, the
// Basic Auth inbox list never serves it to the subject DID, and the client
// importer never folds it into the subject node's parking queue.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

const memberAddedSubjectDID = "did:ed25519:member-added-subject"

func pullDeferredKinds(t *testing.T, mux *http.ServeMux, projectID int64, username string) []db.InboxEntry {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{"project_id": projectID})
	req := httptest.NewRequest(http.MethodPost, "/api/sync/pull", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(username, "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull as %q = %d, want 200 (body: %s)", username, rec.Code, rec.Body.String())
	}
	var out struct {
		DeferredInbox []db.InboxEntry `json:"deferred_inbox"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode pull as %q: %v", username, err)
	}
	return out.DeferredInbox
}

func TestMemberAddedServedOnlyToProjectOwner(t *testing.T) {
	srv := newTestServerWithWiring(t)
	d := srv.database
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	owner, err := d.CreateUser("member_added_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("member-added-recipient", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("member_added_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, owner.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	enqueueMemberAdded(d, proj.ID, memberAddedSubjectDID, "Subject")

	// The collaborator (here: the joined subject's own pull) must never see
	// the notice about itself.
	for _, e := range pullDeferredKinds(t, mux, proj.ID, "member_added_collab") {
		if e.Kind == "member_added" {
			t.Fatalf("collaborator pull was served member_added (subject %q): %+v", memberAddedSubjectDID, e)
		}
	}

	// The project owner still receives it through the same pull.
	served := false
	for _, e := range pullDeferredKinds(t, mux, proj.ID, "member_added_owner") {
		if e.Kind == "member_added" {
			served = true
		}
	}
	if !served {
		t.Fatalf("owner pull did not serve the member_added notice owed to the project owner")
	}
}

func TestImportDeferredSkipsMemberAdded(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	// The importing node IS the subject of the notice (its own DID): the
	// pre-fix recipient derivation (origin_did first) resolved to itself and
	// imported the row into its own queue.
	if err := d.SetSetting("identity_user_id", memberAddedSubjectDID); err != nil {
		t.Fatal(err)
	}
	client := &SyncClient{Database: d}
	payload := `{"project_id":7,"member_did":"` + memberAddedSubjectDID + `","member_name":"Subject"}`
	entries := []db.InboxEntry{{
		ID:        909,
		ProjectID: 7,
		Kind:      "member_added",
		OriginDID: memberAddedSubjectDID,
		DestDID:   "owner",
		Payload:   payload,
		ExpiresAt: time.Now().Add(24 * time.Hour).Format(time.RFC3339),
	}}
	if n := client.ImportDeferredInboxEntries(entries); n != 0 {
		t.Fatalf("ImportDeferredInboxEntries imported %d member_added rows into the subject node, want 0", n)
	}
	queued, err := d.GetQueuedInbox(50)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range queued {
		if e.Kind == "member_added" {
			t.Fatalf("subject node parking queue holds member_added after import: %+v", e)
		}
	}
}

func TestInboxListForDIDNeverServesMemberAddedToSubject(t *testing.T) {
	srv := newTestServerWithWiring(t)
	d := srv.database
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	owner, err := d.CreateUser("inbox_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("member-added-inbox", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Stored under the underscore sync-principal spelling, the form a Basic
	// Auth username can actually carry.
	subjectUnderscore := "did_ed25519_subject_inbox"
	if _, err := d.CreateUser(subjectUnderscore, "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	enqueueMemberAdded(d, proj.ID, subjectUnderscore, "Subject")

	req := httptest.NewRequest(http.MethodGet, "/api/sync/inbox", nil)
	req.SetBasicAuth(subjectUnderscore, "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/sync/inbox as subject = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var entries []db.InboxEntry
	if err := json.NewDecoder(rec.Body).Decode(&entries); err != nil {
		t.Fatalf("decode inbox list: %v", err)
	}
	for _, e := range entries {
		if e.Kind == "member_added" {
			t.Fatalf("inbox list served member_added to its subject %q: %+v", subjectUnderscore, e)
		}
	}
	if !strings.Contains(rec.Body.String(), "[]") && len(entries) != 0 {
		t.Fatalf("unexpected entries served to subject: %+v", entries)
	}
}
