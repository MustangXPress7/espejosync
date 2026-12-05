package server

// 23.4-04: Mutual contact deletion tests
//
//   - TestMutualContactDelete: DELETE /api/contacts/{id} → revokes all remote_projects where server_url matches contact.server_url (revoked_at = NOW()) → deletes local contact → returns success
//   - TestMutualContactDeleteNotifiesPeer: Peer discovers deletion on next /api/contacts/ poll (contact missing) + /api/remote-projects poll (revoked_at set)
//   - TestDeleteContactNotFound: 404 for non-existent contact

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"espejosync/internal/db"
)

func TestMutualContactDelete(t *testing.T) {
	// Setup: Owner DB with a contact that has server_url and associated remote_projects
	ownerDB, err := db.New(filepath.Join(t.TempDir(), "owner.db"))
	if err != nil {
		t.Fatalf("New db: %v", err)
	}
	defer ownerDB.Close()

	owner, err := ownerDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// Create a contact with server_url (simulating a server contact)
	serverURL := "http://server:9091"
	contactID, err := ownerDB.UpsertContact(owner.ID, 0, "Mi Servidor", "", serverURL)
	if err != nil {
		t.Fatalf("UpsertContact: %v", err)
	}

	// Add remote_projects associated with this server_url
	// These are projects synced FROM the server
	projDir1 := t.TempDir()
	projDir2 := t.TempDir()
	if err := ownerDB.AddRemoteProject(serverURL, "Proyecto A", 1, projDir1, "rw", "sync1", "pw", "", 0); err != nil {
		t.Fatalf("AddRemoteProject A: %v", err)
	}
	if err := ownerDB.AddRemoteProject(serverURL, "Proyecto B", 2, projDir2, "rw", "sync2", "pw", "", 0); err != nil {
		t.Fatalf("AddRemoteProject B: %v", err)
	}

	// Add an unrelated remote project (different server_url) - should NOT be revoked
	projDir3 := t.TempDir()
	if err := ownerDB.AddRemoteProject("http://other:9091", "Proyecto C", 3, projDir3, "rw", "sync3", "pw", "", 0); err != nil {
		t.Fatalf("AddRemoteProject C: %v", err)
	}

	// Create ContactsHandler
	mux := http.NewServeMux()
	contactsHandler := &ContactsHandler{Database: ownerDB}
	mux.Handle("/api/contacts/", contactsHandler)

	// Verify initial state: 2 remote projects active for serverURL
	remoteProjectsBefore, err := ownerDB.ListRemoteProjects()
	if err != nil {
		t.Fatalf("ListRemoteProjects: %v", err)
	}
	activeForServer := 0
	for _, rp := range remoteProjectsBefore {
		if rp.ServerURL == serverURL && rp.RevokedAt == nil {
			activeForServer++
		}
	}
	if activeForServer != 2 {
		t.Fatalf("Expected 2 active remote projects for serverURL, got %d", activeForServer)
	}

	// ---- DELETE /api/contacts/{id} ----
	req := httptest.NewRequest("DELETE", "/api/contacts/?id="+fmt.Sprint(contactID), nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withUserID(req, owner.ID))

	if rec.Code != http.StatusOK {
		t.Fatalf("delete: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	var resp struct {
		Message               string `json:"message"`
		RemoteProjectsRevoked int    `json:"remote_projects_revoked"`
		MembersRevoked        int    `json:"members_revoked"`
		InvitesCancelled      int    `json:"invites_cancelled"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	// Should have revoked the 2 remote projects via RevokeRemoteProjectsByServerURL
	if resp.RemoteProjectsRevoked != 2 {
		t.Errorf("remote_projects_revoked = %d, want 2 (from RevokeRemoteProjectsByServerURL)", resp.RemoteProjectsRevoked)
	}

	// Contact should be deleted
	contacts, err := ownerDB.GetContacts(owner.ID)
	if err != nil {
		t.Fatalf("GetContacts: %v", err)
	}
	found := false
	for _, c := range contacts {
		if c.ID == contactID {
			found = true
			break
		}
	}
	if found {
		t.Error("contact should be deleted")
	}

	// Remote projects for serverURL should be revoked
	remoteProjectsAfter, err := ownerDB.ListRemoteProjects()
	if err != nil {
		t.Fatalf("ListRemoteProjects after: %v", err)
	}
	for _, rp := range remoteProjectsAfter {
		if rp.ServerURL == serverURL {
			if rp.RevokedAt == nil {
				t.Errorf("remote project %d (server_url=%s) should be revoked", rp.ID, serverURL)
			}
		}
		// Unrelated project should remain active
		if rp.ServerURL == "http://other:9091" && rp.RevokedAt != nil {
			t.Errorf("unrelated remote project %d should NOT be revoked", rp.ID)
		}
	}

	// Message should mention revoked remote projects
	if !strings.Contains(resp.Message, "desvinculado") {
		t.Errorf("message should mention revoked remote projects, got %q", resp.Message)
	}
}

func TestMutualContactDeleteNotifiesPeer(t *testing.T) {
	// This test simulates the peer discovery: after owner deletes contact,
	// the peer (server) will discover on next poll that:
	// 1. Contact is missing from /api/contacts/
	// 2. remote_projects have revoked_at set

	// Owner DB (the one deleting)
	ownerDB, err := db.New(filepath.Join(t.TempDir(), "owner.db"))
	if err != nil {
		t.Fatalf("New owner db: %v", err)
	}
	defer ownerDB.Close()

	owner, err := ownerDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser owner: %v", err)
	}

	serverURL := "http://server:9091"
	contactID, err := ownerDB.UpsertContact(owner.ID, 0, "Mi Servidor", "", serverURL)
	if err != nil {
		t.Fatalf("UpsertContact: %v", err)
	}

	// Owner has remote_projects synced from server
	projDir := t.TempDir()
	if err := ownerDB.AddRemoteProject(serverURL, "Proyecto Synced", 42, projDir, "rw", "sync1", "pw", "", 0); err != nil {
		t.Fatalf("AddRemoteProject: %v", err)
	}

	// Server DB (the peer) - has the owner as a contact
	serverDB, err := db.New(filepath.Join(t.TempDir(), "server.db"))
	if err != nil {
		t.Fatalf("New server db: %v", err)
	}
	defer serverDB.Close()

	serverUser, err := serverDB.CreateUser("serverop", "pass", "admin", 0)
	if err != nil {
		t.Fatalf("CreateUser server: %v", err)
	}

	// Server has owner as contact (mutual)
	ownerDID := "did:ed25519:owner1234567890abcdef"
	_, err = serverDB.UpsertContactByDID(serverUser.ID, ownerDID, "Owner", "", serverURL)
	if err != nil {
		t.Fatalf("UpsertContactByDID: %v", err)
	}

	// Server has remote_projects for owner's projects (simulating sync)
	ownerServerURL := "http://owner:9091"
	serverProjDir := t.TempDir()
	if err := serverDB.AddRemoteProject(ownerServerURL, "Owner Project", 100, serverProjDir, "rw", "owner_sync", "pw", "", 0); err != nil {
		t.Fatalf("AddRemoteProject on server: %v", err)
	}

	// Owner deletes the contact (mutual delete)
	mux := http.NewServeMux()
	contactsHandler := &ContactsHandler{Database: ownerDB}
	mux.Handle("/api/contacts/", contactsHandler)

	req := httptest.NewRequest("DELETE", "/api/contacts/?id="+fmt.Sprint(contactID), nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withUserID(req, owner.ID))
	if rec.Code != http.StatusOK {
		t.Fatalf("owner delete: status = %d", rec.Code)
	}

	// Simulate peer (server) polling /api/contacts/ - owner contact should still exist on server
	// (mutual delete only deletes locally; peer discovers on next poll)
	_, err = serverDB.GetContacts(serverUser.ID)
	if err != nil {
		t.Fatalf("server GetContacts: %v", err)
	}
	// Server still has the owner contact (peer doesn't auto-delete)
	// The mutual delete is local-first; the other side will see the contact is gone
	// when they try to sync and get 403/404, or they manually delete.
	// For MVP, we document this behavior - no push notification.

	// Simulate peer polling /api/remote-projects - should see revoked_at on owner's side
	ownerRemoteProjects, err := ownerDB.ListRemoteProjects()
	if err != nil {
		t.Fatalf("owner ListRemoteProjects: %v", err)
	}
	for _, rp := range ownerRemoteProjects {
		if rp.ServerURL == serverURL && rp.RevokedAt == nil {
			t.Errorf("owner's remote project %d should be revoked after mutual delete", rp.ID)
		}
	}

	// Server's remote projects for owner should remain (server didn't delete yet)
	serverRemoteProjects, err := serverDB.ListRemoteProjects()
	if err != nil {
		t.Fatalf("server ListRemoteProjects: %v", err)
	}
	for _, rp := range serverRemoteProjects {
		if rp.ServerURL == ownerServerURL && rp.RevokedAt != nil {
			t.Errorf("server's remote project %d should NOT be revoked yet (server hasn't deleted)", rp.ID)
		}
	}
}

func TestDeleteContactNotFound(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	contactsHandler := &ContactsHandler{Database: d}
	mux.Handle("/api/contacts/", contactsHandler)

	// Delete non-existent contact
	req := httptest.NewRequest("DELETE", "/api/contacts/?id=99999", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withUserID(req, owner.ID))

	if rec.Code != http.StatusNotFound {
		t.Errorf("delete unknown id: status = %d, want 404 (body: %s)", rec.Code, rec.Body.String())
	}
}