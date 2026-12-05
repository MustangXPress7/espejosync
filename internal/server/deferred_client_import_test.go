package server

// Phase 23.18 plan 02, task 2 gate: a contact_request parked in the custodian
// is fetched through the existing /api/sync/inbox, imported by the client-side
// helper into the collaborator's single parking queue, and served by the
// collaborator's own pending panel through the same endpoint. No new endpoint
// and no second pull loop are introduced (INV-05/06/18).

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

func TestDeferredContactRequestServedThroughExistingInboxFetch(t *testing.T) {
	// 1. Custodian parks an authority-signed contact_request after boot, so the
	// worker's immediate tick has already run and the row stays parked.
	custodian := newTestServerWithWiring(t)
	custMux := http.NewServeMux()
	if err := custodian.registerRoutes(custMux); err != nil {
		t.Fatal(err)
	}
	custCookie, err := custodian.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	const signedToken = "did-signed-contact-request-token-23.18-02"
	payload, _ := json.Marshal(map[string]interface{}{
		"token":      signedToken,
		"did":        "did:ed25519:recipient",
		"from_did":   "did:ed25519:authority",
		"expires_at": time.Now().Add(24 * time.Hour).Format(time.RFC3339),
	})
	if _, err := custodian.database.EnqueueInbox(0, "did:ed25519:recipient", "contact_request", string(payload),
		time.Now().Add(24*time.Hour).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}

	// 2. The existing inbox fetch endpoint, behind the real mux + gate cookie.
	fetch := httptest.NewRequest(http.MethodGet, "/api/sync/inbox?all=1", nil)
	fetch.AddCookie(&http.Cookie{Name: gateCookieName, Value: custCookie})
	fetched := httptest.NewRecorder()
	custMux.ServeHTTP(fetched, fetch)
	if fetched.Code != http.StatusOK {
		t.Fatalf("custodian inbox fetch = %d, want 200 (body: %s)", fetched.Code, fetched.Body.String())
	}
	var entries []db.InboxEntry
	if err := json.NewDecoder(fetched.Body).Decode(&entries); err != nil {
		t.Fatalf("decode custodian inbox: %v", err)
	}
	found := false
	for _, e := range entries {
		if e.Kind == "contact_request" && strings.Contains(e.Payload, signedToken) {
			found = true
		}
	}
	if !found {
		t.Fatalf("custodian inbox did not serve the parked contact_request: %+v", entries)
	}

	// 3. The collaborator imports the fetched rows through the client helper.
	collab := newTestServerWithWiring(t)
	client := &SyncClient{Database: collab.database}
	if n := client.ImportDeferredInboxEntries(entries); n < 1 {
		t.Fatalf("ImportDeferredInboxEntries imported %d rows, want >= 1", n)
	}
	// Idempotent: a repeat of the same fetched batch must not duplicate the row.
	if n := client.ImportDeferredInboxEntries(entries); n != 0 {
		t.Fatalf("repeat import added %d rows, want 0", n)
	}

	// 4. The collaborator's own pending panel serves it through the SAME
	// endpoint, with its own real mux + cookie, and the single renderer shape.
	collMux := http.NewServeMux()
	if err := collab.registerRoutes(collMux); err != nil {
		t.Fatal(err)
	}
	collCookie, err := collab.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	panel := httptest.NewRequest(http.MethodGet, "/api/sync/inbox?all=1", nil)
	panel.AddCookie(&http.Cookie{Name: gateCookieName, Value: collCookie})
	panelRec := httptest.NewRecorder()
	collMux.ServeHTTP(panelRec, panel)
	if panelRec.Code != http.StatusOK {
		t.Fatalf("collaborator pending panel = %d, want 200 (body: %s)", panelRec.Code, panelRec.Body.String())
	}
	var local []db.InboxEntry
	if err := json.NewDecoder(panelRec.Body).Decode(&local); err != nil {
		t.Fatalf("decode collaborator inbox: %v", err)
	}
	served := 0
	for _, e := range local {
		if e.Kind == "contact_request" && strings.Contains(e.Payload, signedToken) {
			served++
		}
	}
	if served != 1 {
		t.Fatalf("collaborator pending panel served %d contact_request rows, want 1: %+v", served, local)
	}
}

// TestDeferredContactRequestServedInPullResponse pins the production wiring:
// the existing /api/sync/pull serves parked deferred rows for this project and
// for this DID, so the client importer runs inside the one pull loop. No new
// endpoint, no second poll and no custodian-side approval (T-23.18-04).
func TestDeferredContactRequestServedInPullResponse(t *testing.T) {
	// WR-05: use the production route table and the real Basic Auth middleware.
	// A handler-direct rig with an injected request context cannot catch a
	// 404/401 regression.
	srv := newTestServerWithWiring(t)
	d := srv.database

	owner, err := d.CreateUser("owner_pull", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("pullproject", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Usernames must satisfy ^[a-zA-Z0-9_-]{1,32}$, so the DID is kept in its
	// underscore form (the same convention as parking_custodian_test.go).
	const recipientDID = "did_ed25519_recipient_pull"
	// The authenticated username is the recipient DID: sync.go scopes global
	// deferred rows with GetUsername(r), just like the production collaborator.
	collab, err := d.CreateUser(recipientDID, "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	const signedToken = "pull-served-contact-token"
	payload, _ := json.Marshal(map[string]interface{}{
		"token": signedToken,
		"did":   recipientDID,
	})
	expires := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
	if _, err := d.EnqueueInbox(proj.ID, recipientDID, "contact_request", string(payload), expires); err != nil {
		t.Fatal(err)
	}
	if _, err := d.EnqueueInbox(0, recipientDID, "contact_request", string(payload), expires); err != nil {
		t.Fatal(err)
	}
	// A row for another DID must not leak through this collaborator's pull.
	otherPayload, _ := json.Marshal(map[string]interface{}{"token": "other", "did": "did_ed25519_other_pull"})
	if _, err := d.EnqueueInbox(0, "did_ed25519_other_pull", "contact_request", string(otherPayload), expires); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]interface{}{"project_id": proj.ID})
	req := httptest.NewRequest(http.MethodPost, "/api/sync/pull", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(recipientDID, "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull status = %d (body: %s)", rec.Code, rec.Body.String())
	}
	var out struct {
		DeferredInbox []db.InboxEntry `json:"deferred_inbox"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode pull: %v", err)
	}
	served := 0
	for _, e := range out.DeferredInbox {
		if !IsDeferredInboxKind(e.Kind) || !strings.Contains(e.Payload, signedToken) {
			t.Errorf("unexpected deferred row in pull: %+v", e)
		}
		served++
	}
	if served != 2 {
		t.Fatalf("pull served %d deferred rows, want 2 (project + DID-addressed global)", served)
	}
}

// TestDeferredClientImportRecipientFromAddressedDID pins WR-01: the shared
// writer leaves the legacy literal "owner" in dest_did, so deriving the
// recipient from dest_did misattributes a signed row. The real addressee is
// the origin_did (then the payload did, then member_did).
func TestDeferredClientImportRecipientFromAddressedDID(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	const recipient = "did:ed25519:recipient-import"
	if err := d.SetSetting("identity_user_id", recipient); err != nil {
		t.Fatal(err)
	}
	client := &SyncClient{Database: d}
	// The payload did is deliberately different: origin_did wins.
	payload := `{"token":"invite-token-addressed","did":"did:ed25519:payload-loser"}`
	entries := []db.InboxEntry{{
		ID:       101,
		Kind:     "project_invite",
		OriginDID: recipient,
		DestDID:   "owner",
		Payload:   payload,
		ExpiresAt: time.Now().Add(24 * time.Hour).Format(time.RFC3339),
	}}
	if n := client.ImportDeferredInboxEntries(entries); n != 1 {
		t.Fatalf("ImportDeferredInboxEntries imported %d rows, want 1", n)
	}
	queued, err := d.GetQueuedInbox(200)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range queued {
		if e.Kind != "project_invite" || !strings.Contains(e.Payload, "invite-token-addressed") {
			continue
		}
		found = true
		if !strings.EqualFold(e.MemberDID, recipient) {
			t.Fatalf("imported recipient = %q, want %q (never the legacy owner literal)", e.MemberDID, recipient)
		}
	}
	if !found {
		t.Fatal("signed invitation was not imported into the pending queue")
	}
	// Idempotent for the very same custodian row.
	if n := client.ImportDeferredInboxEntries(entries); n != 0 {
		t.Fatalf("repeat import added %d rows, want 0", n)
	}
}

// TestDeferredClientImportSkipsForeignDID pins WR-01's negative half: a row
// signed for another DID is neither enqueued nor marked imported, so a later
// pull from that other recipient can still take it.
func TestDeferredClientImportSkipsForeignDID(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	const local = "did:ed25519:local-recipient"
	const foreign = "did:ed25519:foreign-recipient"
	if err := d.SetSetting("identity_user_id", local); err != nil {
		t.Fatal(err)
	}
	client := &SyncClient{Database: d}
	entries := []db.InboxEntry{{
		ID:       202,
		Kind:     "contact_request",
		OriginDID: foreign,
		DestDID:   "owner",
		Payload:   `{"token":"foreign-signed-token","did":"did:ed25519:foreign-recipient"}`,
		ExpiresAt: time.Now().Add(24 * time.Hour).Format(time.RFC3339),
	}}
	if n := client.ImportDeferredInboxEntries(entries); n != 0 {
		t.Fatalf("foreign DID row was imported (%d rows), want 0", n)
	}
	queued, err := d.GetQueuedInbox(200)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range queued {
		if strings.Contains(e.Payload, "foreign-signed-token") {
			t.Fatalf("foreign DID row leaked into the local pending queue: %+v", e)
		}
	}
	// No marker was written for the skipped row: when this node later becomes
	// the addressee, the same row must import successfully.
	if err := d.SetSetting("identity_user_id", foreign); err != nil {
		t.Fatal(err)
	}
	if n := client.ImportDeferredInboxEntries(entries); n != 1 {
		t.Fatalf("addressed row was swallowed by a marker from the skipped import: imported %d, want 1", n)
	}
}

// TestDeferredRevokeTwoNoticesBothImported pins WR-02: two hosted_copy_revoked
// rows for the same project carry an identical token-less payload, so a
// payload-hash-only dedupe key swallows the second notice.
func TestDeferredRevokeTwoNoticesBothImported(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	const recipient = "did:ed25519:recipient-revoke"
	if err := d.SetSetting("identity_user_id", recipient); err != nil {
		t.Fatal(err)
	}
	client := &SyncClient{Database: d}
	payload := `{"project_id":7,"owner_did":"did:ed25519:owner","reason":"revoked"}`
	expires := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
	entries := []db.InboxEntry{
		{ID: 301, Kind: "hosted_copy_revoked", OriginDID: recipient, DestDID: "owner", Payload: payload, ExpiresAt: expires},
		{ID: 302, Kind: "hosted_copy_revoked", OriginDID: recipient, DestDID: "owner", Payload: payload, ExpiresAt: expires},
	}
	if n := client.ImportDeferredInboxEntries(entries); n != 2 {
		t.Fatalf("imported %d revoke notices, want 2 (one per custodian row)", n)
	}
	queued, err := d.GetQueuedInbox(200)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range queued {
		if e.Kind == "hosted_copy_revoked" && strings.Contains(e.Payload, `"project_id":7`) {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("pending panel holds %d revoke notices, want 2", count)
	}
}

// TestDeferredContactRequestDIDRecipientNoProject closes WR-06: a recipient
// with only a DID and no project row reaches its parked contact_request
// through the existing /api/sync/inbox read path under existing Basic Auth,
// and a different caller does not see that signed row. The gate-cookie owner
// path stays covered by TestDeferredContactRequestServedThroughExistingInboxFetch.
func TestDeferredContactRequestDIDRecipientNoProject(t *testing.T) {
	srv := newTestServerWithWiring(t)
	d := srv.database

	// DID-form usernames use the underscore convention accepted by CreateUser.
	const recipientDID = "did_ed25519_recipient_noproj"
	const otherDID = "did_ed25519_other_noproj"
	recipient, err := d.CreateUser(recipientDID, "pass123", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateUser(otherDID, "pass123", "user", 0); err != nil {
		t.Fatal(err)
	}
	// No project and no membership is seeded for either caller.
	if owned, err := d.ListProjects(recipient.ID); err != nil || len(owned) != 0 {
		t.Fatalf("recipient owns %d projects (err=%v), want 0", len(owned), err)
	}
	if joined, err := d.GetUserProjects(recipient.ID); err != nil || len(joined) != 0 {
		t.Fatalf("recipient has %d project memberships (err=%v), want 0", len(joined), err)
	}

	const signedToken = "did-only-contact-token"
	payload, _ := json.Marshal(map[string]interface{}{
		"token":    signedToken,
		"did":      recipientDID,
		"from_did": "did:ed25519:authority",
	})
	expires := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
	if _, err := d.EnqueueInboxReceived(0, recipientDID, "contact_request", string(payload), expires); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	fetch := func(user, password string) []db.InboxEntry {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/sync/inbox?all=1", nil)
		req.SetBasicAuth(user, password)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("inbox fetch for %s = %d, want 200 (body: %s)", user, rec.Code, rec.Body.String())
		}
		var entries []db.InboxEntry
		if err := json.NewDecoder(rec.Body).Decode(&entries); err != nil {
			t.Fatalf("decode inbox for %s: %v", user, err)
		}
		return entries
	}

	entries := fetch(recipientDID, "pass123")
	hits := 0
	for _, e := range entries {
		if e.Kind == "contact_request" && strings.Contains(e.Payload, signedToken) {
			hits++
		}
	}
	if hits != 1 {
		t.Fatalf("DID recipient received %d parked contact requests, want 1: %+v", hits, entries)
	}

	// A different Basic Auth caller must not receive the signed row.
	foreign := fetch(otherDID, "pass123")
	for _, e := range foreign {
		if strings.Contains(e.Payload, signedToken) {
			t.Fatalf("foreign Basic Auth caller received another DID's row: %+v", e)
		}
	}
}
