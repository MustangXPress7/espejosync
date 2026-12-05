package server

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"espejosync/internal/db"
)

// RunDBIntegrityCheck executes the F-23-01 orphan scans against the database
// and returns a report-only result. It never modifies data.
// This is a wrapper that calls the db-level implementation.
func RunDBIntegrityCheck(database *db.Database) db.IntegrityReport {
	return database.RunIntegrityCheck()
}

// handleDBIntegrity serves the cached integrity report, re-running on ?run=1.
func (s *Server) handleDBIntegrity(w http.ResponseWriter, r *http.Request) {
	if s.lastIntegrityReport == nil {
		rep := RunDBIntegrityCheck(s.database)
		s.lastIntegrityReport = &rep
	}
	if r.URL.Query().Get("run") == "1" {
		rep := RunDBIntegrityCheck(s.database)
		s.lastIntegrityReport = &rep
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(s.lastIntegrityReport); err != nil {
		slog.Error("db-integrity: failed to encode response", "error", err)
	}
}