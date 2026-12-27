package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"espejosync/internal/sync"
)

// ChangeRow represents a single change in the decision matrix.
type ChangeRow struct {
	ChangeID                int64    `json:"change_id"`
	Type                    string   `json:"type"` // upload, delete, modify, transfer_ownership
	Path                    string   `json:"path"`
	Size                    int64    `json:"size,omitempty"`
	Status                  string   `json:"status"` // pending, downloading, accepted, rejected, applied, offered
	State                   string   `json:"state,omitempty"` // parking state (24.7-05): parked/delivered/applied/rejected/expired/approved
	Conflict                bool     `json:"conflict"`
	OwnerAction             string   `json:"owner_action,omitempty"` // forced, deleted, accepted, offered
	DefaultAction           string   `json:"default_action"`
	BlockedReason           string   `json:"blocked_reason,omitempty"`
	OwnerDisplayName        string   `json:"owner_display_name,omitempty"`
	CollaboratorDisplayName string   `json:"collaborator_display_name,omitempty"`
	AuthorDID               string   `json:"author_did,omitempty"`          // real author DID, separate from transport identity (24.6)
	AuthorDisplayName       string   `json:"author_display_name,omitempty"` // resolved contact/account name for the author DID (24.7-01): empty => "Colaborador"
	RejectionReason         string   `json:"rejection_reason,omitempty"`    // motivo del rechazo persistido por la autoridad (24.7-12)
	NewOwnerUserID          string   `json:"new_owner_user_id,omitempty"`   // Global User ID
	NewOwnerDisplayName     string   `json:"new_owner_display_name,omitempty"`

	// IsMine marca si la fila la propuso el propio solicitante de la matriz.
	// 22.8-04 (R9): el modal separa "Cambios entrantes" (lo que te proponen) de
	// "Tus cambios" (lo que has enviado), y el panel derecho no se rellena con
	// heuristica de nombres: el backend conoce al autor de cada fila (pc.user_id)
	// y lo compara con el userID que pidio la matriz.
	IsMine bool `json:"is_mine"`

	// AllowedActions es la lista de acciones ejecutables para esta fila
	// (accept, reject, apply, save_copy, cancel). Se deriva de los permisos
	// del backend y nunca se infere en el frontend a partir del rol o la
	// propiedad (INV-11). can_* (ProjectCapabilities) es la unica fuente de
	// verdad para permisos/capacidades de matriz; AllowedActions es la lista
	// derivada por fila de acciones ejecutables, no un segundo origen de verdad.
	AllowedActions          []string `json:"allowed_actions"`

	// Source marca de que espacio de ids sale la fila: "pending" para las filas
	// locales (pending_changes: el owner decide en su cola / el colaborador ve
	// lo suyo) e "incoming" para las propuestas del owner que el colaborador
	// recibe (incoming_changes). 22.12-11 (D-11): los dos espacios de ids son
	// DISJUNTOS — el mismo numero puede existir en ambas tablas con cambios
	// distintos — asi que la accion del frontend tiene que enrutar por esta
	// marca y no por el numero (enviar un id incoming a /sync/decide era
	// "project not found" y "change not found"/wrong-apply bajo colision).
	Source string `json:"source,omitempty"`
}

// ProjectCapabilities is the server-owned permission object published with
// the decision matrix (D-22/INV-11). The client renders from these booleans and
// never infers permissions from role or ownership. Additive: no existing field
// of DecisionMatrix is removed or renamed.
type ProjectCapabilities struct {
	CanExclude     bool `json:"can_exclude"`
	CanHost        bool `json:"can_host"`
	CanManageRules bool `json:"can_manage_rules"`
}

// DecisionMatrix represents the complete decision matrix for a project.
type DecisionMatrix struct {
	ProjectID    int64               `json:"project_id"`
	Role         string              `json:"role"`    // "owner" | "collaborator"
	UserID       string              `json:"user_id"` // Global User ID of requester
	Changes      []ChangeRow         `json:"changes"`
	Capabilities ProjectCapabilities `json:"capabilities"`
}


// GetDecisionMatrix generates the decision matrix for a project from the perspective of a user.
// Returns the list of changes with allowed actions based on role and conflict status.
func (db *Database) GetDecisionMatrix(projectID, userID int64, role string, globalProjectID string) ([]ChangeRow, error) {
	var changes []ChangeRow

	// Collaborator scope resolution: the integer project_id carried by a
	// remote share is the OWNER node's local id and collides with purely
	// local projects on this node (every fresh install numbers its first
	// projects 1, 2, ...). Resolve the remote row by its stable global
	// identity first, and scope the pending_changes section to the LOCAL
	// project resolved by that same global identity — never to whatever
	// local project happens to share the integer. Without a local project
	// for the global id there are no pending rows here (they live on the
	// owner node), so the section is empty instead of leaking another
	// project's rejected change into this project's panel.
	var remoteRow *RemoteProject
	pendingProjectID := projectID
	if role == "collaborator" {
		if gid := strings.TrimSpace(globalProjectID); gid != "" {
			if rp, rerr := db.GetRemoteProjectByGlobalID(gid); rerr == nil && rp != nil {
				remoteRow = rp
			}
		}
		if remoteRow == nil {
			if rp, rerr := db.GetRemoteProjectByProjectID(projectID); rerr == nil && rp != nil && rp.RevokedAt == nil {
				remoteRow = rp
			}
		}
		if remoteRow != nil {
			if gid := strings.TrimSpace(remoteRow.GlobalProjectID); gid != "" {
				var localID int64
				if lerr := db.conn.QueryRow(`SELECT id FROM projects WHERE global_id = ?`, gid).Scan(&localID); lerr == nil {
					pendingProjectID = localID
				} else {
					pendingProjectID = -1
				}
			}
		}
	}

	// Get project info for owner display name.
	// A collaborator DB holds no local projects row for a remote share (the
	// owner mints member rows only on its own DB), so the collaborator path
	// resolves display info from its own remote_projects row instead of
	// requiring a local projects row (G-22.12-1-1). Owner path untouched.
	var ownerID int64
	var ownerName string
	var projectStoragePath string
	var err error
	if pendingProjectID >= 0 {
		err = db.conn.QueryRow(
			`SELECT p.owner_id, COALESCE(u.display_name, u.username), p.storage_path
			 FROM projects p JOIN users u ON p.owner_id = u.id
			 WHERE p.id = ?`, pendingProjectID).Scan(&ownerID, &ownerName, &projectStoragePath)
	} else {
		err = sql.ErrNoRows
	}
	if err != nil {
		if role != "collaborator" {
			return nil, err
		}
		if remoteRow == nil {
			return nil, err
		}
		ownerName = remoteRow.ProjectName
	}
	project := &Project{ID: projectID, OwnerID: ownerID, OwnerName: ownerName, StoragePath: projectStoragePath}

	// Get requester's display name
	var requesterName string
	err = db.conn.QueryRow(
		`SELECT COALESCE(display_name, username) FROM users WHERE id = ?`, userID).Scan(&requesterName)
	if err != nil {
		requesterName = "Unknown"
	}

	// Get pending changes (from collaborator to owner)
	pendingRows, err := db.conn.Query(
		`SELECT pc.id, pc.action, pc.target_path, pc.details, pc.raw_status, pc.state, pc.content_hash,
			pc.source_instance, pc.instance_name, u.username, COALESCE(u.display_name, u.username),
			pc.user_id, COALESCE(pc.author_did,''), COALESCE(pc.rejection_reason,'')
		 FROM parking pc
		 JOIN users u ON pc.user_id = u.id
		 WHERE pc.source = 'pending_changes' AND pc.project_id = ? AND pc.raw_status IN ('pending','rejected')
		 ORDER BY pc.created_at ASC`,
		pendingProjectID,
	)
	if err != nil {
		return nil, err
	}
	defer pendingRows.Close()

	for pendingRows.Next() {
		var change ChangeRow
		var action, targetPath, details, status, state, contentHash, sourceInstance, instanceName, username, displayName, rejectionReason string
		var authorID int64
		var authorDID string
		if err := pendingRows.Scan(&change.ChangeID, &action, &targetPath, &details, &status, &state, &contentHash,
			&sourceInstance, &instanceName, &username, &displayName, &authorID, &authorDID, &rejectionReason); err != nil {
			continue
		}

		change.Type = action // upload, delete, modify
		change.Path = targetPath
		change.Status = status
		change.State = state
		change.RejectionReason = rejectionReason
		change.OwnerDisplayName = ownerName
		change.CollaboratorDisplayName = displayName
		change.AuthorDID = strings.TrimSpace(authorDID)
		// 24.6-01: real-author attribution. A change sent through a custodian
		// must show the real collaborator DID, not the transport credential.
		// 24.7-01: also publish author_display_name — contact name for this DID,
		// falling back to the collaborator's own account name
		// (COALESCE(display_name, username) from users). Never the raw DID:
		// an unknown author resolves to "" so the frontend shows "Colaborador".
		if change.AuthorDID != "" {
			resolvedName := ""
			if opID, opErr := db.GetOperatorUserID(); opErr == nil && opID > 0 {
				if c, cerr := db.GetContactByDID(opID, change.AuthorDID); cerr == nil && c != nil {
					resolvedName = strings.TrimSpace(c.DisplayName)
				}
			}
			if resolvedName == "" {
				// users table: COALESCE(display_name, username). Transport-generated
				// collab_* names are not human-friendly identities; never surface them.
				candidate := strings.TrimSpace(displayName)
				if candidate != "" && !strings.HasPrefix(candidate, "collab_") {
					resolvedName = candidate
				}
			}
			change.AuthorDisplayName = resolvedName
			change.CollaboratorDisplayName = resolvedName
			// Unknown author: leave empty so the frontend shows "Colaborador" (never raw DID).
		}
		// 22.8-04 (R9): el autor de la fila frente al solicitante. La subida del
		// propio owner tambien cae en pending_changes (y el owner la decide en su
		// cola), asi que esta marca es la unica forma honesta de partir el modal
		// en "entrantes" vs "tus cambios" sin adivinar por nombres.
		change.IsMine = authorID == userID
		// 22.12-11 (D-11): filas locales de pending_changes viven en el espacio
		// de ids del owner; el frontend las enruta a /sync/decide (definitivo).
		change.Source = "pending"

		// Check for conflict (owner has modified the file since collaborator pushed)
		// This is computed live, similar to Server.hasConflict
		change.Conflict = false
		if project.StoragePath != "" && targetPath != "" && contentHash != "" {
			// Compute local fingerprint at owner's storage path
			fullPath := filepath.Join(project.StoragePath, filepath.FromSlash(targetPath))
			if _, err := os.Stat(fullPath); err == nil {
				category := sync.CategorizeExtension(targetPath, db.GetDefaultFingerprintCategory())
				switch category {
				case sync.CategoryProyecto:
					// For project files, compare hashes (SHA-256)
					hash, err := sync.HashFile(fullPath)
					if err == nil && hash != contentHash {
						change.Conflict = true
					}
				default:
					// For resource files, compare size + mtime
					// content_hash from pending change might not be hash; but spec says "project_file category changes (SHA-256 comparison)"
					// Still follow server logic - if hash differs or size/mtime differ? server compares hash for proyecto; size/mtime for others
					hash, err := sync.HashFile(fullPath)
					if err == nil && hash != contentHash && contentHash != "" {
						// If we have content hash and it differs, treat as conflict? Or also check size/mtime
						// Follow server logic more closely: server passes change.Hash (from incoming); here contentHash is from pending
						change.Conflict = true
					}
				}
			}
		}

		// Determine allowed actions based on role
		if role == "owner" {
			// El owner solo ve Aceptar/Rechazar sobre cada fila de archivo.
			// En conflicto: accept -> /sync/resolve resolution=theirs (aplica
			// la version del colaborador + backup de seguridad); reject ->
			// resolution=mine (mantiene la version local, conserva la del
			// colaborador como backup). Sin conflicto: accept/reject van a
			// /sync/decide, definitivo en una llamada (approve aplica los
			// bytes staged; reject los conserva como backup).
			if status == "rejected" {
				change.AllowedActions = []string{}
				change.DefaultAction = ""
			} else {
				change.AllowedActions = []string{"accept", "reject"}
				change.DefaultAction = "accept"
			}
			change.OwnerAction = action
		} else {
			// Collaborator view - solo ve sus propias filas (pending) o
			// filas entrantes del owner (incoming).
			if change.Source == "incoming" {
				// Incoming_changes: apply (overwrite) o save_copy (keep_both).
				// Nunca reject: el colaborador no puede descartar un cambio
				// del owner.
				if status == "pending" {
					change.AllowedActions = []string{"apply", "save_copy"}
					change.DefaultAction = "apply"
				} else {
					change.AllowedActions = []string{}
					change.DefaultAction = ""
				}
			} else {
				// pending_changes propias: solo puede cancelar (retirar).
				if status == "rejected" {
					change.AllowedActions = []string{}
					change.DefaultAction = ""
				} else if change.Conflict {
					change.AllowedActions = []string{"cancel"}
					change.DefaultAction = "cancel"
				} else {
					change.AllowedActions = []string{"cancel"}
					change.DefaultAction = "cancel"
				}
			}
		}

		changes = append(changes, change)
	}

	// Get incoming changes (from owner to collaborator) - for collaborator view.
	// The remote row is matched on project_id plus revoked_at IS NULL only:
	// accept stores machine credentials (syncuser/syncpass), never the human
	// username, so any username predicate can never match (G-22.12-1-1/1-4).
	// A query error here propagates to the caller (500 + slog + activity row
	// at the HTTP layer) — the branch is never silently dropped (G-22.12-1-4).
	if role == "collaborator" {
		// The remote row was resolved above by global identity (legacy
		// numeric fallback); its row id scopes the incoming section, so a
		// second share whose owner-side integer collides cannot leak rows.
		if remoteRow == nil || remoteRow.RevokedAt != nil {
			return nil, fmt.Errorf("no active remote share for project %d", projectID)
		}
		remoteProjectID := int64(remoteRow.ID)
		incomingRows, err := db.conn.Query(
			`SELECT ic.id, ic.action, ic.path, ic.raw_status, ic.hash, ic.size
			 FROM parking ic
			 WHERE ic.source = 'incoming_changes' AND ic.remote_project_id = ? AND ic.raw_status IN ('pending', 'downloading')
			 ORDER BY ic.created_at ASC`,
			remoteProjectID,
		)
		if err != nil {
			return nil, err
		}
		defer incomingRows.Close()
		for incomingRows.Next() {
			var change ChangeRow
			var action, path, status string
			var contentHash sql.NullString
			var size sql.NullInt64
			if err := incomingRows.Scan(&change.ChangeID, &action, &path, &status, &contentHash, &size); err != nil {
				continue
			}

			change.Type = action
			change.Path = path
			change.Status = status
			change.Size = size.Int64
			change.OwnerDisplayName = ownerName
			change.CollaboratorDisplayName = requesterName
			change.Conflict = false // Incoming changes don't conflict from collaborator perspective
			change.IsMine = false   // Las envio el owner: para el colaborador son "entrantes"
			// 22.12-11 (D-11): filas entrantes de incoming_changes viven en el
			// espacio de ids del colaborador (disjunto del owner); el frontend
			// las enruta a /api/remote-projects/incoming/decide.
			change.Source = "incoming"

			// Collaborator actions — incoming_changes. Nunca reject:
			// el colaborador no puede descartar un cambio entrante del owner.
			// 23.19-10 (owner): «Guardar copia» solo para archivos de PROYECTO.
			// Los recursos persistentes/vídeo y los archivos sin categoría se
			// aplican sin copia; su versión local no es una versión del proyecto.
			if status == "pending" {
				actions := []string{"apply"}
				marked, _ := db.IsProjectFileMarked(remoteProjectID, path)
				if marked || sync.CategorizeExtension(path, "") == sync.CategoryProyecto {
					actions = append(actions, "save_copy")
				}
				change.AllowedActions = actions
				change.DefaultAction = "apply"
			} else {
				change.AllowedActions = []string{}
				change.DefaultAction = ""
			}

			changes = append(changes, change)
		}
		if err := incomingRows.Err(); err != nil {
			return nil, err
		}
	}

	// Check for transfer ownership offer - add virtual crown row for owners with rw collaborators
	if role == "owner" {
		// Get rw collaborators (excluding owner)
		rwRows, err := db.conn.Query(
			`SELECT pm.user_id, COALESCE(u.display_name, u.username) as display_name, u.username
			 FROM project_members pm
			 JOIN users u ON pm.user_id = u.id
			 WHERE pm.project_id = ? AND pm.access = 'rw' AND pm.user_id != ?`,
			projectID, ownerID,
		)
		if err == nil {
			defer rwRows.Close()
			hasRwCollaborators := false
			var firstRwUserID int64
			var firstRwDisplayName string
			for rwRows.Next() {
				var userID int64
				var displayName, username string
				if err := rwRows.Scan(&userID, &displayName, &username); err != nil {
					continue
				}
				if !hasRwCollaborators {
					hasRwCollaborators = true
					firstRwUserID = userID
					firstRwDisplayName = displayName
				}
			}
			if hasRwCollaborators {
				// Add virtual crown transfer row at the top
				crownChange := ChangeRow{
					ChangeID:                -1, // Virtual ID
					Type:                    "transfer_ownership",
					Path:                    "Transferir propiedad del proyecto",
					Status:                  "offered",
					Conflict:                false,
					AllowedActions:          []string{"accept"},
					DefaultAction:           "accept",
					OwnerDisplayName:        ownerName,
					CollaboratorDisplayName: firstRwDisplayName,
					NewOwnerUserID:          strconv.FormatInt(firstRwUserID, 10),
					NewOwnerDisplayName:     firstRwDisplayName,
					IsMine:                  false, // Se la proponen al owner: cae en "entrantes"
					Source:                  "pending",
				}
				// Prepend to changes so it appears first
				changes = append([]ChangeRow{crownChange}, changes...)
			}
		}
	}

	if changes == nil {
		changes = []ChangeRow{}
	}
	return changes, nil
}