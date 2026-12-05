package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestStaleJoinTokenResolvesToCustodian locks the case that broke the E2E:
// the owner mints the invite before the project is hosted (so the token
// carries the owner's own LAN URL), the server then hosts it, and the
// collaborator only later uses that same link. The join endpoint must
// re-resolve the custodian at accept time, not trust the stale server_url.
func TestStaleJoinTokenResolvesToCustodian(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("Proyyyy", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Token minted BEFORE hosting: carries the authority's own address.
	const ownerURL = "http://192.168.1.44:9595"
	secret := []byte("test-join-secret-32-bytes-long!")
	token, err := GenerateJoinToken(secret, ownerURL, project.Name, project.ID, "/", "rw", time.Now().Add(time.Hour), "tcpOWNER.example")
	if err != nil {
		t.Fatal(err)
	}

	// Hosting happens afterwards: the owner now has a row toward the custodio.
	const custodianURL = "http://192.168.1.36:9595"
	const custodianTc = "tcpCUSTODIAN.example"
	if err := d.AddRemoteProject(custodianURL, project.Name, project.ID, "/", "rw", "u", "p", custodianTc, 9595); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/project/join", &ProjectJoinHandler{Database: d, JoinSecret: secret})
	req := httptest.NewRequest(http.MethodGet, "/api/project/join?token="+token, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	var resp struct {
		Valid     bool `json:"valid"`
		ServerURL string `json:"server_url"`
		TcAddr    string `json:"tc_addr"`
		TcPort    int    `json:"tc_port"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Valid {
		t.Fatal("join token reported invalid")
	}
	if resp.ServerURL != custodianURL {
		t.Fatalf("server_url = %q, want custodian %q (stale token must be re-resolved)", resp.ServerURL, custodianURL)
	}
	if resp.TcAddr != custodianTc {
		t.Fatalf("tc_addr = %q, want custodian %q", resp.TcAddr, custodianTc)
	}
	if resp.TcPort != 9595 {
		t.Fatalf("tc_port = %d, want 9595", resp.TcPort)
	}
}
