package server

import (
	"encoding/json"
	"net/http"
	"os"
)

// Build information. Overridable via ldflags:
//
//	go build -ldflags "-X espejosync/internal/server.Version=v2.1.0 -X espejosync/internal/server.Commit=abc123"
var (
	Version   = "beta 0.2.5"
	Commit    = "none"
	BuildDate = "unknown"
)

func writeJSON(w http.ResponseWriter, status int, payload map[string]interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}

// subsystemState is the per-subsystem verdict behind /api/health. Field names
// are the wire contract the frontend boot poller reads (see app.js
// waitForBackendReady): it treats a 200 as "every field true" and never shows
// the splash once the request succeeds, so the individual booleans exist for
// diagnostics and for the tests, not for client branching.
type subsystemState struct {
	DB      bool `json:"db_ok"`
	Storage bool `json:"storage_ok"`
	Network bool `json:"network_ok"`
	Gate    bool `json:"gate_ok"`
	HTTP    bool `json:"http_ok"`
}

// Ready reports whether every subsystem is usable, which is exactly the
// condition for returning 200.
func (st subsystemState) Ready() bool {
	return st.DB && st.Storage && st.Network && st.Gate && st.HTTP
}

// checkSubsystems probes the four subsystems the UI depends on before its first
// successful fetch. Each probe is cheap and side-effect free:
//   - DB: a Ping on the existing connection.
//   - Storage: the root must exist and be a directory (New already created it;
//     a later removal or a remounted volume is what this catches).
//   - Network: the handler must have settled on a mode. New() always ends on
//     EnableLANInternal or a tunnel, so an empty Mode means the boot chain did
//     not finish.
//   - Gate: the HMAC secret must be loaded â€” without it no session cookie can
//     be signed and every gated call would bounce to /gate.
func (s *Server) checkSubsystems() subsystemState {
	st := subsystemState{}

	if s.database != nil {
		st.DB = s.database.Ping() == nil
	}

	if root := s.config.Storage.RootPath; root != "" {
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			st.Storage = true
		}
	}

	if s.network != nil && s.network.GetStatus().Mode != "" {
		st.Network = true
	}

	if s.gate != nil && len(s.gate.secret) > 0 {
		st.Gate = true
	}

	// HTTP: the server must be actively listening and accepting connections.
	// This is set to true in Start() just before ListenAndServe is called.
	st.HTTP = s.httpReady.Load()

	return st
}

// handleHealth reports readiness across every subsystem the dashboard needs.
// Intentionally unauthenticated: it exposes no user data â€” only booleans about
// whether subsystems are up, plus the build version.
//
// 200 means ALL of them are ready; anything else is 503 with status=degraded
// and the per-subsystem flags. That is the contract the frontend boot poller
// needs: it may not start rendering the app on a partial boot.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	st := s.checkSubsystems()
	status := "ok"
	httpStatus := http.StatusOK
	if !st.Ready() {
		status = "degraded"
		httpStatus = http.StatusServiceUnavailable
	}
	writeJSON(w, httpStatus, map[string]interface{}{
		"status":      status,
		"version":     Version,
		"db_ok":       st.DB,
		"storage_ok":  st.Storage,
		"network_ok":  st.Network,
		"gate_ok":     st.Gate,
		"http_ok":     st.HTTP,
		"server_mode": IsServerMode(s.database),
	})
}

// handleVersion reports build metadata. Unauthenticated by design so that
// monitoring probes and peers can identify the instance without credentials.
func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"version":    Version,
		"commit":     Commit,
		"build_date": BuildDate,
	})
}
