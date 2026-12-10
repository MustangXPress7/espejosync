package db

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
	// marca y no por el numero (enviar un id incoming a /sync/review+/sync/decide
	// era "project not found" hoy y "change not found"/wrong-apply bajo colision).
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
