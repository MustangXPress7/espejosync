package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestStaleAcceptResolvesToCustodian locks the real join path used by the
// E2E: the collaborator POSTs /api/project/join/accept with a link minted
// before hosting. The owner must answer with the custodian's address so the
// collaborator stores that, not the authority's own LAN address.
func TestStaleAcceptResolvesToCustodian(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", "1"); err != nil {
		t.Fatal(err)
	}
	_ = owner
	project, err := d.CreateProject("Proyyyy", "", t.TempDir(), 1)
	if err != nil {
		t.Fatal(err)
	}

	const ownerURL = "http://192.168.1.44:9595"
	secret := []byte("test-join-secret-32-bytes-long!")
	token, err := GenerateJoinToken(secret, ownerURL, project.Name, project.ID, "/", "rw", time.Now().Add(time.Hour), "tcpOWNER.example")
	if err != nil {
		t.Fatal(err)
	}

	const custodianURL = "http://192.168.1.36:9595"
	const custodianTc = "tcpCUSTODIAN.example"
	if err := d.AddRemoteProject(custodianURL, project.Name, project.ID, "/", "rw", "u", "p", custodianTc, 9595); err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]interface{}{
		"token":        token,
		"display_name": "Colaborador",
		"server_url":   "http://192.168.1.44:9595",
		"tailcat_addr": "tcpCOLLAB.example",
	})
	mux := http.NewServeMux()
	mux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{Database: d, JoinSecret: secret})
	req := httptest.NewRequest(http.MethodPost, "/api/project/join/accept", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	var resp struct {
		CustodianServerURL string `json:"custodian_server_url"`
		CustodianTcAddr    string `json:"custodian_tc_addr"`
		CustodianTcPort    int    `json:"custodian_tc_port"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.CustodianServerURL != custodianURL {
		t.Fatalf("custodian_server_url = %q, want %q", resp.CustodianServerURL, custodianURL)
	}
	if resp.CustodianTcAddr != custodianTc {
		t.Fatalf("custodian_tc_addr = %q, want %q", resp.CustodianTcAddr, custodianTc)
	}
	if resp.CustodianTcPort != 9595 {
		t.Fatalf("custodian_tc_port = %d, want 9595", resp.CustodianTcPort)
	}
}
