package server

import (
	"bytes"
	"embed"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

// newTestServerWithWiring builds a Server through the production constructor
// (New) so the test exercises the real dependency graph — the same struct
// literals and the same secrets Start() uses in production.
func newTestServerWithWiring(t *testing.T) *Server {
	t.Helper()
	var cfg Config
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = 0
	cfg.Storage.RootPath = t.TempDir()
	cfg.Database.Path = filepath.Join(t.TempDir(), "test.db")

	s, err := New(cfg, embed.FS{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		// Stop() shuts down background workers + tailcat and closes the DB
		// (stopOnce, no double-close); NewNetworkHandler keeps network.log
		// open for the process lifetime; on Windows that blocks t.TempDir()'s
		// RemoveAll, so close tunnelLogFile once here (not closed by stop).
		_ = s.Stop()
		if s.network.tunnelLogFile != nil {
			s.network.tunnelLogFile.Close()
		}
	})
	return s
}

// TestLANShareTokenAcceptedByJoinAccept pins the invariant the LAN peer-to-peer
// share flow depends on: the token minted by handleShare (which signs with
// NetworkHandler.joinSecret) must be verifiable by the owner's
// /api/project/join/accept handler (which verifies with
// ProjectJoinAcceptHandler.JoinSecret).
//
// Both secrets are generated independently in New. The share flow crosses
// instances: handleAcceptShare POSTs the stored token to the sharer's
// /api/project/join/accept. If the two handlers hold different keys the HMAC
// can never match, so every invitation a peer receives fails to accept with
// "invalid token signature" while discovery still lists the peer.
func TestLANShareTokenAcceptedByJoinAccept(t *testing.T) {
	s := newTestServerWithWiring(t)

	if !bytes.Equal(s.network.joinSecret, s.joinAccept.JoinSecret) {
		t.Fatalf("NetworkHandler.joinSecret and ProjectJoinAcceptHandler.JoinSecret differ: "+
			"a token minted by handleShare can never be validated by /api/project/join/accept "+
			"(network=%x joinAccept=%x gate=%x)",
			s.network.joinSecret, s.joinAccept.JoinSecret, s.gate.secret)
	}

	owner, err := s.database.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := s.database.CreateProject("lanproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Exactly what handleShare does at network.go:2520.
	token, err := GenerateJoinToken(s.network.joinSecret, "http://192.168.1.50:8080",
		proj.Name, proj.ID, "/", "rw", time.Now().AddDate(0, 0, 30), "")
	if err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]string{"token": token})
	req := httptest.NewRequest("POST", "/api/project/join/accept", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.joinAccept.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("join/accept rejected a token minted by the LAN share flow: %d %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Username string `json:"username"`
		UserID   int64  `json:"user_id"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if _, err := s.database.GetProjectMember(proj.ID, resp.UserID); err != nil {
		t.Fatalf("accepted collaborator %q is not a project member: %v", resp.Username, err)
	}
}

// TestNewWiresJoinSecretToEveryJoinMinter enumerates the handlers that sign a
// join token. All of them must sign with the one secret /api/project/join and
// /api/project/join/accept verify against, otherwise the token travels but
// cannot be redeemed.
func TestNewWiresJoinSecretToEveryJoinMinter(t *testing.T) {
	s := newTestServerWithWiring(t)

	minters := map[string][]byte{
		"NetworkHandler (handleShare)":      s.network.joinSecret,
		"ProjectInviteHandler (create)":     s.invites.JoinSecret,
		"ProjectJoinHandler (validate)":     s.join.JoinSecret,
		"ProjectJoinAcceptHandler (accept)": s.joinAccept.JoinSecret,
	}
	for name, got := range minters {
		if !bytes.Equal(got, s.joinSecret) {
			t.Errorf("%s signs/verifies with %x, but the instance join secret is %x",
				name, got, s.joinSecret)
		}
	}
}

// TestNewWiresGateSecretOnlyToTheGate is the mirror image of the test above:
// the gate secret must never leak into a token-signing path. It is a separate
// assertion because a token signed with the gate secret is a privilege bug, not
// only a broken-flow bug.
func TestNewWiresGateSecretOnlyToTheGate(t *testing.T) {
	s := newTestServerWithWiring(t)

	if bytes.Equal(s.network.joinSecret, s.gate.secret) {
		t.Error("NetworkHandler.joinSecret is the gate secret: the gate HMAC key is " +
			"being reused to sign collaborator tokens")
	}
}
