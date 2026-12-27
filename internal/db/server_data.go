package db

import (
	"database/sql"
	"fmt"
)

// DeleteAllRemoteProjects purges every remote project (and its dependent rows)
// reusing PurgeRemoteProject. Returns on first error.
func (db *Database) DeleteAllRemoteProjects() error {
	rps, err := db.ListRemoteProjects()
	if err != nil {
		return err
	}
	for i := range rps {
		rp := rps[i]
		if _, err := db.PurgeRemoteProject(&rp); err != nil {
			return err
		}
	}
	return nil
}

// DeleteHostedProjects removes projects (and their members/invites) owned by
// operatorID. Used by instance reset to drop hosted projects.
func (db *Database) DeleteHostedProjects(operatorID int64) error {
	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM project_members WHERE project_id IN (SELECT id FROM projects WHERE owner_id = ?)`, operatorID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM project_invites WHERE project_id IN (SELECT id FROM projects WHERE owner_id = ?)`, operatorID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM projects WHERE owner_id = ?`, operatorID); err != nil {
		return err
	}
	return tx.Commit()
}

// deleteServerSettingsTx removes server-mode-related settings inside an open
// transaction (server_mode, server_data_dir, sync_toast_silenced, headless
// mode, log config including log_retention_days). Contacts, identity,
// operator id and any other setting are preserved. Intended to be reused by
// ResetInstanceData within the same transaction.
func deleteServerSettingsTx(tx *sql.Tx) error {
	keys := []string{
		"server_mode", "server_data_dir", "sync_toast_silenced",
		"headless_mode",
		"log_level", "log_format", "log_max_size", "log_max_backups", "log_max_age", "log_retention",
		"log_retention_days",
	}
	for _, k := range keys {
		if _, err := tx.Exec(`DELETE FROM settings WHERE key = ?`, k); err != nil {
			return fmt.Errorf("borrar setting %q: %w", k, err)
		}
	}
	return nil
}

// DeleteServerSettings removes server-mode-related settings (server_mode,
// server_data_dir, sync_toast_silenced, log config including
// log_retention_days). Contacts, identity and operator id are preserved.
func (db *Database) DeleteServerSettings() error {
	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := deleteServerSettingsTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetInstanceData reverts the instance to client mode: it purges remote
// projects and their dependents, bridge state, hosted (operator-owned)
// projects and their members/invites/exclusions/pending changes / persistent
// resources / force push intents, and server settings (including
// log_retention_days), then re-seeds server_mode=0 — all in a single
// transaction so an intermediate failure rolls the whole reset back.
// Contacts, users, operator_user_id and any non-server setting are preserved.
func (db *Database) ResetInstanceData(operatorID int64) error {
	return db.WithTx(func(tx *sql.Tx) error {
		// 1. Dependientes de remotos. local_backups referencia incoming_changes,
		// por eso se borra primero (patrón de PurgeRemoteProject).
		if _, err := tx.Exec(`DELETE FROM local_backups WHERE incoming_change_id IN
			(SELECT id FROM parking WHERE source = 'incoming_changes')`); err != nil {
			return fmt.Errorf("borrar local_backups: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM parking WHERE source = 'incoming_changes'`); err != nil {
			return fmt.Errorf("borrar parking incoming_changes: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM trash_items`); err != nil {
			return fmt.Errorf("borrar trash_items: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM parking WHERE source = 'bridge_queues'`); err != nil {
			return fmt.Errorf("borrar parking bridge_queues: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM project_manifest_cache`); err != nil {
			return fmt.Errorf("borrar project_manifest_cache: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM bridge_state`); err != nil {
			return fmt.Errorf("borrar bridge_state: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM remote_projects`); err != nil {
			return fmt.Errorf("borrar remote_projects: %w", err)
		}

		// 2. Dependientes de proyectos alojados del operador.
		ownedProjects := `(SELECT id FROM projects WHERE owner_id = ?)`
		if _, err := tx.Exec(`DELETE FROM project_exclusions WHERE project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar project_exclusions: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM parking WHERE source = 'pending_changes' AND project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar parking pending_changes: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM persistent_resources WHERE project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar persistent_resources: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM force_push_intents WHERE project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar force_push_intents: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM project_members WHERE project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar project_members: %w", err)
		}
		if _, err := tx.Exec(`DELETE FROM project_invites WHERE project_id IN `+ownedProjects, operatorID); err != nil {
			return fmt.Errorf("borrar project_invites: %w", err)
		}

		// 3. Proyectos alojados del operador.
		if _, err := tx.Exec(`DELETE FROM projects WHERE owner_id = ?`, operatorID); err != nil {
			return fmt.Errorf("borrar projects: %w", err)
		}

		// 4. Settings de servidor (incluye log_retention_days, sin borrar
		// contactos ni operator_user_id).
		if err := deleteServerSettingsTx(tx); err != nil {
			return err
		}

		// 5. Reactivar modo cliente en la misma transacción.
		if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('server_mode','0')
			ON CONFLICT(key) DO UPDATE SET value=excluded.value`); err != nil {
			return fmt.Errorf("reasignar server_mode=0: %w", err)
		}

		return nil
	})
}
