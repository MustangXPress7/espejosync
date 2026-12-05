package server

// 22.12-10 (G-22.12-1-2) handler regression tests:
//
//   - TestContactsRenameValidation pins the rename PUT contract
//     (PUT /api/contacts/:id/name): DID and machine shapes yield 400 plus a
//     fixed Spanish error entry, a valid rename passes and persists, and the
//     pre-existing empty-name 400 keeps its message.
//   - TestDirectAddResolvesContactRowName pins the direct-add name
//     resolution: the known contact row (DID match, plan 22.12-08
//     single-row invariant) is resolved BEFORE the local users table, and a
//     users-table hit carrying only a machine username never lands as the
//     contact name (the row keeps an empty name for the neutral fallback).

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/db"
)

const renameShapeErrorMessage = "Nombre no válido: no se puede usar un DID ni un nombre de máquina como nombre de contacto."

const renameTestDID = "did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func newContactsRenameMux(d *db.Database) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/api/contacts/", &ContactsHandler{Database: d})
	mux.Handle("/api/projects/members", &ProjectMembersHandler{Database: d})
	return mux
}

// TestContactsRenameValidation drives the rename PUT through the mux with
// every shape the write-time validation must reject, plus the valid case.
func TestContactsRenameValidation(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	contactID, err := d.UpsertContactByDID(owner.ID, renameTestDID, "Nombre Original", "", "")
	if err != nil {
		t.Fatal(err)
	}

	mux := newContactsRenameMux(d)

	putName := func(displayName string) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"display_name": displayName})
		req := httptest.NewRequest("PUT", "/api/contacts/"+strconv.FormatInt(contactID, 10)+"/name", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, withUserID(req, owner.ID))
		return rec
	}

	// DID and machine shapes: 400 plus the fixed Spanish entry, never stored.
	for _, shape := range []string{
		"did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB",
		"  did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB  ",
		"operator",
		"collab_7_123456789",
	} {
		rec := putName(shape)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("rename %q: status = %d, want 400 (body: %s)", shape, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), renameShapeErrorMessage) {
			t.Errorf("rename %q: body missing fixed Spanish entry, got: %s", shape, rec.Body.String())
		}
	}

	// Nothing above may have persisted.
	contacts, err := d.GetContacts(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range contacts {
		if c.ID == contactID && c.DisplayName != "Nombre Original" {
			t.Errorf("rejected rename mutated stored name: got %q, want %q", c.DisplayName, "Nombre Original")
		}
	}

	// A valid rename still passes and persists.
	rec := putName("Nombre Renombrado")
	if rec.Code != http.StatusOK {
		t.Fatalf("valid rename: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	contacts, err = d.GetContacts(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range contacts {
		if c.ID == contactID && c.DisplayName != "Nombre Renombrado" {
			t.Errorf("valid rename not persisted: got %q, want %q", c.DisplayName, "Nombre Renombrado")
		}
	}

	// Pre-existing contract: empty name keeps its own 400 message.
	rec = putName("")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty rename: status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "display_name required") {
		t.Errorf("empty rename: body missing display_name required, got: %s", rec.Body.String())
	}
}

// TestDirectAddResolvesContactRowName: direct-add resolves the display name
// from the known contact row before the local users table, and a
// machine-username users-table hit never lands as the contact name.
func TestDirectAddResolvesContactRowName(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("directadd", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Local member row whose only identity is a machine username and an
	// empty display name — the degradation source the fix removes.
	member, err := d.CreateUser("collab_9_1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	// The known contact row: a previous accept learned the real name.
	if _, err := d.UpsertContactByDID(owner.ID, renameTestDID, "Xavier Ramírez", "", ""); err != nil {
		t.Fatal(err)
	}

	mux := newContactsRenameMux(d)

	body, _ := json.Marshal(map[string]interface{}{
		"project_id":  proj.ID,
		"user_id":     member.ID,
		"folder_path": "/",
		"access":      "rw",
		"joiner_did":  renameTestDID,
	})
	req := httptest.NewRequest("POST", "/api/projects/members", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withUserID(req, owner.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("direct-add: status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Warnings) != 0 {
		t.Errorf("direct-add produced warnings: %v", resp.Warnings)
	}

	contacts, err := d.GetContacts(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, c := range contacts {
		if c.DID != renameTestDID {
			continue
		}
		found++
		if c.DisplayName != "Xavier Ramírez" {
			t.Errorf("contact row name = %q, want contact-row resolution %q (machine username must not land)", c.DisplayName, "Xavier Ramírez")
		}
	}
	if found != 1 {
		t.Errorf("contact rows for DID = %d, want exactly 1 (single-row invariant)", found)
	}
}

// TestDirectAddMachineUsernameNeverLands: with no known contact row, a
// users-table hit carrying only a machine username degrades to "" — the row
// keeps an empty name for the neutral display fallback instead of storing
// the machine string.
func TestDirectAddMachineUsernameNeverLands(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("directadd2", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	member, err := d.CreateUser("collab_9_2", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	const didB = "did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	mux := newContactsRenameMux(d)

	body, _ := json.Marshal(map[string]interface{}{
		"project_id":  proj.ID,
		"user_id":     member.ID,
		"folder_path": "/",
		"access":      "rw",
		"joiner_did":  didB,
	})
	req := httptest.NewRequest("POST", "/api/projects/members", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withUserID(req, owner.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("direct-add: status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}

	contacts, err := d.GetContacts(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, c := range contacts {
		if c.DID != didB {
			continue
		}
		found++
		if c.DisplayName != "" {
			t.Errorf("contact row name = %q, want empty (machine username %q must never land)", c.DisplayName, "collab_9_2")
		}
	}
	if found != 1 {
		t.Errorf("contact rows for DID = %d, want exactly 1", found)
	}
}
