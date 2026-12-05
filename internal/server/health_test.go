package server

// /api/health readiness contract (22-29-gap): 200 ONLY when every subsystem
// the dashboard depends on is usable. The frontend boot poller treats a 200 as
// "start the app" and anything else as "keep the splash up", so a false green
// here is what produces a half-booted UI.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// healthBody is the decoded payload of GET /api/health.
type healthBody struct {
	Status     string `json:"status"`
	Version    string `json:"version"`
	DBOK       bool   `json:"db_ok"`
	StorageOK  bool   `json:"storage_ok"`
	NetworkOK  bool   `json:"network_ok"`
	GateOK     bool   `json:"gate_ok"`
	HTTPOK     bool   `json:"http_ok"`
	ServerMode bool   `json:"server_mode"`
}

// getHealth drives GET /api/health through the real route table (no gate
// cookie) and returns the status code plus the decoded body.
func getHealth(t *testing.T, srv *Server) (int, healthBody) {
	t.Helper()
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	var body healthBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid health JSON (%s): %v", rec.Body.String(), err)
	}
	return rec.Code, body
}

// TestHealthAllSubsystemsReady is the happy path: a fully booted server answers
// 200 with every flag true and status "ok". It also pins that the endpoint
// stays UNAUTHENTICATED — the request carries no gate cookie, which is what
// lets the splash poller run before login.
func TestHealthAllSubsystemsReady(t *testing.T) {
	srv := bootReadinessServer(t)
	srv.httpReady.Store(true) // simulate HTTP server listening

	code, body := getHealth(t, srv)
	if code != http.StatusOK {
		t.Fatalf("expected 200 on a fully booted server, got %d (body: %+v)", code, body)
	}
	if body.Status != "ok" {
		t.Errorf("expected status ok, got %q", body.Status)
	}
	if !body.DBOK || !body.StorageOK || !body.NetworkOK || !body.GateOK || !body.HTTPOK {
		t.Errorf("expected every subsystem flag true, got %+v", body)
	}
	if body.Version == "" {
		t.Error("expected the version field to be populated")
	}
}

// TestHealthDegradedSubsystems is the core of the plan's requirement: a
// partial boot must NOT return 200. Each case breaks exactly one subsystem and
// asserts 503 + status degraded + that the broken one is the false flag.
// Booting the server for each case is what makes the other three genuinely
// ready, so a false flag can only come from the break under test.
func TestHealthDegradedSubsystems(t *testing.T) {
	t.Run("storage root removed", func(t *testing.T) {
		srv := bootReadinessServer(t)
		srv.httpReady.Store(true)
		// Repoint the configured root at a path that does not exist rather
		// than deleting the live one: the network handler holds an open
		// handle on <root>/network.log, and RemoveAll on that root fails on
		// Windows. A vanished root is the same condition the probe reports.
		srv.config.Storage.RootPath = filepath.Join(t.TempDir(), "montaje-inexistente")

		code, body := getHealth(t, srv)
		if code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 when storage is gone, got %d (body: %+v)", code, body)
		}
		if body.Status != "degraded" {
			t.Errorf("expected status degraded, got %q", body.Status)
		}
		if body.StorageOK {
			t.Error("expected storage_ok=false when the storage root does not exist")
		}
		if !body.DBOK || !body.NetworkOK || !body.GateOK || !body.HTTPOK {
			t.Errorf("the other subsystems must stay true, got %+v", body)
		}
	})

	t.Run("storage root is a file", func(t *testing.T) {
		srv := bootReadinessServer(t)
		srv.httpReady.Store(true)
		// A path occupied by a regular file is the other "storage
		// inaccessible" shape: it exists, but it is not a directory.
		occupied := filepath.Join(t.TempDir(), "raiz")
		if err := os.WriteFile(occupied, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		srv.config.Storage.RootPath = occupied

		code, body := getHealth(t, srv)
		if code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 when the storage root is a file, got %d (body: %+v)", code, body)
		}
		if body.StorageOK {
			t.Error("expected storage_ok=false when the storage root is not a directory")
		}
	})

	t.Run("network handler never settled on a mode", func(t *testing.T) {
		srv := bootReadinessServer(t)
		srv.httpReady.Store(true)
		// The empty Mode is what a Server whose boot chain did not finish
		// looks like. Locking it directly keeps the test hermetic — no
		// dependency on whether this machine has a LAN interface.
		srv.network.mu.Lock()
		srv.network.status.Mode = ""
		srv.network.mu.Unlock()

		code, body := getHealth(t, srv)
		if code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 when the network handler is not ready, got %d (body: %+v)", code, body)
		}
		if body.NetworkOK {
			t.Error("expected network_ok=false with an empty network mode")
		}
		if !body.DBOK || !body.StorageOK || !body.GateOK || !body.HTTPOK {
			t.Errorf("the other subsystems must stay true, got %+v", body)
		}
	})

	t.Run("gate secret missing", func(t *testing.T) {
		srv := bootReadinessServer(t)
		srv.httpReady.Store(true)
		// Without the HMAC secret no session cookie can be signed, so every
		// gated call would bounce the user back to /gate.
		srv.gate.secret = nil

		code, body := getHealth(t, srv)
		if code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 when the gate secret is missing, got %d (body: %+v)", code, body)
		}
		if body.GateOK {
			t.Error("expected gate_ok=false when the gate secret is missing")
		}
		if !body.DBOK || !body.StorageOK || !body.NetworkOK || !body.HTTPOK {
			t.Errorf("the other subsystems must stay true, got %+v", body)
		}
	})

	t.Run("database closed", func(t *testing.T) {
		srv := bootReadinessServer(t)
		srv.httpReady.Store(true)
		// Close() instead of nilling the pointer: a nil database must not
		// panic the handler, and a closed connection is the realistic case.
		if err := srv.database.Close(); err != nil {
			t.Fatal(err)
		}

		code, body := getHealth(t, srv)
		if code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 when the database is closed, got %d (body: %+v)", code, body)
		}
		if body.DBOK {
			t.Error("expected db_ok=false on a closed database")
		}
	})
}

// TestHealthDegradedDoesNotPanic guards the nil-database branch: handleHealth is
// reachable on a partially constructed Server and must answer, not crash.
func TestHealthDegradedDoesNotPanic(t *testing.T) {
	srv := bootReadinessServer(t)
	srv.httpReady.Store(true)
	// A nil database must be answered, not dereferenced: the handler is
	// reachable while the boot chain is still assembling the Server.
	liveDB := srv.database
	srv.database = nil
	// Cleanups run LIFO, so this restore happens BEFORE bootReadinessServer's
	// own Close() cleanup — which would otherwise deref the nil pointer.
	t.Cleanup(func() { srv.database = liveDB })

	code, body := getHealth(t, srv)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on a server with nil database, got %d (body: %+v)", code, body)
	}
	if body.Status != "degraded" {
		t.Errorf("expected status degraded, got %q", body.Status)
	}
	if body.DBOK {
		t.Error("expected db_ok=false when database is nil")
	}
	// The other subsystems (storage, network, gate) remain initialized and
	// should report their actual state (true in this test setup). The health
	// endpoint reports per-subsystem truth, not an all-false sentinel.
	if !body.StorageOK || !body.NetworkOK || !body.GateOK || !body.HTTPOK {
		t.Errorf("expected other subsystems to stay true, got %+v", body)
	}
}

// TestSubsystemStateReady pins the readiness formula itself: Ready() is the
// single place that decides 200 vs 503, so the truth table lives here.
func TestSubsystemStateReady(t *testing.T) {
	cases := []struct {
		name string
		st   subsystemState
		want bool
	}{
		{"all ready", subsystemState{DB: true, Storage: true, Network: true, Gate: true, HTTP: true}, true},
		{"db down", subsystemState{Storage: true, Network: true, Gate: true, HTTP: true}, false},
		{"storage down", subsystemState{DB: true, Network: true, Gate: true, HTTP: true}, false},
		{"network down", subsystemState{DB: true, Storage: true, Gate: true, HTTP: true}, false},
		{"gate down", subsystemState{DB: true, Storage: true, Network: true, HTTP: true}, false},
		{"http down", subsystemState{DB: true, Storage: true, Network: true, Gate: true}, false},
		{"none ready", subsystemState{}, false},
	}
	for _, tc := range cases {
		if got := tc.st.Ready(); got != tc.want {
			t.Errorf("%s: Ready() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestServerModePublic verifies the public health endpoint exposes server_mode
// without requiring auth, for bidirectional G4 mode checks.
func TestServerModePublic(t *testing.T) {
	// With server_mode setting "1" -> true
	srv := bootReadinessServer(t)
	if err := srv.database.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	srv.httpReady.Store(true)

	code, body := getHealth(t, srv)
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %+v)", code, body)
	}
	if !body.ServerMode {
		t.Errorf("expected server_mode=true when setting is 1, got false")
	}

	// Without setting -> false
	srv2 := bootReadinessServer(t)
	srv2.httpReady.Store(true)

	code2, body2 := getHealth(t, srv2)
	if code2 != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %+v)", code2, body2)
	}
	if body2.ServerMode {
		t.Errorf("expected server_mode=false when setting absent, got true")
	}
}
