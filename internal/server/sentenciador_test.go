package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"espejosync/internal/db"
)

func itoa(i int64) string {
	if i == 0 {
		return "0"
	}
	if i < 0 {
		res := "-"
		i = -i
		for i > 0 {
			res += string(rune('0' + i%10))
			i /= 10
		}
		return res
	}
	res := ""
	for i > 0 {
		res = string(rune('0'+i%10)) + res
		i /= 10
	}
	if res == "" {
		return "0"
	}
	return res
}

func newSentenciadorFixture(t *testing.T) (*db.Database, *SyncHandler, int64, int64, int64) {
	t.Helper()
	d := newTestDB(t)

	alice, err := d.CreateUser("alice", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := d.CreateUser("bob", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.CreateUser("carol", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	projDir := t.TempDir()
	proj, err := d.CreateProject("testproj", "desc", projDir, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, bob.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	// Collaborator-side entitlement lives on the remote_projects row (created
	// at accept time with machine credentials), never on project_members
	// (G-22.12-1-1): seed bob's row so the collaborator gate can engage.
	if err := d.AddRemoteProject("http://owner:9091", proj.Name, proj.ID, t.TempDir(), "rw", "sync_bob123", "syncpass", "", 0); err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{Database: d}
	return d, h, alice.ID, bob.ID, proj.ID
}

func TestDecisionMatrixOwnerView(t *testing.T) {
	d, h, alice, bob, proj := newSentenciadorFixture(t)
	defer d.Close()

	if _, err := d.CreatePendingChangeFull(proj, bob, "upload", "/src/foo.txt", "/src/foo.txt", "add", "inst", "inst", "hash123"); err != nil {
		t.Fatal(err)
	}

	req := reqWithUser("GET", "/api/sync/decision-matrix?project_id="+itoa(proj)+"&role=owner", "", alice, "")
	rec := httptest.NewRecorder()
	h.handleDecisionMatrix(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["project_id"] == nil {
		t.Fatal("project_id missing")
	}
	if resp["role"] != "owner" {
		t.Fatal("role mismatch")
	}
	changes, ok := resp["changes"].([]interface{})
	if !ok {
		t.Fatalf("expected changes array, got %T", resp["changes"])
	}
	// El fixture tambien monta la corona (bob es colaborador rw), asi que se
	// busca la fila de subida por su ruta en vez de asumir el indice 0.
	var row map[string]interface{}
	for _, c := range changes {
		m := c.(map[string]interface{})
		if m["path"] == "/src/foo.txt" {
			row = m
			break
		}
	}
	if row == nil {
		t.Fatalf("bob upload row missing: %v", changes)
	}
	// 22.8-04 (R9): la subida de bob es "entrante" para el owner, no propia.
	if row["is_mine"] != false {
		t.Fatalf("bob upload should be is_mine=false for the owner, got %v", row["is_mine"])
	}
}

func TestDecisionMatrixCollaboratorView(t *testing.T) {
	d, h, _, bob, proj := newSentenciadorFixture(t)
	defer d.Close()

	if _, err := d.CreatePendingChangeFull(proj, bob, "upload", "/src/foo.txt", "/src/foo.txt", "add", "inst", "inst", "hash123"); err != nil {
		t.Fatal(err)
	}

	req := reqWithUser("GET", "/api/sync/decision-matrix?project_id="+itoa(proj)+"&role=collaborator", "", bob, "")
	rec := httptest.NewRecorder()
	h.handleDecisionMatrix(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["role"] != "collaborator" {
		t.Fatal("role mismatch")
	}
	changes, ok := resp["changes"].([]interface{})
	if !ok || len(changes) != 1 {
		t.Fatalf("expected bob upload, got %d changes: %v", len(changes), changes)
	}
	row := changes[0].(map[string]interface{})
	// 22.8-04 (R9): su propia subida es "tus cambios" para el colaborador.
	if row["is_mine"] != true {
		t.Fatalf("bob upload should be is_mine=true for bob, got %v", row["is_mine"])
	}
}

func TestDecisionMatrixEmpty(t *testing.T) {
	d, h, alice, _, proj := newSentenciadorFixture(t)
	defer d.Close()

	req := reqWithUser("GET", "/api/sync/decision-matrix?project_id="+itoa(proj)+"&role=owner", "", alice, "")
	rec := httptest.NewRecorder()
	h.handleDecisionMatrix(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	changes, ok := resp["changes"].([]interface{})
	if !ok || changes == nil {
		t.Fatalf("expected changes array, got %T", resp["changes"])
	}
	// Expect virtual crown row since fixture adds rw collaborator
	if len(changes) != 1 {
		t.Fatalf("expected 1 change (virtual crown row), got %d: %v", len(changes), changes)
	}
	crownChange := changes[0].(map[string]interface{})
	if crownChange["type"] != "transfer_ownership" {
		t.Fatalf("expected transfer_ownership type, got %v", crownChange["type"])
	}
	if crownChange["change_id"] != float64(-1) {
		t.Fatalf("expected virtual change_id -1, got %v", crownChange["change_id"])
	}
	if crownChange["is_mine"] != false {
		t.Fatalf("crown offer should be is_mine=false, got %v", crownChange["is_mine"])
	}
	// D-03: virtual ownership-transfer row offers only `accept`; `reject`
	// removed (no change_id=-1 POST to /api/sync/decide; no new endpoint).
	allowed, ok := crownChange["allowed_actions"].([]interface{})
	if !ok {
		t.Fatalf("allowed_actions missing or not array, got %T: %v", crownChange["allowed_actions"], crownChange["allowed_actions"])
	}
	if len(allowed) != 1 {
		t.Fatalf("expected exactly 1 allowed action, got %d: %v", len(allowed), allowed)
	}
	if allowed[0] != "accept" {
		t.Fatalf("expected allowed_actions == [\"accept\"], got %v", allowed)
	}
	for _, a := range allowed {
		if a == "reject" {
			t.Fatalf("`reject` must not be offered on transfer_ownership, got %v", allowed)
		}
	}
}

func TestDecisionMatrixOwnerOwnUploadIsMine(t *testing.T) {
	d, h, alice, _, proj := newSentenciadorFixture(t)
	defer d.Close()

	// La subida del propio owner tambien cae en pending_changes y aparece en su
	// matriz: es el caso que el e2e "dos paneles" siembra (sin segundo usuario).
	if _, err := d.CreatePendingChangeFull(proj, alice, "upload", "/src/own.txt", "/src/own.txt", "add", "inst", "inst", "hash4"); err != nil {
		t.Fatal(err)
	}

	req := reqWithUser("GET", "/api/sync/decision-matrix?project_id="+itoa(proj)+"&role=owner", "", alice, "")
	rec := httptest.NewRecorder()
	h.handleDecisionMatrix(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	// El fixture tambien monta la corona (bob es colaborador rw), asi que se
	// busca la fila de subida por su ruta en vez de asumir el indice 0.
	changes, ok := resp["changes"].([]interface{})
	if !ok {
		t.Fatalf("expected changes array, got %T", resp["changes"])
	}
	var row map[string]interface{}
	for _, c := range changes {
		m := c.(map[string]interface{})
		if m["path"] == "/src/own.txt" {
			row = m
			break
		}
	}
	if row == nil {
		t.Fatalf("owner upload row missing: %v", changes)
	}
	if row["is_mine"] != true {
		t.Fatalf("owner upload should be is_mine=true for the owner, got %v", row["is_mine"])
	}
}

// TestDecisionMatrixCollaboratorRevoked403 (G-22.12-1-1): a revoked
// remote_projects row still yields 403 on the collaborator path — revocation
// kills entitlement even though the row exists.
func TestDecisionMatrixCollaboratorRevoked403(t *testing.T) {
	d, h, _, bob, proj := newSentenciadorFixture(t)
	defer d.Close()

	rp, err := d.GetRemoteProjectByProjectID(proj)
	if err != nil {
		t.Fatalf("GetRemoteProjectByProjectID: %v", err)
	}
	if err := d.MarkRemoteProjectRevoked(int64(rp.ID)); err != nil {
		t.Fatalf("MarkRemoteProjectRevoked: %v", err)
	}

	req := reqWithUser("GET", "/api/sync/decision-matrix?project_id="+itoa(proj)+"&role=collaborator", "", bob, "")
	rec := httptest.NewRecorder()
	h.handleDecisionMatrix(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestDecisionMatrixCapabilities is the mux + real gate-cookie contract for
// D-22/T-23.17.1-04: capabilities are published by the backend next to the
// legacy fields, and the operator-only capacity endpoint is never called by
// the client (a handler called directly could hide a 404/401).
func TestDecisionMatrixCapabilities(t *testing.T) {
	srv := bootReadinessServer(t)

	owner, err := srv.database.CreateUser("cap_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	proj, err := srv.database.CreateProject("cap_proj", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	// A pending change with a content hash makes can_exclude observably true.
	if _, err := srv.database.CreatePendingChangeFull(proj.ID, owner.ID, "upload", "/src/cap.txt", "/src/cap.txt", "add", "inst", "inst", "hashcap"); err != nil {
		t.Fatal(err)
	}
	// Collaborator entitlement lives on remote_projects (G-22.12-1-1).
	if err := srv.database.AddRemoteProject("http://owner:9091", proj.Name, proj.ID, t.TempDir(), "rw", "sync_cap", "syncpass", "", 0); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	matrixURL := func(role string) string {
		return "/api/sync/decision-matrix?project_id=" + itoa(proj.ID) + "&role=" + role
	}

	// 1. No cookie -> 401 through the real gateMW.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", matrixURL("owner"), nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("decision matrix without cookie: want 401, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Owner and collaborator views both carry server-computed capabilities
	// alongside role/user_id/changes (additive contract D-03).
	for _, role := range []string{"owner", "collaborator"} {
		req := httptest.NewRequest("GET", matrixURL(role), nil)
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("decision matrix as %s: want 200, got %d (%s)", role, rec.Code, rec.Body.String())
		}

		var resp map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp["role"] != role {
			t.Fatalf("%s: role = %v", role, resp["role"])
		}
		if userID, _ := resp["user_id"].(string); userID == "" {
			t.Fatalf("%s: user_id missing: %s", role, rec.Body.String())
		}
		if _, ok := resp["changes"].([]interface{}); !ok {
			t.Fatalf("%s: changes missing: %s", role, rec.Body.String())
		}
		caps, ok := resp["capabilities"].(map[string]interface{})
		if !ok {
			t.Fatalf("%s: capabilities missing: %s", role, rec.Body.String())
		}
		for _, key := range []string{"can_exclude", "can_host", "can_manage_rules"} {
			if _, ok := caps[key].(bool); !ok {
				t.Fatalf("%s: capabilities.%s missing or not boolean: %s", role, key, rec.Body.String())
			}
		}
		if caps["can_exclude"] != true {
			t.Fatalf("%s: can_exclude must be true for a change with content hash: %v", role, caps)
		}
		if caps["can_host"] != true {
			t.Fatalf("%s: can_host must be true on a fresh hub: %v", role, caps)
		}
		if caps["can_manage_rules"] != isElevated() {
			t.Fatalf("%s: can_manage_rules must reuse the FirewallStatus rule: %v", role, caps)
		}
	}
}
