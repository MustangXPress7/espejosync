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

// setupSilencedFixture crea una DB limpia con operador y modo servidor,
// aplicando el preset de arranque que pone sync_toast_silenced="1" por defecto.
// No usa setupResetFixture (que sí siembra sync_toast_silenced).
func setupSilencedFixture(t *testing.T) (int64, *db.Database) {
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
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	// Preset de modo servidor: establece sync_toast_silenced="1" por defecto.
	applyServerModePreset(d, nil, nil)
	return op.ID, d
}

func TestSyncToastSilencedRoundTrip(t *testing.T) {
	opID, d := setupSilencedFixture(t)
	s := &Server{database: d}

	// (1) Modo servidor, setting ausente al inicio: GET devuelve silenced:true por defecto.
	{
		req := httptest.NewRequest("GET", "/api/settings/sync-toast-silenced", nil)
		req = withUserID(req, opID)
		rec := httptest.NewRecorder()
		s.handleSyncToastSilenced(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET default: expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var body map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["silenced"] != true {
			t.Fatalf("GET default: expected silenced=true, got %v", body["silenced"])
		}
	}

	// (2) POST {"silenced":false} → 200; GET posterior devuelve false; GetSetting == "0".
	{
		body := map[string]interface{}{"silenced": false}
		bb, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/settings/sync-toast-silenced", bytes.NewReader(bb))
		req.Header.Set("Content-Type", "application/json")
		req = withUserID(req, opID)
		rec := httptest.NewRecorder()
		s.handleSyncToastSilenced(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST false: expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		getReq := httptest.NewRequest("GET", "/api/settings/sync-toast-silenced", nil)
		getReq = withUserID(getReq, opID)
		getRec := httptest.NewRecorder()
		s.handleSyncToastSilenced(getRec, getReq)
		var gbody map[string]interface{}
		if err := json.Unmarshal(getRec.Body.Bytes(), &gbody); err != nil {
			t.Fatal(err)
		}
		if gbody["silenced"] != false {
			t.Fatalf("GET after POST false: expected silenced=false, got %v", gbody["silenced"])
		}
		v, err := d.GetSetting("sync_toast_silenced")
		if err != nil {
			t.Fatalf("GetSetting: %v", err)
		}
		if v != "0" {
			t.Fatalf("GetSetting(sync_toast_silenced) = %q, want %q", v, "0")
		}
	}

	// (3) POST {"silenced":true} → GET devuelve true.
	{
		body := map[string]interface{}{"silenced": true}
		bb, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/settings/sync-toast-silenced", bytes.NewReader(bb))
		req.Header.Set("Content-Type", "application/json")
		req = withUserID(req, opID)
		rec := httptest.NewRecorder()
		s.handleSyncToastSilenced(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST true: expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		getReq := httptest.NewRequest("GET", "/api/settings/sync-toast-silenced", nil)
		getReq = withUserID(getReq, opID)
		getRec := httptest.NewRecorder()
		s.handleSyncToastSilenced(getRec, getReq)
		var gbody map[string]interface{}
		if err := json.Unmarshal(getRec.Body.Bytes(), &gbody); err != nil {
			t.Fatal(err)
		}
		if gbody["silenced"] != true {
			t.Fatalf("GET after POST true: expected silenced=true, got %v", gbody["silenced"])
		}
	}

	// (4) Usuario no operador recibe 403 en GET y POST.
	{
		collab, err := d.CreateUser("collab", "pass", "user", 0)
		if err != nil {
			t.Fatal(err)
		}
		getReq := httptest.NewRequest("GET", "/api/settings/sync-toast-silenced", nil)
		getReq = withUserID(getReq, collab.ID)
		getRec := httptest.NewRecorder()
		s.handleSyncToastSilenced(getRec, getReq)
		if getRec.Code != http.StatusForbidden {
			t.Fatalf("GET no-operador: expected 403, got %d", getRec.Code)
		}
		postBody := map[string]interface{}{"silenced": true}
		bb, _ := json.Marshal(postBody)
		postReq := httptest.NewRequest("POST", "/api/settings/sync-toast-silenced", bytes.NewReader(bb))
		postReq.Header.Set("Content-Type", "application/json")
		postReq = withUserID(postReq, collab.ID)
		postRec := httptest.NewRecorder()
		s.handleSyncToastSilenced(postRec, postReq)
		if postRec.Code != http.StatusForbidden {
			t.Fatalf("POST no-operador: expected 403, got %d", postRec.Code)
		}
	}

	// Caso adicional: {"value":"true"} → true (rama strings.EqualFold de server_data.go:287).
	{
		body := map[string]interface{}{"value": "true"}
		bb, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/api/settings/sync-toast-silenced", bytes.NewReader(bb))
		req.Header.Set("Content-Type", "application/json")
		req = withUserID(req, opID)
		rec := httptest.NewRecorder()
		s.handleSyncToastSilenced(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST value=true: expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		getReq := httptest.NewRequest("GET", "/api/settings/sync-toast-silenced", nil)
		getReq = withUserID(getReq, opID)
		getRec := httptest.NewRecorder()
		s.handleSyncToastSilenced(getRec, getReq)
		var gbody map[string]interface{}
		if err := json.Unmarshal(getRec.Body.Bytes(), &gbody); err != nil {
			t.Fatal(err)
		}
		if gbody["silenced"] != true {
			t.Fatalf("GET after POST value=true: expected silenced=true, got %v", gbody["silenced"])
		}
	}
}
