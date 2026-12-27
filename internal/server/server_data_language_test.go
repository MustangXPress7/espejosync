package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"espejosync/internal/db"
)

func setupLanguageFixture(t *testing.T) (int64, *db.Database) {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	op, err := d.CreateUser("op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	return op.ID, d
}

func TestLanguageSetting(t *testing.T) {
	opID, d := setupLanguageFixture(t)
	s := &Server{database: d}

	// (1) GET default when unset -> es
	{
		req := httptest.NewRequest("GET", "/api/settings/language", nil)
		req = withUserID(req, opID)
		rec := httptest.NewRecorder()
		s.handleLanguageSetting(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET default: expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var body map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["language"] != "es" {
			t.Fatalf("GET default: expected es, got %v", body["language"])
		}
	}

	// (2) POST en persists
	{
		bb, _ := json.Marshal(map[string]interface{}{"language": "en"})
		req := httptest.NewRequest("POST", "/api/settings/language", bytes.NewReader(bb))
		req.Header.Set("Content-Type", "application/json")
		req = withUserID(req, opID)
		rec := httptest.NewRecorder()
		s.handleLanguageSetting(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST en: expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	}

	// (3) GET returns en
	{
		req := httptest.NewRequest("GET", "/api/settings/language", nil)
		req = withUserID(req, opID)
		rec := httptest.NewRecorder()
		s.handleLanguageSetting(rec, req)
		var body map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["language"] != "en" {
			t.Fatalf("GET after POST: expected en, got %v", body["language"])
		}
	}

	// (4) POST invalid value -> 400
	{
		bb, _ := json.Marshal(map[string]interface{}{"language": "fr"})
		req := httptest.NewRequest("POST", "/api/settings/language", bytes.NewReader(bb))
		req.Header.Set("Content-Type", "application/json")
		req = withUserID(req, opID)
		rec := httptest.NewRecorder()
		s.handleLanguageSetting(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST invalid: expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	}

	// (5) Non-operator rejected
	{
		collab, err := d.CreateUser("collab", "pass", "user", 0)
		if err != nil {
			t.Fatal(err)
		}
		getReq := httptest.NewRequest("GET", "/api/settings/language", nil)
		getReq = withUserID(getReq, collab.ID)
		getRec := httptest.NewRecorder()
		s.handleLanguageSetting(getRec, getReq)
		if getRec.Code != http.StatusForbidden {
			t.Fatalf("GET non-operator: expected 403, got %d", getRec.Code)
		}
		bb, _ := json.Marshal(map[string]interface{}{"language": "en"})
		postReq := httptest.NewRequest("POST", "/api/settings/language", bytes.NewReader(bb))
		postReq.Header.Set("Content-Type", "application/json")
		postReq = withUserID(postReq, collab.ID)
		postRec := httptest.NewRecorder()
		s.handleLanguageSetting(postRec, postReq)
		if postRec.Code != http.StatusForbidden {
			t.Fatalf("POST non-operator: expected 403, got %d", postRec.Code)
		}
	}

	// (6) Gate status includes additive language field
	{
		g := &GateHandler{database: d}
		req := httptest.NewRequest("GET", "/api/gate/status", nil)
		rec := httptest.NewRecorder()
		g.handleStatus(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("gate status: expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var body map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["language"] != "en" {
			t.Fatalf("gate status language: expected en, got %v", body["language"])
		}
		if _, ok := body["configured"]; !ok {
			t.Fatalf("gate status missing configured field")
		}
		if _, ok := body["unlocked"]; !ok {
			t.Fatalf("gate status missing unlocked field")
		}
	}
}
