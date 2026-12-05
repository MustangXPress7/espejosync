package server

// Background accept-pull with gated pull-status route (22.12-01, D-01,
// F-UAT-16/F-UAT-01): handleAcceptShare persists share-accepted state and
// returns 200 immediately while the pull, the verify stamp, and the owner
// contact row complete in a goroutine keyed by the remote-project id. The
// pull-status route is mux-registered with gateMW and mirrors the
// push/status shape with phase pull (T-22.12-02, F-UAT-14 lesson: every
// assertion on new or changed routes goes through the mux).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

const bgAcceptOwnerDID = "did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// stubOwnerJoinAccept serves a canned join/accept 200 carrying the owner DID
// plus the tunnel triple, so the joiner side can run without a live owner.
func stubOwnerJoinAccept() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/project/join/accept", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"project_id":   77,
			"project_name": "faro",
			"username":     "syncuser",
			"password":     "syncpass",
			"warnings":     []string{},
			"owner_did":    bgAcceptOwnerDID,
			"server_url":   "http://owner:9091",
			"tailcat_addr": "100.64.0.5:41641",
			"tailcat_port": 9091,
		})
	})
	return httptest.NewServer(mux)
}

// bgAcceptFixture builds a joiner DB with an operator plus one pending
// incoming share pointing at the stub owner, and a NetworkHandler whose pull
// is gated by the caller (nil in production).
func bgAcceptFixture(t *testing.T, ownerSrv *httptest.Server, pull func(rp *db.RemoteProject, userID int64) (int, error)) (*db.Database, int64, *NetworkHandler, int64) {
	t.Helper()
	joinerDB := newTestDB(t)
	t.Cleanup(func() { joinerDB.Close() })
	op, err := joinerDB.CreateUser("joiner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := joinerDB.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	share, err := joinerDB.CreateIncomingShare("bgtoken", "OwnerPC", ownerSrv.URL, 77, "faro", "/", "rw", time.Now().Add(30*time.Minute), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	h := &NetworkHandler{database: joinerDB, testPullChanges: pull}
	return joinerDB, op.ID, h, share.ID
}

func bgAcceptRequest(t *testing.T, shareID int64, userID int64, dirName string) (*httptest.ResponseRecorder, *http.Request) {
	t.Helper()
	raw, _ := json.Marshal(map[string]interface{}{
		"share_id":   shareID,
		"local_path": mustAcceptDir(t, dirName),
	})
	req := reqWithUser("POST", "/api/network/shares/accept", string(raw), userID, "application/json")
	return httptest.NewRecorder(), req
}

func pollUntil(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func bgOwnerContact(t *testing.T, d *db.Database, opID int64) *db.Contact {
	t.Helper()
	contacts, err := d.GetContacts(opID)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range contacts {
		if c.DID == bgAcceptOwnerDID {
			return &contacts[i]
		}
	}
	return nil
}

// TestAcceptShare_Returns200WhilePullBlocked: the accept returns 200 with a
// never-null warnings array and the owner DID while the pull is still gated;
// after the gate releases, the verify stamp lands and the owner contact row
// carries the tunnel triple.
func TestAcceptShare_Returns200WhilePullBlocked(t *testing.T) {
	ownerSrv := stubOwnerJoinAccept()
	defer ownerSrv.Close()

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	done := make(chan struct{})
	joinerDB, opID, h, shareID := bgAcceptFixture(t, ownerSrv, func(rp *db.RemoteProject, userID int64) (int, error) {
		entered <- struct{}{}
		<-release
		close(done)
		return 3, nil
	})

	rec, req := bgAcceptRequest(t, shareID, opID, "bgaccept")
	h.handleAcceptShare(rec, req)

	// The 200 is already recorded while the pull is still gated.
	if rec.Code != http.StatusOK {
		t.Fatalf("shares/accept: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		Message   string   `json:"message"`
		ProjectID int64    `json:"project_id"`
		Warnings  []string `json:"warnings"`
		OwnerDID  string   `json:"owner_did"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid accept JSON: %v (%s)", err, rec.Body.String())
	}
	if resp.Warnings == nil {
		t.Error("accept warnings must be an array, never null")
	}
	if resp.OwnerDID != bgAcceptOwnerDID {
		t.Errorf("accept owner_did = %q, want %q", resp.OwnerDID, bgAcceptOwnerDID)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("background pull never started")
	}
	select {
	case <-done:
		t.Fatal("pull finished before the gate released: the 200 waited for it")
	default:
	}

	// Share-accepted state persisted synchronously with the 200.
	share, err := joinerDB.GetIncomingShare(shareID)
	if err != nil {
		t.Fatal(err)
	}
	if share.Status != "accepted" {
		t.Errorf("share status = %q, want accepted at 200 time", share.Status)
	}

	close(release)
	pollUntil(t, 10*time.Second, "background tail (stamp + owner row)", func() bool {
		c := bgOwnerContact(t, joinerDB, opID)
		return c != nil && c.VerifiedAt != ""
	})
	c := bgOwnerContact(t, joinerDB, opID)
	if c == nil {
		t.Fatal("owner row missing after background tail")
	}
	if c.TailcatAddr != "100.64.0.5:41641" {
		t.Errorf("owner row tailcat_addr = %q, want 100.64.0.5:41641", c.TailcatAddr)
	}
	// D-08: server_url now contains metadata "share_id:<id>|origen:invitacion|fecha:<iso>"
	if c.ServerURL == "" || !strings.HasPrefix(c.ServerURL, "share_id:") || !strings.Contains(c.ServerURL, "origen:invitacion") || !strings.Contains(c.ServerURL, "fecha:") {
		t.Errorf("owner row server_url missing D-08 metadata: %q", c.ServerURL)
	}
	if c.DisplayName != "OwnerPC" {
		t.Errorf("owner row display_name = %q, want share from_name OwnerPC", c.DisplayName)
	}
}

// TestAcceptShare_BackgroundPullFailureKeeps200: a failing pull never fails
// the already-returned accept; the verify stamp is skipped, the owner row
// still lands, and a Spanish activity row records the failure.
func TestAcceptShare_BackgroundPullFailureKeeps200(t *testing.T) {
	ownerSrv := stubOwnerJoinAccept()
	defer ownerSrv.Close()

	joinerDB, opID, h, shareID := bgAcceptFixture(t, ownerSrv, func(rp *db.RemoteProject, userID int64) (int, error) {
		return 0, fmt.Errorf("boom")
	})

	rec, req := bgAcceptRequest(t, shareID, opID, "bgacceptfail")
	h.handleAcceptShare(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("shares/accept: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	pollUntil(t, 10*time.Second, "background failure activity row", func() bool {
		acts, err := joinerDB.GetActivity(opID, 20, 0)
		if err != nil {
			return false
		}
		for _, a := range acts {
			if a.Action == "sync_pull_failed" {
				return true
			}
		}
		return false
	})

	// The owner row still lands (upsert is not gated on pull success) but
	// the verify stamp is skipped: a failed pull is no authenticated
	// exchange.
	pollUntil(t, 10*time.Second, "owner row after failed pull", func() bool {
		return bgOwnerContact(t, joinerDB, opID) != nil
	})
	if c := bgOwnerContact(t, joinerDB, opID); c.VerifiedAt != "" {
		t.Errorf("failed pull stamped verified_at = %q, want empty", c.VerifiedAt)
	}
}

// TestPullStatusRoute_MuxGated: the new route is mux-registered behind
// gateMW (401 without cookie, T-22.12-02) and mirrors the push/status shape
// with phase pull — push-phase entries read inactive here.
func TestPullStatusRoute_MuxGated(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	get := func(id string, cookieVal string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/remote-projects/pull/status?id="+id, nil)
		if cookieVal != "" {
			req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// No cookie → 401 with the real gateMW contract (readiness_test shape).
	rec := get("1", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("pull/status without cookie: expected 401, got %d (%s)", rec.Code, rec.Body.String())
	}

	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	// No transfer → inactive.
	rec = get("910001", cookieVal)
	var idle struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &idle); err != nil {
		t.Fatalf("invalid pull/status JSON: %v (%s)", err, rec.Body.String())
	}
	if rec.Code != http.StatusOK || idle.Active {
		t.Errorf("idle pull/status = %d active=%v, want 200 active=false", rec.Code, idle.Active)
	}

	// In-flight pull → active with phase pull.
	ReportTransfer(910001, "pull", "http", 50, 100)
	defer ClearTransfer(910001)
	rec = get("910001", cookieVal)
	var live struct {
		Active bool   `json:"active"`
		Phase  string `json:"phase"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &live); err != nil {
		t.Fatalf("invalid pull/status JSON: %v (%s)", err, rec.Body.String())
	}
	if !live.Active || live.Phase != "pull" {
		t.Errorf("pull/status = active=%v phase=%q, want active=true phase=pull", live.Active, live.Phase)
	}

	// Push-phase entry for another id reads inactive on the pull route.
	ReportTransfer(910002, "push", "http", 1, 2)
	defer ClearTransfer(910002)
	rec = get("910002", cookieVal)
	if err := json.Unmarshal(rec.Body.Bytes(), &idle); err != nil {
		t.Fatalf("invalid pull/status JSON: %v (%s)", err, rec.Body.String())
	}
	if idle.Active {
		t.Error("pull/status reported active for a push-phase entry, want inactive")
	}

	// Method + id contract mirrors the push/status handler.
	req := httptest.NewRequest("POST", "/api/remote-projects/pull/status?id=910001", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST pull/status: expected 405, got %d", rec.Code)
	}
	rec = get("notanid", cookieVal)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("pull/status bad id: expected 400, got %d", rec.Code)
	}
}
