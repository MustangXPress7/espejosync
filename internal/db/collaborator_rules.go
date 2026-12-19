package db

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// CollaboratorRule es una restricción de sincronización por colaborador dentro
// de un proyecto. La evalúa el custodio/servidor antes de aceptar un cambio
// (draft->parked). No es "lista negra" de plataforma/hosting.
type CollaboratorRule struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"project_id"`
	UserID    int64     `json:"user_id"`
	Kind      string    `json:"kind"`  // deny_ext | max_size_bytes | deny_folder
	Value     string    `json:"value"` // ".prproj" | bytes as decimal string | folder prefix
	CreatedAt time.Time `json:"created_at"`
}

const (
	CollaboratorRuleDenyExt      = "deny_ext"
	CollaboratorRuleMaxSizeBytes = "max_size_bytes"
	CollaboratorRuleDenyFolder   = "deny_folder"
)

func ValidCollaboratorRuleKind(kind string) bool {
	switch kind {
	case CollaboratorRuleDenyExt, CollaboratorRuleMaxSizeBytes, CollaboratorRuleDenyFolder:
		return true
	default:
		return false
	}
}

func NormalizeCollaboratorRuleValue(kind, value string) (string, error) {
	v := strings.TrimSpace(value)
	switch kind {
	case CollaboratorRuleDenyExt:
		ext := strings.ToLower(v)
		if ext == "" {
			return "", fmt.Errorf("extensión vacía")
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		if len(ext) < 2 || len(ext) > 32 {
			return "", fmt.Errorf("extensión no válida")
		}
		for i := 1; i < len(ext); i++ {
			c := ext[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
				return "", fmt.Errorf("extensión no válida")
			}
		}
		return ext, nil
	case CollaboratorRuleMaxSizeBytes:
		if v == "" {
			return "", fmt.Errorf("tamaño vacío")
		}
		var n int64
		if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n <= 0 {
			return "", fmt.Errorf("tamaño máximo no válido")
		}
		return fmt.Sprintf("%d", n), nil
	case CollaboratorRuleDenyFolder:
		if v == "" {
			return "", fmt.Errorf("carpeta vacía")
		}
		clean := filepath.ToSlash(filepath.Clean(strings.TrimSpace(v)))
		clean = strings.TrimPrefix(clean, "/")
		clean = strings.TrimSuffix(clean, "/")
		if clean == "" || clean == "." || strings.HasPrefix(clean, "..") {
			return "", fmt.Errorf("carpeta no válida")
		}
		return clean, nil
	default:
		return "", fmt.Errorf("tipo de regla no válido")
	}
}

// GetCollaboratorRules devuelve las restricciones de sincronización de un
// colaborador en un proyecto.
func (db *Database) GetCollaboratorRules(projectID, userID int64) ([]CollaboratorRule, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, user_id, kind, value, created_at
		 FROM project_collaborator_rules
		 WHERE project_id = ? AND user_id = ?
		 ORDER BY kind, value`, projectID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CollaboratorRule
	for rows.Next() {
		var r CollaboratorRule
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.UserID, &r.Kind, &r.Value, &r.CreatedAt); err != nil {
			continue
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListProjectCollaboratorRules devuelve todas las restricciones por
// colaborador de un proyecto (para la UI del propietario).
func (db *Database) ListProjectCollaboratorRules(projectID int64) ([]CollaboratorRule, error) {
	rows, err := db.conn.Query(
		`SELECT id, project_id, user_id, kind, value, created_at
		 FROM project_collaborator_rules
		 WHERE project_id = ?
		 ORDER BY user_id, kind, value`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CollaboratorRule
	for rows.Next() {
		var r CollaboratorRule
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.UserID, &r.Kind, &r.Value, &r.CreatedAt); err != nil {
			continue
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetCollaboratorRule inserta una restricción de sincronización por
// colaborador. Es idempotente por (project_id,user_id,kind,value).
func (db *Database) SetCollaboratorRule(projectID, userID int64, kind, value string) error {
	if projectID <= 0 || userID <= 0 {
		return fmt.Errorf("ids no válidos")
	}
	if !ValidCollaboratorRuleKind(kind) {
		return fmt.Errorf("tipo de regla no válido")
	}
	norm, err := NormalizeCollaboratorRuleValue(kind, value)
	if err != nil {
		return err
	}
	// max_size_bytes: una sola regla por colaborador/proyecto (reemplaza).
	if kind == CollaboratorRuleMaxSizeBytes {
		if _, err := db.conn.Exec(`DELETE FROM project_collaborator_rules WHERE project_id = ? AND user_id = ? AND kind = ?`, projectID, userID, kind); err != nil {
			return err
		}
	}
	_, err = db.conn.Exec(
		`INSERT OR IGNORE INTO project_collaborator_rules (project_id, user_id, kind, value) VALUES (?, ?, ?, ?)`,
		projectID, userID, kind, norm)
	return err
}

// DeleteCollaboratorRule borra una restricción concreta por id (scoped por proyecto).
func (db *Database) DeleteCollaboratorRule(projectID, ruleID int64) error {
	_, err := db.conn.Exec(`DELETE FROM project_collaborator_rules WHERE id = ? AND project_id = ?`, ruleID, projectID)
	return err
}
