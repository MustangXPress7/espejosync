package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestHostedCredentialsFlow locks the fix for the E2E 401: the custodio issues
// sync credentials at host time, the authority stores them and hands them to
// collaborators at join time, and the custodio has a local user that accepts
// them. Previously the authority issued its own user, which the custodio
// could not recognise.
// 23.20 audit (supporting only): builds ProjectJoinAcceptHandler and calls
// ServeHTTP directly, so it proves the issuance logic, not the mux or auth.
// The real-flow proof is TestCleanStateFirstHostedCopy.
func TestHostedCredentialsFlow(t *testing.T) {
	ownerDB := newTestDB(t)
	defer ownerDB.Close()
	custodianDB := newTestDB(t)
	defer custodianDB.Close()

	project, err := ownerDB.CreateProject("Proyyyy", "", t.TempDir(), 1)
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte("test-join-secret-32-bytes-long!")
	token, err := GenerateJoinToken(secret, "http://192.168.1.44:9595", project.Name, project.ID, "/", "rw", time.Now().Add(time.Hour), "tcpOWNER")
	if err != nil {
		t.Fatal(err)
	}

	// 1. Custodio hosts the project and issues its own credentials.
	hostedUser, hostedPass, err := ensureHostedSyncCredentials(custodianDB, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if hostedUser == "" || hostedPass == "" {
		t.Fatal("custodian issued empty hosted credentials")
	}
	// Idempotent: a second host attempt must reuse the same pair.
	againUser, againPass, err := ensureHostedSyncCredentials(custodianDB, project.ID)
	if err != nil || againUser != hostedUser || againPass != hostedPass {
		t.Fatalf("hosted credentials not stable: %q/%q err=%v", againUser, againPass, err)
	}

	// 2. The accept request carries them; the authority stores them.
	hostBody, _ := json.Marshal(map[string]interface{}{
		"token":            token,
		"display_name":     "Servidor",
		"server_url":       "http://192.168.1.36:9595",
		"hosted_sync_user": hostedUser,
		"hosted_sync_pass": hostedPass,
	})
	accept := &ProjectJoinAcceptHandler{Database: ownerDB, JoinSecret: secret}
	rec := httptest.NewRecorder()
	accept.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/project/join/accept", bytes.NewReader(hostBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("host accept status = %d: %s", rec.Code, rec.Body.String())
	}
	if got, _ := ownerDB.GetSetting(hostedSyncUserKey(project.ID)); got != hostedUser {
		t.Fatalf("authority stored hosted user = %q, want %q", got, hostedUser)
	}

	// 3. A collaborator joins later and receives the custodio's credentials.
	collabBody, _ := json.Marshal(map[string]interface{}{
		"token":        token,
		"display_name": "Colaborador",
		"server_url":   "http://192.168.1.44:9595",
	})
	rec = httptest.NewRecorder()
	accept.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/project/join/accept", bytes.NewReader(collabBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("collaborator accept status = %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.Username != hostedUser || resp.Password != hostedPass {
		t.Fatalf("collaborator got %q/%q, want custodio credentials %q/%q", resp.Username, resp.Password, hostedUser, hostedPass)
	}

	// 4. The custodio has a local user with exactly those credentials.
	var storedUser string
	if err := custodianDB.QueryRow(`SELECT username FROM users WHERE username = ?`, hostedUser).Scan(&storedUser); err != nil {
		t.Fatalf("custodian is missing local hosted user: %v", err)
	}
	if storedUser != hostedUser {
		t.Fatalf("custodian user = %q, want %q", storedUser, hostedUser)
	}
}
