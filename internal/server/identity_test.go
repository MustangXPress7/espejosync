package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"espejosync/internal/db"
)

func TestIdentityHandler_GetOrCreateIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity_test.db")
	d, err := db.New(path)
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}
	defer d.Close()

	h := NewIdentityHandler(d)

	// First call should generate new identity
	id1, err := h.GetOrCreateIdentity()
	if err != nil {
		t.Fatalf("GetOrCreateIdentity failed: %v", err)
	}
	if id1.UserID == "" {
		t.Error("UserID should not be empty")
	}
	if len(id1.PrivateKey) != 64 {
		t.Errorf("PrivateKey should be 64 bytes, got %d", len(id1.PrivateKey))
	}

	// Second call should return the same identity (persisted)
	id2, err := h.GetOrCreateIdentity()
	if err != nil {
		t.Fatalf("GetOrCreateIdentity failed: %v", err)
	}
	if id1.UserID != id2.UserID {
		t.Errorf("UserID should be persisted: %s != %s", id1.UserID, id2.UserID)
	}
	if string(id1.PrivateKey) != string(id2.PrivateKey) {
		t.Error("PrivateKey should be persisted")
	}
}

func TestIdentityHandler_handleIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity_test2.db")
	d, err := db.New(path)
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}
	defer d.Close()

	h := NewIdentityHandler(d)

	req := httptest.NewRequest("GET", "/api/identity", nil)
	w := httptest.NewRecorder()

	h.handleIdentity(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if resp["user_id"] == "" {
		t.Error("response should contain user_id")
	}
	if resp["public_key"] == "" {
		t.Error("response should contain public_key")
	}
}

func TestIdentityHandler_handleIdentityPublicKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity_test3.db")
	d, err := db.New(path)
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}
	defer d.Close()

	h := NewIdentityHandler(d)

	// First create an identity
	id, err := h.GetOrCreateIdentity()
	if err != nil {
		t.Fatalf("GetOrCreateIdentity failed: %v", err)
	}

	req := httptest.NewRequest("GET", "/api/identity/public-key?user_id="+id.UserID, nil)
	w := httptest.NewRecorder()

	h.handleIdentityPublicKey(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	if resp["user_id"] != id.UserID {
		t.Errorf("response user_id mismatch: %s != %s", resp["user_id"], id.UserID)
	}
	if resp["public_key"] == "" {
		t.Error("response should contain public_key")
	}
}

func TestIdentityHandler_handleIdentityPublicKey_InvalidUserID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity_test4.db")
	d, err := db.New(path)
	if err != nil {
		t.Fatalf("open fresh db: %v", err)
	}
	defer d.Close()

	h := NewIdentityHandler(d)

	req := httptest.NewRequest("GET", "/api/identity/public-key?user_id=invalid", nil)
	w := httptest.NewRecorder()

	h.handleIdentityPublicKey(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

// TestContactSync_Placeholder documents the expected contact sync endpoint behavior.
// TODO: Implement GET /api/users/sync?since= endpoint that returns contacts modified since timestamp
// with EdDSA-signed metadata. The endpoint should:
// 1. Accept 'since' query parameter (unix timestamp)
// 2. Return contacts modified since that timestamp
// 3. Include global User ID, display_name, last_seen, projects_shared, verified flag
// 4. Sign contact metadata with owner's private key (EdDSA JWT)
// 5. Return 400 for invalid/missing 'since' parameter
// 6. Empty 'since' returns all contacts
func TestContactSync_Placeholder(t *testing.T) {
	t.Skip("Contact sync endpoint not yet implemented - tracked in 22.7-05")
	
	// Expected behavior (to be implemented):
	// 1. GET /api/users/sync?since=<timestamp> returns contacts modified since
	// 2. Response: { contacts: [{ user_id, display_name, last_seen, projects_shared, verified, signature }], deleted: [] }
	// 3. Each contact includes EdDSA JWT signature over metadata
	// 5. VerifyContact() in contacts.js validates signatures
	// 6. Empty since returns all contacts; unknown since returns 400
}