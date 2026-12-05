package server

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"espejosync/internal/db"
)

// TestServerModePreset tests that server_mode=1 doesn't break boot.
func TestServerModePreset(t *testing.T) {
	// Create a database with server_mode set
	d, err := db.New(filepath.Join(t.TempDir(), "server_mode_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	// Set server_mode to "1"
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}

	// Verify server_mode exists
	v, err := d.GetSetting("server_mode")
	if err != nil {
		t.Fatal(err)
	}
	if v != "1" {
		t.Errorf("expected server_mode='1', got %q", v)
	}
}

// TestServerModeDisabled tests that server_mode=0 works correctly.
func TestServerModeDisabled(t *testing.T) {
	d, err := db.New(filepath.Join(t.TempDir(), "server_mode_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	// Set server_mode to "0"
	if err := d.SetSetting("server_mode", "0"); err != nil {
		t.Fatal(err)
	}

	v, err := d.GetSetting("server_mode")
	if err != nil {
		t.Fatal(err)
	}
	if v != "0" {
		t.Errorf("expected server_mode='0', got %q", v)
	}
}

// TestServerModeWithOperator tests operator setup.
func TestServerModeWithOperator(t *testing.T) {
	d, err := db.New(filepath.Join(t.TempDir(), "server_mode_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	// Create operator user
	operator, err := d.CreateUser("operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Set operator_user_id
	if err := d.SetSetting("operator_user_id", fmt.Sprintf("%d", operator.ID)); err != nil {
		t.Fatal(err)
	}

	// Verify operator is configured
	isOpID, err := d.GetOperatorUserID()
	if err != nil {
		t.Fatal(err)
	}
	if isOpID != operator.ID {
		t.Errorf("expected operator_user_id=%d, got %d", operator.ID, isOpID)
	}

	// Grant server admin to another user
	user1, err := d.CreateUser("user1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	if err := d.GrantServerAdmin(operator.ID, user1.ID); err != nil {
		t.Fatal(err)
	}

	if !d.IsServerAdmin(user1.ID) {
		t.Error("expected user1 to be server admin after grant")
	}

	// Operator should always be admin
	if !d.IsServerAdmin(operator.ID) {
		t.Error("expected operator to always be server admin")
	}
}

func TestServerModePresetEnablesBridge(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}

	b := &BridgeHandler{Database: d}
	if !applyServerModePreset(d, b, nil) {
		t.Fatal("expected applyServerModePreset to return true")
	}
	if !b.BridgeEnabled {
		t.Fatal("expected BridgeEnabled true")
	}

	// server_mode 0
	d2 := newTestDB(t)
	defer d2.Close()
	if err := d2.SetSetting("server_mode", "0"); err != nil {
		t.Fatal(err)
	}
	b2 := &BridgeHandler{Database: d2}
	if applyServerModePreset(d2, b2, nil) {
		t.Fatal("expected applyServerModePreset to return false")
	}
	if b2.BridgeEnabled {
		t.Fatal("expected BridgeEnabled false")
	}

	// bridge status
	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	other, _ := d.CreateUser("other", "pass", "user", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	project, _ := d.CreateProject("p", "", projDir, owner.ID)
	b.Database = d

	rec := httptest.NewRecorder()
	req := reqWithUser("GET", "/api/bridge/status?project_id="+fmt.Sprintf("%d", project.ID), "", owner.ID, "")
	b.handleBridgeStatus(rec, req)
	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if v, ok := m["bridge_enabled"].(bool); !ok || !v {
		t.Fatalf("expected bridge_enabled true, got %#v", m["bridge_enabled"])
	}

	rec = httptest.NewRecorder()
	req = reqWithUser("GET", "/api/bridge/status?project_id="+fmt.Sprintf("%d", project.ID), "", other.ID, "")
	b.handleBridgeStatus(rec, req)
	if rec.Code != 403 {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestServerModeJoinTokenAccepted(t *testing.T) {
	_, d, _ := newE2EInstance(t)
	defer d.Close()

	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	projDir := filepath.Join(t.TempDir(), "p")
	project, _ := d.CreateProject("p", "", projDir, owner.ID)

	joinSecret := []byte("0123456789abcdef0123456789abcdef")
	if err := d.SetSecret("join_secret", joinSecret); err != nil {
		t.Fatal(err)
	}
	token, err := GenerateJoinToken(joinSecret, "http://example.com", project.Name, project.ID, "/", "rw", time.Now().Add(time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}

	joinHandler := &ProjectJoinHandler{Database: d, JoinSecret: joinSecret}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/project/join?token="+token, nil)
	joinHandler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var m map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if v, ok := m["valid"].(bool); !ok || !v {
		t.Fatalf("expected valid true")
	}
	if _, ok := m["project_id"]; !ok {
		t.Fatalf("expected project_id")
	}
}

func TestContactsCreatePersistsServerLinkAddresses(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	h := &ContactsHandler{Database: d}

	did := "did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	body := []byte(`{"did":"` + did + `","display_name":"srv","server_url":"https://srv.example.com","tailcat_addr":"tc://srv.example.com"}`)
	rec := httptest.NewRecorder()
	req := reqWithUser("POST", "/api/contacts/", string(body), owner.ID, "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != 201 && rec.Code != 200 {
		t.Fatalf("expected 201/200, got %d: %s", rec.Code, rec.Body.String())
	}

	contacts, _ := d.GetContacts(owner.ID)
	var found bool
	for _, c := range contacts {
		if c.DID == did {
			found = true
			if c.ServerURL != "https://srv.example.com" || c.TailcatAddr != "tc://srv.example.com" {
				t.Fatalf("addresses not persisted: %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("contact not found")
	}

	// second POST without addresses must not clear
	body2 := []byte(`{"did":"` + did + `","display_name":"srv2"}`)
	rec = httptest.NewRecorder()
	req = reqWithUser("POST", "/api/contacts/", string(body2), owner.ID, "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	contacts, _ = d.GetContacts(owner.ID)
	for _, c := range contacts {
		if c.DID == did {
			if c.ServerURL != "https://srv.example.com" || c.TailcatAddr != "tc://srv.example.com" {
				t.Fatalf("addresses cleared: %+v", c)
			}
		}
	}

	// placeholder DID
	did2 := "did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	body3 := []byte(`{"did":"` + did2 + `","display_name":"p"}`)
	rec = httptest.NewRecorder()
	req = reqWithUser("POST", "/api/contacts/", string(body3), owner.ID, "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != 201 {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	body4 := []byte(`{"did":"` + did2 + `","display_name":"p","server_url":"https://p.example.com","tailcat_addr":"tc://p.example.com"}`)
	rec = httptest.NewRecorder()
	req = reqWithUser("POST", "/api/contacts/", string(body4), owner.ID, "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	contacts, _ = d.GetContacts(owner.ID)
	for _, c := range contacts {
		if c.DID == did2 {
			if c.ServerURL != "https://p.example.com" || c.TailcatAddr != "tc://p.example.com" {
				t.Fatalf("placeholder addresses not filled: %+v", c)
			}
		}
	}
}