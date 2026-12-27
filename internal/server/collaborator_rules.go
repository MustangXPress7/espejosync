package server

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// collaboratorRuleViolation evalúa las restricciones de sincronización por
// colaborador (política por proyecto, no "lista negra" de plataforma). Devuelve
// un motivo legible para el usuario si la operación infringe una regla, o "" si
// está permitida.
func collaboratorRuleViolation(rules []db.CollaboratorRule, op sync.Op, manifest sync.Manifest) string {
	if len(rules) == 0 {
		return ""
	}
	path := strings.TrimPrefix(filepath.ToSlash(op.Path), "/")
	ext := strings.ToLower(filepath.Ext(path))
	size := int64(0)
	if fm, ok := manifest[op.Path]; ok {
		size = fm.Size
	} else if fm, ok := manifest[path]; ok {
		size = fm.Size
	}
	for _, r := range rules {
		switch r.Kind {
		case db.CollaboratorRuleDenyExt:
			if ext != "" && ext == strings.ToLower(strings.TrimSpace(r.Value)) {
				return fmt.Sprintf("No se puede enviar \"%s\": la extensión %s está restringida para tu usuario en este proyecto.", path, r.Value)
			}
		case db.CollaboratorRuleMaxSizeBytes:
			max, err := strconv.ParseInt(strings.TrimSpace(r.Value), 10, 64)
			if err != nil || max <= 0 {
				continue
			}
			if (op.Type == "upload" || op.Type == "move") && size > max {
				return fmt.Sprintf("No se puede enviar \"%s\": el archivo supera el tamaño máximo permitido para tu usuario (%s).", path, formatRuleSize(max))
			}
		case db.CollaboratorRuleDenyFolder:
			folder := strings.Trim(strings.TrimSpace(r.Value), "/")
			if folder == "" {
				continue
			}
			p := strings.TrimPrefix(path, "/")
			if p == folder || strings.HasPrefix(p, folder+"/") {
				return fmt.Sprintf("No se puede enviar \"%s\": la carpeta \"%s\" está restringida para tu usuario en este proyecto.", path, folder)
			}
		}
	}
	return ""
}

func formatRuleSize(bytes int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case bytes%gb == 0:
		return fmt.Sprintf("%d GB", bytes/gb)
	case bytes%mb == 0:
		return fmt.Sprintf("%d MB", bytes/mb)
	case bytes%kb == 0:
		return fmt.Sprintf("%d KB", bytes/kb)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

// loadCollaboratorRulesForUser devuelve las restricciones por colaborador
// aplicables al usuario dado. Si userID es 0 no hay reglas aplicables.
func loadCollaboratorRulesForUser(database *db.Database, projectID, userID int64) ([]db.CollaboratorRule, error) {
	if database == nil || projectID <= 0 || userID <= 0 {
		return nil, nil
	}
	return database.GetCollaboratorRules(projectID, userID)
}
