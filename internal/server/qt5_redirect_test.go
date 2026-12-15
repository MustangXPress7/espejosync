package server

// qt5: POST /api/contacts and POST /api/network?action=... must execute their
// handler effect end-to-end (real mux, real gate cookie, redirect-following
// client). Before the fix Go ServeMux answered the bare roots with a 301 to
// the trailing-slash subtree, which a redirect-following client degrades to a
// GET 200 — a false success that never ran the POST (INV-12/13). These tests
// assert EFFECTS (DB row, stored setting, honest 410), not just 200.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// qt5RedirectServer boots the real mux behind httptest.NewServer with a real
// gate cookie for the operator, plus a peer user a contact can point at.
func qt5RedirectServer(t *testing.T) (srv *Server, baseURL, cookie string, operatorID, peerID int64) {
	t.Helper()
	srv = autostartTestServer(t)
	opStr, err := srv.database.GetSetting("operator_user_id")
	if err != nil {
		t.Fatal(err)
	}
	opID, err := strconv.ParseInt(strings.TrimSpace(opStr), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	operatorID = opID

	peer, err := srv.database.CreateUser("qt5peer", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	peerID = peer.ID

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	cookie, err = srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	return srv, ts.URL, cookie, operatorID, peerID
}

func qt5Post(t *testing.T, url, cookie, body string) (int, string) {
	t.Helper()
	client := &http.Client{} // default: follows redirects (the browser case)
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestQt5RedirectPostContactsCreatesRow(t *testing.T) {
	srv, baseURL, cookie, operatorID, peerID := qt5RedirectServer(t)

	body, _ := json.Marshal(map[string]interface{}{
		"remote_user_id": peerID,
		"display_name":   "Qt5 Peer",
	})
	code, respBody := qt5Post(t, baseURL+"/api/contacts", cookie, string(body))
	if code != http.StatusCreated {
		t.Fatalf("POST /api/contacts (bare root, redirect-following client): status = %d, want 201 (body: %s)", code, respBody)
	}

	contacts, err := srv.database.GetContacts(operatorID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range contacts {
		if c.RemoteUserID == peerID && c.DisplayName == "Qt5 Peer" {
			found = true
		}
	}
	if !found {
		t.Fatalf("POST effect missing: no contact row for remote_user_id=%d after POST (body: %s)", peerID, respBody)
	}
}

func TestQt5RedirectPostNetworkSetServerModeEffect(t *testing.T) {
	srv, baseURL, cookie, _, _ := qt5RedirectServer(t)
	if err := srv.database.SetSetting("server_mode", "0"); err != nil {
		t.Fatal(err)
	}

	code, respBody := qt5Post(t, baseURL+"/api/network?action=set_server_mode", cookie, `{"enabled":true}`)
	if code != http.StatusOK {
		t.Fatalf("POST /api/network?action=set_server_mode (bare root): status = %d, want 200 (body: %s)", code, respBody)
	}
	got, err := srv.database.GetSetting("server_mode")
	if err != nil {
		t.Fatal(err)
	}
	if got != "1" {
		t.Fatalf("POST effect missing: stored server_mode = %q, want \"1\" (body: %s)", got, respBody)
	}
}

func TestQt5RedirectPostNetworkRetiredAction410(t *testing.T) {
	_, baseURL, cookie, _, _ := qt5RedirectServer(t)

	code, respBody := qt5Post(t, baseURL+"/api/network?action=frp", cookie, `{}`)
	if code != http.StatusGone {
		t.Fatalf("retired action via bare root: status = %d, want honest 410 (body: %s)", code, respBody)
	}
	if strings.Contains(respBody, `"error"`) == false {
		t.Fatalf("410 body must carry an honest error, got: %s", respBody)
	}
}
