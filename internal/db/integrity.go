// Package db provides integrity checking utilities for the database.
package db

import (
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// IntegrityFinding represents a single finding from the DB integrity check (F-23-01).
type IntegrityFinding struct {
	Table  string `json:"table"`
	Kind   string `json:"kind"`
	ID     int64  `json:"id"`
	Detail string `json:"detail"`
}

// IntegrityReport is the result of a DB integrity check run.
// Report-only: never auto-repairs, only logs and caches findings.
type IntegrityReport struct {
	RunAt    time.Time          `json:"run_at"`
	Findings []IntegrityFinding `json:"findings"`
}

// HasFindings reports whether the report contains any findings.
func (r IntegrityReport) HasFindings() bool { return len(r.Findings) > 0 }

// RunIntegrityCheck executes the F-23-01 orphan scans against the database
// and returns a report-only result. It never modifies data.
func (db *Database) RunIntegrityCheck() IntegrityReport {
	rep := IntegrityReport{RunAt: time.Now().UTC()}

	if db == nil {
		return rep
	}

	// 24.15-09 (point 2, 13/12+14/12 evidence): hosted-namespace rows are
	// NOT orphans. On a custodian, handleAcceptShare / auto-host writes
	// remote_projects, project_members, incoming_shares and bridge_state
	// rows keyed by the OWNER's project id, with NO local projects row —
	// the synthetic hosted model (handlePull synthesizes OwnerID=0 for
	// exactly this reason). Creating a local projects row to silence the
	// checker was rejected: it would flip the hosted classification and
	// collide with the owner's namespace (24.15-06). The checker is
	// therefore namespace-aware: project_ids bound to a hosted owner
	// (settings hosted_owner_did:<id>, or an approved remote owner
	// member) are excluded from the project_id orphan scans below.
	// Genuinely unbound orphans are still flagged. Migration-free: no
	// data changes; existing hosted rows remain valid as written.
	hostedBound := hostedBoundProjectIDs(db)

	// remote_projects cuyo project_id no existe en projects
	rep.Findings = append(rep.Findings, scanProjectOrphans(db,
		`SELECT id, project_id FROM remote_projects WHERE project_id NOT IN (SELECT id FROM projects)`,
		hostedBound,
		"remote_projects", "orphan_remote_project", "project_id inexistente")...)

	// project_members con project_id inexistente
	rep.Findings = append(rep.Findings, scanProjectOrphans(db,
		`SELECT id, project_id FROM project_members WHERE project_id NOT IN (SELECT id FROM projects)`,
		hostedBound,
		"project_members", "orphan_member", "project_id inexistente")...)

	// incoming_changes con remote_project_id inexistente (canonical: parking source)
	if tableExists(db, "parking") {
		rep.Findings = append(rep.Findings, scanOrphans(db,
			`SELECT id FROM parking WHERE source = 'incoming_changes' AND remote_project_id NOT IN (SELECT id FROM remote_projects)`,
			"parking", "orphan_incoming", "remote_project_id inexistente")...)
	}

	// pending_changes con project_id inexistente (canonical: parking source)
	if tableExists(db, "parking") {
		rep.Findings = append(rep.Findings, scanOrphans(db,
			`SELECT id FROM parking WHERE source = 'pending_changes' AND project_id NOT IN (SELECT id FROM projects)`,
			"parking", "orphan_pending", "project_id inexistente")...)
	}

	// bridge_state con project_id o remote_project_id inexistente
	if tableExists(db, "bridge_state") {
		rep.Findings = append(rep.Findings, scanProjectOrphans(db,
			`SELECT id, project_id FROM bridge_state WHERE project_id NOT IN (SELECT id FROM projects)`,
			hostedBound,
			"bridge_state", "orphan_bridge", "project_id inexistente")...)
		if columnExists(db, "bridge_state", "remote_project_id") {
			rep.Findings = append(rep.Findings, scanOrphans(db,
				`SELECT id FROM bridge_state WHERE remote_project_id IS NOT NULL AND remote_project_id NOT IN (SELECT id FROM remote_projects)`,
				"bridge_state", "orphan_bridge", "remote_project_id inexistente")...)
		}
	}

	// project_invites huérfanos
	if tableExists(db, "project_invites") {
		rep.Findings = append(rep.Findings, scanProjectOrphans(db,
			`SELECT id, project_id FROM project_invites WHERE project_id NOT IN (SELECT id FROM projects)`,
			hostedBound,
			"project_invites", "orphan_invite", "project_id inexistente")...)
	}

	// incoming_shares huérfanos. project_id=0 es la solicitud de contacto (un
	// handshake sin proyecto) y no es un huérfano.
	if tableExists(db, "incoming_shares") {
		rep.Findings = append(rep.Findings, scanProjectOrphans(db,
			`SELECT id, project_id FROM incoming_shares WHERE project_id <> 0 AND project_id NOT IN (SELECT id FROM projects)`,
			hostedBound,
			"incoming_shares", "orphan_invite", "project_id inexistente")...)
	}

	// contacts con remote_user_id inexistente (best-effort). Los contactos por
	// DID llevan un placeholder negativo a propósito (no conocen el id local del
	// peer): solo los ids positivos pueden ser huérfanos.
	if tableExists(db, "contacts") && columnExists(db, "contacts", "remote_user_id") {
		rep.Findings = append(rep.Findings, scanOrphans(db,
			`SELECT id FROM contacts WHERE remote_user_id > 0 AND remote_user_id NOT IN (SELECT id FROM users)`,
			"contacts", "orphan_contact", "remote_user_id inexistente")...)
	}

	// remote_projects con revoked_at NULL pero proyecto borrado en el otro extremo
	rep.Findings = append(rep.Findings, scanProjectOrphans(db,
		`SELECT id, project_id FROM remote_projects WHERE revoked_at IS NULL AND project_id NOT IN (SELECT id FROM projects)`,
		hostedBound,
		"remote_projects", "revoked_missing_project", "revoked_at nulo y project_id inexistente")...)

	if rep.HasFindings() {
		slog.Warn("db-integrity: hallazgos", "count", len(rep.Findings))
	} else {
		slog.Info("db-integrity: sin hallazgos")
	}
	return rep
}

// tableExists reports whether a table exists in the SQLite database.
func tableExists(database *Database, name string) bool {
	var count int
	err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&count)
	return err == nil && count > 0
}

// columnExists reports whether a column exists in a table.
func columnExists(database *Database, table, column string) bool {
	var count int
	err := database.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('` + table + `') WHERE name='` + column + `'`).Scan(&count)
	return err == nil && count > 0
}

// hostedBoundProjectIDs returns the set of project_ids bound to a hosted
// owner: settings keys hosted_owner_did:<id> with a non-empty value, plus
// project_ids with an approved remote owner member. These ids live in the
// OWNER's namespace on a custodian (no local projects row by design), so
// the project_id orphan scans must skip them. Best-effort: missing tables
// simply contribute nothing.
// queryLocalProjectIDsForGlobal maps a global project identity to the local
// project ids that carry it (both owned and remote rows). Best-effort: tables
// or columns missing on an older schema contribute nothing.
func (database *Database) queryLocalProjectIDsForGlobal(globalID string) []int64 {
	var out []int64
	for _, q := range []string{
		`SELECT id FROM projects WHERE global_id = ?`,
		`SELECT project_id FROM remote_projects WHERE global_project_id = ?`,
	} {
		rows, err := database.Query(q, globalID)
		if err != nil {
			continue
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err == nil && id > 0 {
				out = append(out, id)
			}
		}
		rows.Close()
	}
	return out
}

func hostedBoundProjectIDs(database *Database) map[int64]bool {
	bound := make(map[int64]bool)
	if tableExists(database, "settings") {
		rows, err := database.Query(`SELECT key, value FROM settings WHERE key LIKE 'hosted_owner_did:%'`)
		if err == nil {
			type globalBinding struct{ key, value string }
			var globals []globalBinding
			for rows.Next() {
				var key, value string
				if err := rows.Scan(&key, &value); err != nil || strings.TrimSpace(value) == "" {
					continue
				}
				suffix := strings.TrimPrefix(key, "hosted_owner_did:")
				id, perr := strconv.ParseInt(suffix, 10, 64)
				if perr == nil && id > 0 {
					bound[id] = true
					continue
				}
				// Global-keyed binding: resolve it to the local project ids it
				// owns so orphan scans still skip the owner namespace (T-24.15-22).
				if suffix != "" {
					globals = append(globals, globalBinding{key: suffix, value: value})
				}
			}
			rows.Close()
			for _, g := range globals {
				for _, row := range database.queryLocalProjectIDsForGlobal(g.key) {
					bound[row] = true
				}
			}
		}
	}
	if tableExists(database, "remote_project_members") {
		rows, err := database.Query(`SELECT DISTINCT project_id FROM remote_project_members WHERE role = 'owner' AND status = 'approved' AND did IS NOT NULL AND did != ''`)
		if err == nil {
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err == nil && id > 0 {
					bound[id] = true
				}
			}
			rows.Close()
		}
	}
	return bound
}

// scanProjectOrphans runs a SELECT id, project_id orphan query, skipping
// rows whose project_id is hosted-bound (owner namespace, no local row).
func scanProjectOrphans(database *Database, query string, hostedBound map[int64]bool, table, kind, detail string) []IntegrityFinding {
	var findings []IntegrityFinding
	rows, err := database.Query(query)
	if err != nil {
		slog.Debug("db-integrity: query skipped", "query", query, "error", err)
		return findings
	}
	defer rows.Close()
	for rows.Next() {
		var id, projectID int64
		if err := rows.Scan(&id, &projectID); err != nil {
			continue
		}
		if hostedBound[projectID] {
			continue
		}
		findings = append(findings, IntegrityFinding{
			Table:  table,
			Kind:   kind,
			ID:     id,
			Detail: detail,
		})
	}
	return findings
}

// scanOrphans runs an orphan query and appends findings to the report.
func scanOrphans(database *Database, query string, table, kind, detail string) []IntegrityFinding {
	var findings []IntegrityFinding
	rows, err := database.Query(query)
	if err != nil {
		slog.Debug("db-integrity: query skipped", "query", query, "error", err)
		return findings
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			findings = append(findings, IntegrityFinding{
				Table:  table,
				Kind:   kind,
				ID:     id,
				Detail: detail,
			})
		}
	}
	return findings
}