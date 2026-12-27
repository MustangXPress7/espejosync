package db

import "strings"

// MarkPersistentWithKind upserts a persistent mark with the owner-chosen kind.
// auto_sync is always on: persisting a resource implies auto-syncing it to the
// collaborators (D-07/R22-04), so the boolean parameter is accepted for caller
// compatibility but unconditionally ignored â€” a caller passing false still
// stores auto_sync=1 (22-14).
func (db *Database) MarkPersistentWithKind(projectID int64, resourcePath, kind string, autoSync bool, userID int64) error {
	_, err := db.conn.Exec(
		`INSERT INTO persistent_resources (project_id, resource_path, created_by, kind, auto_sync)
		 VALUES (?, ?, ?, ?, 1)
		 ON CONFLICT(project_id, resource_path) DO UPDATE SET
			kind = excluded.kind,
			auto_sync = 1,
			created_by = excluded.created_by,
			created_at = CURRENT_TIMESTAMP`,
		projectID, resourcePath, userID, kind,
	)
	return err
}

// IsProjectFileMarked reports whether a path carries the effective
// project_file classification, including marks transported from the owner
// through the bridge (23.19-11). The decision matrix uses it so "Guardar copia"
// follows the real classification instead of the bare extension.
func (db *Database) IsProjectFileMarked(projectID int64, resourcePath string) (bool, error) {
	var count int
	err := db.conn.QueryRow(
		`SELECT COUNT(*) FROM persistent_resources
		 WHERE project_id = ? AND resource_path = ? AND kind = ?`,
		projectID, resourcePath, PersistentKindProjectFile,
	).Scan(&count)
	return count > 0, err
}

func (db *Database) UnmarkPersistent(projectID int64, resourcePath string) error {
	_, err := db.conn.Exec(
		`DELETE FROM persistent_resources WHERE project_id = ? AND resource_path = ?`,
		projectID, resourcePath,
	)
	return err
}

// IsPersistent reports whether exactly this path is marked. Whole paths only:
// a path that merely starts with a marked path is not itself marked. Prefix
// matching here would turn "protect this file" into "protect this tree", and
// combined with auto-sync it would hand a collaborator a whole subtree they
// do not own (T-22-05-02).
func (db *Database) IsPersistent(projectID int64, resourcePath string) bool {
	var count int
	db.conn.QueryRow(
		`SELECT COUNT(*) FROM persistent_resources WHERE project_id = ? AND resource_path = ?`,
		projectID, resourcePath,
	).Scan(&count)
	return count > 0
}

// ListAutoSyncPaths returns the exact stored paths the owner flagged for
// auto-sync in one project, as a plain set. No prefix expansion ever happens
// here: the delivered list is the stored marked paths, nothing inferred
// (T-22-05-03).
func (db *Database) ListAutoSyncPaths(projectID int64) ([]string, error) {
	rows, err := db.conn.Query(
		`SELECT resource_path FROM persistent_resources
		 WHERE project_id = ? AND auto_sync = 1
		 ORDER BY resource_path`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	paths := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			continue
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}

// ListPersistentKinds returns every persistent mark of one project as a
// path-to-kind map in a SINGLE query. handleList annotates each listing entry
// from this map instead of calling IsPersistent per row (F-26/D-08: an N+1 on
// every folder open). Keys are the exact stored resource_path spellings;
// callers normalize both sides once (see normalizePersistentPath) because
// IsPersistent-style exact matching would otherwise miss on a leading slash.
func (db *Database) ListPersistentKinds(projectID int64) (map[string]string, error) {
	rows, err := db.conn.Query(
		`SELECT resource_path, kind FROM persistent_resources
		 WHERE project_id = ?
		 ORDER BY resource_path`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var p, k string
		if err := rows.Scan(&p, &k); err != nil {
			continue
		}
		out[p] = k
	}
	return out, rows.Err()
}

// SyncProjectFilePaths replaces the cached set of owner-marked project_file
// paths for one remote share. The collaborator has no access to the owner's
// persistent_resources table, so the owner ships the list on every pull and we
// mirror it here. It is mirrored under BOTH ids used by this codebase: the
// local remote_projects.id (the decision matrix and the explorer consult that
// space) and the owner's project_id (the push path transports marks read by
// that id, and a custodian serves pulls by that same id). Before 23.19-fix only
// the local id was written, so an offline-authority custodian never learned the
// classification and sent an empty project_file_paths list.
func (db *Database) SyncProjectFilePaths(paths []string, projectIDs ...int64) error {
	seen := make(map[int64]bool, len(projectIDs))
	for _, projectID := range projectIDs {
		if projectID <= 0 || seen[projectID] {
			continue
		}
		seen[projectID] = true
		if _, err := db.conn.Exec(
			`DELETE FROM persistent_resources WHERE project_id = ? AND kind = ?`,
			projectID, PersistentKindProjectFile,
		); err != nil {
			return err
		}
		for _, p := range paths {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if err := db.MarkPersistentWithKind(projectID, p, PersistentKindProjectFile, true, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

// ListPersistentPaths returns the exact stored persistent paths of a project.
// Used to compute the complement (the non-persistent set) for a full
// force-push: a path with any exact persistent_resources row is excluded,
// auto_sync or not, because persistency is what force-push must not bypass
// (T-22-05-02, plan 22-13).
func (db *Database) ListPersistentPaths(projectID int64) ([]string, error) {
	rows, err := db.conn.Query(
		`SELECT resource_path FROM persistent_resources
		 WHERE project_id = ?
		 ORDER BY resource_path`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	paths := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			continue
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}

// ExtensionRule* valores canonicos para reglas de extensiÃ³n globales
// (settings.extension_rules). Se mueven aquÃ­ desde types.go tras retirar
// project_extension_rules (fase 24.21). extensionRuleDecision en
// internal/server/exclusions.go las usa para clasificar cada op de push.
const (
	ExtensionRuleInclude    = "include"
	ExtensionRuleExclude    = "exclude"
	ExtensionRulePersistent = "persistent"
	ExtensionRuleProject    = "project"
)

// ValidExtensionRule acepta los cuatro valores canÃ³nicos de reglas de
// extensiÃ³n global: include, exclude, persistent y project (fase 24.21).
func ValidExtensionRule(r string) bool {
	return r == ExtensionRuleInclude || r == ExtensionRuleExclude || r == ExtensionRulePersistent || r == ExtensionRuleProject
}
