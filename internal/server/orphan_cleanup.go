package server

import (
	"log/slog"
	"strconv"
	"time"
)

// Orphan remote-project cleanup (22.6-B3).
//
// A remote project whose name never arrived used to sit in the dashboard
// forever as a card with a bare IP on it — nothing to tell the user what it
// is, nothing that made it go away. Two mechanisms close that, and they are
// deliberately not the same one:
//
//   - A row that can still be understood gets UNDERSTOOD. The owner states the
//     project name in both sync responses and SyncClient.repairRemoteProjectName
//     fills the blank in on the next sync. Nothing is deleted; the user keeps
//     the project they joined.
//
//   - A row that cannot be understood is REMOVED. No name, no local folder,
//     never a single manifest byte: a leftover of a join that never completed.
//     There is no content behind it to lose, so the startup+daily sweep purges
//     it through the same PurgeRemoteProject transaction the "Quitar" button
//     uses (22.6-B2) so no inbox/download/bridge residue survives.
//
// The scope is always PurgeScopeWorkspace: even for a row we are certain about,
// the user's files on disk are never touched by an unattended sweep.
//
// The daily cadence matters less than the startup pass — a machine that was
// switched off for a week comes back with the same orphans it left behind.

// OrphanPurgeInterval is how often unreachable remote-project rows are swept.
const OrphanPurgeInterval = 24 * time.Hour

// OrphanPurgeLoop sweeps orphan remote projects at startup and once a day
// after. It takes the Server rather than the Database because the purge is the
// same shared code path as the user-driven removal, and because a pull in
// flight on the row must be respected.
func (s *Server) OrphanPurgeLoop() {
	s.runOrphanPurge()
	ticker := time.NewTicker(OrphanPurgeInterval)
	defer ticker.Stop()
	for range ticker.C {
		s.runOrphanPurge()
	}
}

func (s *Server) runOrphanPurge() {
	if s.database == nil {
		return
	}
	orphans, err := s.database.ListOrphanRemoteProjects()
	if err != nil {
		slog.Warn("orphan-purge: could not list orphan remote projects", "error", err)
		return
	}
	for i := range orphans {
		rp := &orphans[i]
		// A pull landing right now would re-create everything we are about to
		// remove. Same guard as the DELETE endpoint: skip, and try next sweep.
		if !s.syncClient.beginPull(int64(rp.ID)) {
			slog.Debug("orphan-purge: project is downloading, leaving it alone", "rp_id", rp.ID)
			continue
		}
		purge, err := s.purgeRemoteProject(rp, PurgeScopeWorkspace)
		s.syncClient.endPull(int64(rp.ID))
		if err != nil {
			slog.Warn("orphan-purge: could not purge orphan remote project",
				"rp_id", rp.ID, "server", rp.ServerURL, "error", err)
			continue
		}
		clearTransferKeyed(int64(rp.ID), strconv.FormatInt(int64(rp.ID), 10))
		slog.Info("orphan-purge: removed a remote project left unnamed by a failed join",
			"rp_id", rp.ID, "server", rp.ServerURL, "rows", purge.Rows.Total())
	}
}
