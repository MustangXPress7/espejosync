package server

// Phase 24 plan 02 (Q24-03): the autostart facade is proven through a real mux
// and the real gate cookie — a handler called directly can hide a 404/401
// (CLAUDE.md invariant). The registry is the source of truth, not a DB setting.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
)

// autostartTestServer boots the real mux seed with an operator so the handler's
// operator check can be exercised with a genuine gate session cookie.
func autostartTestServer(t *testing.T) *Server {
	t.Helper()
	srv := bootReadinessServer(t)
	op, err := srv.database.CreateUser("operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	return srv
}

// autostartGuardMux validates the REAL gate cookie but injects the given user
// id. GateMiddleware always injects the operator, so a non-operator principal
// can only be exercised through this seam (same pattern as capacityGateMux).
func autostartGuardMux(t *testing.T, srv *Server, userID int64) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(gateCookieName)
			if err != nil || !srv.gate.validateGateCookie(c.Value) {
				http.Error(w, `{"error":"gate locked"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, withUserID(r, userID))
		})
	}
	mux.Handle("/api/settings/autostart", guard(http.HandlerFunc(srv.handleAutostart)))
	return mux
}

func autostartRequest(mux *http.ServeMux, method, body, cookie string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/settings/autostart", strings.NewReader(body))
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// TestAutostartRouteGate locks the auth contract: 401 without a gate cookie,
// 403 for a non-operator with a real cookie, 400 on a malformed body.
func TestAutostartRouteGate(t *testing.T) {
	srv := autostartTestServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	if rec := autostartRequest(mux, "GET", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without a gate cookie, got %d (%s)", rec.Code, rec.Body.String())
	}

	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	other, err := srv.database.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	guardMux := autostartGuardMux(t, srv, other.ID)
	if rec := autostartRequest(guardMux, "POST", `{"enabled":true}`, cookie); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for a non-operator, got %d (%s)", rec.Code, rec.Body.String())
	}

	if autostartSupported() {
		if rec := autostartRequest(mux, "POST", `{"enabled":"maybe"}`, cookie); rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 on invalid body, got %d (%s)", rec.Code, rec.Body.String())
		}
	} else {
		if rec := autostartRequest(mux, "POST", `{"enabled":true}`, cookie); rec.Code != http.StatusNotImplemented {
			t.Fatalf("expected 501 when unsupported, got %d (%s)", rec.Code, rec.Body.String())
		}
	}
}

// TestAutostartToggleRoundTrip proves POST writes and GET re-reads the state
// source on every call. The registry operations are replaced by an isolated
// stand-in so the host HKCU hive is never mutated during a test run.
func TestAutostartToggleRoundTrip(t *testing.T) {
	if !autostartSupported() {
		t.Skip("autostart is not supported on this host")
	}
	srv := autostartTestServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	origRead, origEnable, origDisable := autostartRead, autostartEnable, autostartDisable
	defer func() {
		autostartRead, autostartEnable, autostartDisable = origRead, origEnable, origDisable
	}()
	fakeEnabled, fakeCommand := false, ""
	autostartRead = func() (bool, string) { return fakeEnabled, fakeCommand }
	autostartEnable = func() error {
		fakeEnabled = true
		fakeCommand = autostartCommand(`C:\Program Files\EspejoSync\espejosync.exe`)
		return nil
	}
	autostartDisable = func() error {
		fakeEnabled, fakeCommand = false, ""
		return nil
	}

	if rec := autostartRequest(mux, "POST", `{"enabled":true}`, cookie); rec.Code != http.StatusOK {
		t.Fatalf("POST enabled: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec := autostartRequest(mux, "GET", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var body struct {
		Enabled bool   `json:"enabled"`
		Command string `json:"command"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Enabled || !strings.Contains(body.Command, `--minimized`) {
		t.Fatalf("GET must report the written registry state, got %+v", body)
	}

	if rec := autostartRequest(mux, "POST", `{"enabled":false}`, cookie); rec.Code != http.StatusOK {
		t.Fatalf("POST disabled: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = autostartRequest(mux, "GET", "", cookie)
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Enabled || body.Command != "" {
		t.Fatalf("GET must report autostart off after delete, got %+v", body)
	}
}

// TestAutostartCommandIsDeadMount pins WR-04 (24.16 review): a persisted
// autostart command pointing at an ephemeral /tmp/.mount… mount (written
// by a pre-24.16 unit) must be recognised as dead so the readers report
// honest "disabled" instead of a false enabled; real installs (AppImage
// file, flat binary, Windows exe) are never flagged.
func TestAutostartCommandIsDeadMount(t *testing.T) {
	cases := []struct {
		name    string
		command string
		want    bool
	}{
		{"pre-24.16 linux mount unit", "/tmp/.mountEspejoSyncAbC123/usr/bin/espejosync --minimized", true},
		{"quoted mount path", `"/tmp/.mountEspejoSyncAbC123/espejosync" --minimized`, true},
		{"real AppImage file", "/opt/EspejoSync.AppImage --minimized", false},
		{"flat binary", "/home/user/espejosync/espejosync --minimized", false},
		{"windows exe", `C:\Program Files\EspejoSync\espejosync.exe --minimized`, false},
		{"empty command", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := autostartCommandIsDeadMount(tc.command); got != tc.want {
				t.Errorf("autostartCommandIsDeadMount(%q) = %v, want %v", tc.command, got, tc.want)
			}
		})
	}
}

// TestAutostartExecutableAppImage locks the AppImage seam (24.16-04,
// T-24.16-06): under an AppImage, os.Executable() is the ephemeral FUSE mount
// (/tmp/.mount…) which dies when the app closes, so an autostart unit written
// with it is broken after logout/login. With $APPIMAGE set the seam must
// return the real .AppImage file; without it, it must behave exactly as
// os.Executable() always did (flat tar.gz / Windows beside-exe). This file has
// no build tags on purpose: the case runs on any host, unlike the
// linux-only autostart_linux_test.go regression.
func TestAutostartExecutableAppImage(t *testing.T) {
	t.Setenv("APPIMAGE", "/opt/EspejoSync.AppImage")
	got, err := autostartExecutable()
	if err != nil {
		t.Fatalf("with APPIMAGE set: unexpected error: %v", err)
	}
	if got != "/opt/EspejoSync.AppImage" {
		t.Fatalf("with APPIMAGE set: expected the .AppImage file, got %q", got)
	}

	t.Setenv("APPIMAGE", "")
	got, err = autostartExecutable()
	if err != nil {
		t.Fatalf("without APPIMAGE: unexpected error: %v", err)
	}
	want, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable(): %v", err)
	}
	if got != want {
		t.Fatalf("without APPIMAGE: expected os.Executable() %q, got %q", want, got)
	}
}
