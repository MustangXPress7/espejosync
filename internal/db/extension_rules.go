package db

import (
	"fmt"
)

// GetProjectExtensionRules returns every rule configured for a project,
// ordered by extension so the UI renders a stable chip list (D-07/D-08).
func (db *Database) GetProjectExtensionRules(projectID int64) ([]ProjectExtensionRule, error) {
	rows, err := db.conn.Query(
		`SELECT project_id, ext, rule FROM project_extension_rules
		 WHERE project_id = ? ORDER BY ext`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []ProjectExtensionRule
	for rows.Next() {
		var r ProjectExtensionRule
		if err := rows.Scan(&r.ProjectID, &r.Ext, &r.Rule); err != nil {
			continue
		}
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

// ReplaceProjectExtensionRules mirrors the authority's effective rule set for
// one project instance (hosted custodian or collaborator share). It clears the
// old set first so a removed rule on the authority also disappears here.
// Invalid extensions/rules are skipped, never stored.
func (db *Database) ReplaceProjectExtensionRules(projectID int64, rules map[string]string) error {
	if projectID <= 0 {
		return fmt.Errorf("invalid project id")
	}
	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM project_extension_rules WHERE project_id = ?`, projectID); err != nil {
		return err
	}
	for ext, rule := range rules {
		ext, nerr := NormalizeExtensionRuleExt(ext)
		if nerr != nil || !ValidExtensionRule(rule) {
			continue
		}
		if _, err := tx.Exec(
			`INSERT INTO project_extension_rules (project_id, ext, rule) VALUES (?, ?, ?)
			 ON CONFLICT(project_id, ext) DO UPDATE SET rule = excluded.rule`,
			projectID, ext, rule); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetProjectExtensionRule inserts or replaces one rule for a project's
// extension. Both fields are validated at the boundary (T-23.19-08).
func (db *Database) SetProjectExtensionRule(projectID int64, ext, rule string) error {
	if projectID <= 0 {
		return fmt.Errorf("invalid project id")
	}
	ext, err := NormalizeExtensionRuleExt(ext)
	if err != nil {
		return err
	}
	if !ValidExtensionRule(rule) {
		return fmt.Errorf("invalid extension rule")
	}
	_, err = db.conn.Exec(
		`INSERT INTO project_extension_rules (project_id, ext, rule) VALUES (?, ?, ?)
		 ON CONFLICT(project_id, ext) DO UPDATE SET rule = excluded.rule`,
		projectID, ext, rule)
	return err
}

// DeleteProjectExtensionRule removes one extension rule. A missing rule is a
// no-op so a repeated delete stays idempotent.
func (db *Database) DeleteProjectExtensionRule(projectID int64, ext string) error {
	ext, err := NormalizeExtensionRuleExt(ext)
	if err != nil {
		return err
	}
	_, err = db.conn.Exec(`DELETE FROM project_extension_rules WHERE project_id = ? AND ext = ?`, projectID, ext)
	return err
}
