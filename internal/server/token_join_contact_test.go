package server

// 22.12-12 (G-22.12-2-1): the token/proxy join leg must leave the JOINER
// holding the OWNER's contact — no manual "+nuevo > contacto" step. The write
// runs server-side inside handleRemoteProjectJoinProxy, the only point that
// holds the decoded owner accept response (owner_did + tunnel triple); the
// browser never sees owner_did (T-22.12-12-01). This file extends the
// join_proxy_test.go family with the two-mux flow plus the LAN-leg acceptance
// cases added by task 3.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

// tokenJoinFixture builds the owner mux (join + accept) and the joiner Server
// with its own operator, returning both DBs, the join token, the owner's
// resolved DID, the joiner operator id, the owner URL and the joiner Server.
// Mirrors the join_proxy_test.go split-mux harness.
func tokenJoinFixture(t *testing.T) (ownerDB, joinerDB *db.Database, token, ownerDID string, joinerOpID int64, ownerURL string, s *Server) {
	t.Helper()
	odb := newTestDB(t)
	t.Cleanup(func() { odb.Close() })
	ownerUser, err := odb.CreateUserWithDisplayName("owner", "María del Salón", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := odb.SetSetting("operator_user_id", strconv.FormatInt(ownerUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	proj, err := odb.CreateProject("venus", "", "", ownerUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	ownerIdent, err := NewIdentityHandler(odb).GetOrCreateIdentity()
	if err != nil {
		t.Fatalf("owner identity: %v", err)
	}

	const joinSecret = "tokensec"
	tok, err := GenerateJoinToken([]byte(joinSecret), "http://192.168.1.10:8090", "venus", proj.ID, "/", "rw", time.Now().Add(30*time.Minute), "")
	if err != nil {
		t.Fatal(err)
	}

	ownerMux := http.NewServeMux()
	ownerMux.Handle("/api/project/join", &ProjectJoinHandler{Database: odb, JoinSecret: []byte(joinSecret)})
	ownerMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{Database: odb, JoinSecret: []byte(joinSecret)})
	ownerSrv := httptest.NewServer(ownerMux)
	t.Cleanup(ownerSrv.Close)

	jdb := newTestDB(t)
	t.Cleanup(func() { jdb.Close() })
	joinerOp, err := jdb.CreateUser("joiner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := jdb.SetSetting("operator_user_id", strconv.FormatInt(joinerOp.ID, 10)); err != nil {
		t.Fatal(err)
	}

	srv := &Server{database: jdb, syncClient: &SyncClient{Database: jdb}}
	return odb, jdb, tok, ownerIdent.UserID, joinerOp.ID, ownerSrv.URL, srv
}

// TestTokenJoinContact_SavesOwnerOnJoiner drives the token join across the
// owner mux and the joiner handler and asserts the joiner DB ends with exactly
// one owner contact row carrying the relayed DID (DID-first write, D-06 name
// guard seeding the `Usuario <últimos 8>` default on a fresh row), while the
// relayed response never leaks owner_did to the browser (T-22.12-12-01).
func TestTokenJoinContact_SavesOwnerOnJoiner(t *testing.T) {
	_, jdb, token, ownerDID, joinerOpID, ownerURL, s := tokenJoinFixture(t)

	body, _ := json.Marshal(map[string]interface{}{
		"token":      token,
		"tc_addr":    "",
		"tc_port":    9091,
		"server_url": ownerURL,
	})
	rec := httptest.NewRecorder()
	s.handleRemoteProjectJoinProxy(rec, reqWithUser("POST", "/api/remote-projects/preview-join", string(body), joinerOpID, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("token proxy join: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// The relayed response must NOT leak owner_did to the browser.
	var raw map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("invalid proxy response: %v (%s)", err, rec.Body.String())
	}
	if _, leaked := raw["owner_did"]; leaked {
		t.Error("proxy response leaked owner_did to the browser (T-22.12-12-01)")
	}

	// Exactly one owner contact row on the joiner DB, keyed by the relayed DID.
	contacts, err := jdb.GetContacts(joinerOpID)
	if err != nil {
		t.Fatal(err)
	}
	if len(contacts) != 1 {
		t.Fatalf("joiner DB has %d owner contact rows after token join, want exactly 1", len(contacts))
	}
	c := contacts[0]
	if c.DID != ownerDID {
		t.Errorf("joiner owner contact did = %q, want the relayed owner DID %q", c.DID, ownerDID)
	}
	// G-22.12-3-5: the joiner stores the owner's TRUE human name (relayed in
	// the accept response) on the fresh owner-contact row, not the DID-tail
	// "Usuario <tail>" default. The true name shows immediately, no refresh
	// required.
	if c.DisplayName != "María del Salón" {
		t.Errorf("joiner owner contact name = %q, want the relayed owner true name 'María del Salón'", c.DisplayName)
	}
}

// stubOwnerJoinAcceptDID is the accept stub with a caller-chosen owner DID, so
// the empty-owner_did gate case can be exercised (stubOwnerJoinAccept is fixed
// to bgAcceptOwnerDID).
func stubOwnerJoinAcceptDID(ownerDID string) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/project/join/accept", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"project_id":   77,
			"project_name": "faro",
			"username":     "syncuser",
			"password":     "syncpass",
			"warnings":     []string{},
			"owner_did":    ownerDID,
			"server_url":   "http://owner:9091",
			"tailcat_addr": "100.64.0.5:41641",
			"tailcat_port": 9091,
		})
	})
	return httptest.NewServer(mux)
}

// TestLANShare_OwnerContactSavedSynchronously (22.12-12, G-22.12-2-1, task 3):
// the joiner DB already holds the owner contact row the moment the LAN accept
// returns — while the background pull is still gated. Pre-fix the write lived
// in the background tail, so a restart between accept and tail completion lost
// the row. D-01 is preserved: only the pull stays backgrounded.
func TestLANShare_OwnerContactSavedSynchronously(t *testing.T) {
	ownerSrv := stubOwnerJoinAcceptDID(bgAcceptOwnerDID)
	defer ownerSrv.Close()

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	joinerDB, opID, h, shareID := bgAcceptFixture(t, ownerSrv, func(rp *db.RemoteProject, userID int64) (int, error) {
		entered <- struct{}{}
		<-release
		return 1, nil
	})

	rec, req := bgAcceptRequest(t, shareID, opID, "lansynccontact")
	h.handleAcceptShare(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("LAN accept: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// The owner contact row exists NOW, while the pull is still gated: the
	// write is synchronous, not tail-dependent.
	if c := bgOwnerContact(t, joinerDB, opID); c == nil {
		t.Fatal("owner contact row absent at accept 200: the write is not synchronous")
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("background pull never started")
	}

	// Release the pull so the goroutine completes (no leak) and the verify
	// stamp lands on the synchronously-written row.
	close(release)
	pollUntil(t, 10*time.Second, "background verify stamp", func() bool {
		c := bgOwnerContact(t, joinerDB, opID)
		return c != nil && c.VerifiedAt != ""
	})
}

// TestLANShare_EmptyOwnerDIDWarns (22.12-12, G-22.12-2-1, task 3): an accept
// whose owner response carries no DID (older owner) may not silently skip the
// contact write. It returns the fixed Spanish warning in the joiner response,
// records a join_warning activity row, and leaves no phantom contact row.
func TestLANShare_EmptyOwnerDIDWarns(t *testing.T) {
	ownerSrv := stubOwnerJoinAcceptDID("")
	defer ownerSrv.Close()

	// Inline tail (nil pull + nil sync client): deterministic, no goroutine.
	joinerDB, opID, h, shareID := bgAcceptFixture(t, ownerSrv, nil)

	rec, req := bgAcceptRequest(t, shareID, opID, "lanemptydid")
	h.handleAcceptShare(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("LAN accept with empty owner DID: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	warnJoined := ""
	for _, w := range resp.Warnings {
		warnJoined += w + " | "
	}
	if !strings.Contains(warnJoined, "identidad (DID)") {
		t.Errorf("warnings = %q, want the missing-owner-DID warning", resp.Warnings)
	}

	// The warning is also durable as an activity row.
	acts, err := joinerDB.GetActivity(opID, 30, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range acts {
		if a.Action == "join_warning" {
			found = true
		}
	}
	if !found {
		t.Errorf("no join_warning activity row after empty owner DID (acts=%d)", len(acts))
	}

	// No phantom contact row.
	if c := bgOwnerContact(t, joinerDB, opID); c != nil {
		t.Errorf("phantom owner contact row created despite empty owner DID: %+v", c)
	}
}
