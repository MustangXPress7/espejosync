package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// errExclusionNotFound is the in-transaction sentinel that rolls back the
// revert transaction when no matching active row exists (wrong id, another
// project's id, or already reverted) â€” nothing must be written in that case.
var errExclusionNotFound = errors.New("exclusion not found")

// extensionRuleProject is the application-wide rule from the Nodo settings
// menu. It is deliberately distinct from the DB's `include` value: `include`
// means "no rule" in extensionRuleDecision, while Â«ProyectoÂ» must produce a
// project_file mark that survives an offline-authority pull.
const extensionRuleProject = "project"

// ExclusionsHandler serves the standing-rejection surface (D-03/D-05/D-06):
// content the owner has permanently refused from review. One handler, two
// mounts with different credentials â€” behind gateMW at /api/projects/exclusions
// for the browser, behind syncAuth at /api/sync/exclusions for
// instance-to-instance callers. Both middlewares resolve the same user id;
// the scope checks below are the real control, the credentials only say who
// is asking.
//
// Scope by method, deliberately different:
//   - list   â€” any member of the project may read; the payload never carries
//     the content hash (T-22-02-03: hashes are metadata about files the
//     caller may not be entitled to know exist)
//   - create â€” the owner only
//   - revert â€” the owner only, scoped by project id AND exclusion id in the
//     same statement so another project's id matches no row
type ExclusionsHandler struct {
	Database    *db.Database
	StorageRoot string
}

func (h *ExclusionsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		h.handleList(w, r)
	case "POST":
		h.handleCreate(w, r)
	case "DELETE":
		h.handleRevert(w, r)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// validContentHash accepts exactly the shape the manifests carry: 64 hex
// characters of SHA-256.
func validContentHash(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// ExtensionRuleDecision is the resolved per-extension policy for one pushed
// op. Rules live in the Proyecto (D-07/D-08), never in a feature settings
// system (INV-15), and reuse the existing persistent_resources mechanism
// instead of duplicating the file-selection policy (INV-18).
type ExtensionRuleDecision struct {
	Skip           bool
	Persistent     bool
	PersistentKind string
}

// loadExtensionRules collapses the project's stored rules into an ext â†’ rule
// map for the push hot path. A read error propagates so the caller can fail
// closed, exactly as the exclusion-hash lookup does.
func loadExtensionRules(database *db.Database, projectID int64) (map[string]string, error) {
	rules, err := database.GetProjectExtensionRules(projectID)
	if err != nil {
		return nil, err
	}
	byExt := make(map[string]string, len(rules))
	for _, r := range rules {
		byExt[r.Ext] = r.Rule
	}
	return byExt, nil
}

// extensionRuleDecision resolves the rule for an op's extension. The stored
// per-project rule is the override; when no rule exists the current behaviour
// is kept (seed fallback). CategorizeExtension is reused so the persistent
// kind follows the already-established file-selection policy.
func extensionRuleDecision(defaultCat string, rules map[string]string, opPath string) ExtensionRuleDecision {
	ext := strings.ToLower(filepath.Ext(opPath))
	var d ExtensionRuleDecision
	switch rules[ext] {
	case db.ExtensionRuleExclude:
		d.Skip = true
	case db.ExtensionRulePersistent:
		d.Persistent = true
		if sync.CategorizeExtension(opPath, defaultCat) == sync.CategoryProyecto {
			d.PersistentKind = db.PersistentKindProjectFile
		} else {
			d.PersistentKind = db.PersistentKindOrdinary
		}
	case db.ExtensionRuleInclude, extensionRuleProject:
		// Â«ProyectoÂ» â€” stored as `include` in a project, as `project` in the
		// application-wide settings. Both force the reviewed project_file kind
		// so the custodian persists the classification and serves it in
		// project_file_paths when the authority is offline. Treating `include`
		// as "no rule" made the project chip a no-op (owner bug 2026-11-29).
		d.Persistent = true
		d.PersistentKind = db.PersistentKindProjectFile
	}
	return d
}

// 23.19-10 (owner): the scope setting is retired. Extension rules are global
// and any single file can be overridden in its project, so there is no scope
// to choose. Kept as a function only so the loaders keep one call site.
func filterScope(_ *db.Database) string {
	return "application"
}

// nodeProjects enumerates every project on this node. Each project has an
// owner who is a user, so listing the projects visible to every user and
// de-duplicating by id covers the node without a second projects table.
func nodeProjects(database *db.Database) ([]db.Project, error) {
	users, err := database.ListUsers()
	if err != nil {
		return nil, err
	}
	seen := make(map[int64]bool)
	projects := make([]db.Project, 0)
	for _, user := range users {
		list, err := database.ListProjects(user.ID)
		if err != nil {
			return nil, err
		}
		for _, project := range list {
			if seen[project.ID] {
				continue
			}
			seen[project.ID] = true
			projects = append(projects, project)
		}
	}
	return projects, nil
}

// loadExcludedHashesForScope resolves the standing-rejection set for a push.
// "project" keeps the original per-project lookup; "application" unions the
// same exclusion hashes from every project, with no second exclusion table.
func loadExcludedHashesForScope(database *db.Database, _ int64) (map[string]struct{}, error) {
	projects, err := nodeProjects(database)
	if err != nil {
		return nil, err
	}
	hashes := make(map[string]struct{})
	for _, project := range projects {
		set, err := database.ListProjectExclusionHashes(project.ID)
		if err != nil {
			return nil, err
		}
		for hash := range set {
			hashes[hash] = struct{}{}
		}
	}
	return hashes, nil
}

// loadExtensionRulesSettings reads the application-wide per-extension rules
// configured in the Nodo settings menu (23.19-10 Task 1). A missing or corrupt
// value is an empty policy, never an error that would block a push.
func loadExtensionRulesSettings(database *db.Database) (map[string]string, error) {
	raw, err := database.GetSetting(extensionRulesSettingKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return map[string]string{}, nil
	}
	var rules map[string]string
	if err := json.Unmarshal([]byte(raw), &rules); err != nil || rules == nil {
		return map[string]string{}, nil
	}
	clean := make(map[string]string, len(rules))
	for ext, rule := range rules {
		// The menu only publishes "persistent" and "project". "project" is
		// represented internally by the existing include/project_file rule so
		// the push path needs no second policy vocabulary.
		switch rule {
		case "persistent":
			clean[ext] = db.ExtensionRulePersistent
		case "project":
			// Keep the menu's own value. Mapping it to `include` made it a
			// no-op in extensionRuleDecision, so a global "Proyecto" rule
			// never reached persistent_resources (23.19-10 bug).
			clean[ext] = extensionRuleProject
		}
	}
	return clean, nil
}

// loadExtensionRulesForScope resolves the per-extension policy for a push.
// "project" keeps the active project's rules; "application" unions the same
// project_extension_rules rows across the node, overlays the application-wide
// rules configured in settings, then overlays the active project's own rules
// so a project override still wins (D-07).
func loadExtensionRulesForScope(database *db.Database, projectID int64) (map[string]string, error) {
	projects, err := nodeProjects(database)
	if err != nil {
		return nil, err
	}
	byExt := make(map[string]string)
	global, err := loadExtensionRulesSettings(database)
	if err != nil {
		return nil, err
	}
	for ext, rule := range global {
		byExt[ext] = rule
	}
	for _, project := range projects {
		if project.ID == projectID {
			continue
		}
		rules, err := database.GetProjectExtensionRules(project.ID)
		if err != nil {
			return nil, err
		}
		for _, rule := range rules {
			if _, exists := byExt[rule.Ext]; !exists {
				byExt[rule.Ext] = rule.Rule
			}
		}
	}
	own, err := loadExtensionRules(database, projectID)
	if err != nil {
		return nil, err
	}
	for ext, rule := range own {
		byExt[ext] = rule
	}
	return byExt, nil
}

func (h *ExclusionsHandler) handleList(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	projectIDStr := r.URL.Query().Get("project_id")
	if projectIDStr == "" {
		http.Error(w, `{"error":"project_id requerido"}`, http.StatusBadRequest)
		return
	}
	projectID, err := strconv.ParseInt(projectIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"project_id invalido"}`, http.StatusBadRequest)
		return
	}

	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"proyecto no encontrado"}`, http.StatusNotFound)
		return
	}

	// Member-or-owner scope, the same check the sync path trusts â€” never the
	// bare project-id read the members list does.
	if !h.Database.CheckProjectAccess(userID, project.ID, "", false) {
		http.Error(w, `{"error":"acceso denegado"}`, http.StatusForbidden)
		return
	}

	// The same endpoint serves the project's per-extension rules (D-07/D-08):
	// no new route and no feature-settings surface (INV-15/18). Scope stays
	// member-or-owner, identical to the exclusion list.
	if r.URL.Query().Get("view") == "rules" {
		rules, err := h.Database.GetProjectExtensionRules(project.ID)
		if err != nil {
			http.Error(w, `{"error":"error de base de datos"}`, http.StatusInternalServerError)
			return
		}
		// 23.19-10: project tabs must also show the application-wide rules.
		// Project rules win; a click on a global chip creates a project override
		// through the same endpoint, which is the documented D-07 behaviour.
		global, gerr := loadExtensionRulesSettings(h.Database)
		if gerr != nil {
			http.Error(w, `{"error":"error de base de datos"}`, http.StatusInternalServerError)
			return
		}
		byExt := make(map[string]db.ProjectExtensionRule, len(rules)+len(global))
		for _, rule := range rules {
			rule.Source = "project"
			byExt[rule.Ext] = rule
		}
		for ext, rule := range global {
			if _, exists := byExt[ext]; !exists {
				byExt[ext] = db.ProjectExtensionRule{ProjectID: project.ID, Ext: ext, Rule: rule, Source: "global"}
			}
		}
		merged := make([]db.ProjectExtensionRule, 0, len(byExt))
		for _, rule := range byExt {
			merged = append(merged, rule)
		}
		sort.Slice(merged, func(i, j int) bool { return merged[i].Ext < merged[j].Ext })
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(merged)
		return
	}

	// view=scan: lista las extensiones presentes en el Ã¡rbol del proyecto para
	// que la UI pueda configurarlas de golpe. Misma ruta, sin endpoint nuevo.
	if r.URL.Query().Get("view") == "scan" {
		root := projectDirFor(project, h.StorageRoot)
		counts, err := sync.ScanProjectExtensions(root)
		if err != nil {
			// Ãrbol no disponible/no legible: lista vacÃ­a, nunca error opaco.
			counts = map[string]int{}
		}
		type scanEntry struct {
			Ext   string `json:"ext"`
			Count int    `json:"count"`
		}
		exts := make([]string, 0, len(counts))
		for ext := range counts {
			exts = append(exts, ext)
		}
		sort.Strings(exts)
		out := make([]scanEntry, 0, len(exts))
		for _, ext := range exts {
			out = append(out, scanEntry{Ext: ext, Count: counts[ext]})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
		return
	}

	// view=collaborator_rules: restricciones de sincronización por colaborador
	// (24.19-08). Mismo endpoint, sin superficie nueva.
	if r.URL.Query().Get("view") == "collaborator_rules" {
		if uidStr := r.URL.Query().Get("user_id"); uidStr != "" {
			uid, perr := strconv.ParseInt(uidStr, 10, 64)
			if perr != nil || uid <= 0 {
				http.Error(w, `{"error":"user_id invalido"}`, http.StatusBadRequest)
				return
			}
			rules, err := h.Database.GetCollaboratorRules(project.ID, uid)
			if err != nil {
				http.Error(w, `{"error":"error de base de datos"}`, http.StatusInternalServerError)
				return
			}
			if rules == nil {
				rules = []db.CollaboratorRule{}
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(rules)
			return
		}
		rules, err := h.Database.ListProjectCollaboratorRules(project.ID)
		if err != nil {
			http.Error(w, `{"error":"error de base de datos"}`, http.StatusInternalServerError)
			return
		}
		if rules == nil {
			rules = []db.CollaboratorRule{}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rules)
		return
	}

	exclusions, err := h.Database.ListProjectExclusions(project.ID)
	if err != nil {
		http.Error(w, `{"error":"error de base de datos"}`, http.StatusInternalServerError)
		return
	}
	if exclusions == nil {
		exclusions = []db.ProjectExclusion{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exclusions)
}

func (h *ExclusionsHandler) handleCreate(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	var req struct {
		ProjectID    int64  `json:"project_id"`
		ContentHash  string `json:"content_hash"`
		ResourcePath string `json:"resource_path"`
		Reason       string `json:"reason"`
		Ext          string `json:"ext"`
		Rule         string `json:"rule"`
		// 24.19-08: restricciones de sincronización por colaborador
		CollaboratorUserID int64  `json:"collaborator_user_id"`
		CollabKind         string `json:"collab_kind"`
		CollabValue        string `json:"collab_value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"peticion invalida"}`, http.StatusBadRequest)
		return
	}

	project, err := h.Database.GetProjectByID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"proyecto no encontrado"}`, http.StatusNotFound)
		return
	}

	if project.OwnerID != userID {
		http.Error(w, `{"error":"solo el propietario puede crear exclusiones"}`, http.StatusForbidden)
		return
	}

	// Restricciones de sincronización por colaborador (24.19-08).
	if strings.TrimSpace(req.CollabKind) != "" {
		if req.CollaboratorUserID <= 0 {
			http.Error(w, `{"error":"collaborator_user_id requerido"}`, http.StatusBadRequest)
			return
		}
		if err := h.Database.SetCollaboratorRule(project.ID, req.CollaboratorUserID, strings.TrimSpace(req.CollabKind), req.CollabValue); err != nil {
			http.Error(w, `{"error":`+strconv.Quote("No se pudo guardar la restricción: "+err.Error())+`}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"message": "restricción guardada"})
		return
	}

	// Per-extension rule writes share this endpoint and the owner-only scope;
	// the rule set is validated at the boundary (T-23.19-08).
	if req.Ext != "" {
		if !db.ValidExtensionRule(req.Rule) {
			http.Error(w, `{"error":"regla no valida"}`, http.StatusBadRequest)
			return
		}
		if err := h.Database.SetProjectExtensionRule(project.ID, req.Ext, req.Rule); err != nil {
			http.Error(w, `{"error":"extension no valida"}`, http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"message": "regla guardada"})
		return
	}

	if !validContentHash(req.ContentHash) {
		http.Error(w, `{"error":"content_hash no valido"}`, http.StatusBadRequest)
		return
	}
	if req.ResourcePath != "" && !safeRelPath(req.ResourcePath) {
		http.Error(w, `{"error":"ruta no valida"}`, http.StatusBadRequest)
		return
	}

	path := req.ResourcePath
	if path == "" {
		path = project.Name
	}
	details := fmt.Sprintf("Exclusion permanente creada: %s", req.ResourcePath)
	if req.Reason != "" {
		details += fmt.Sprintf(" (%s)", req.Reason)
	}

	// Exclusion and audit row commit together (T-22-02-06): a standing
	// rejection that never surfaces again must still be explainable.
	err = h.Database.WithTx(func(tx *sql.Tx) error {
		if err := h.Database.AddProjectExclusion(req.ProjectID, req.ContentHash, req.ResourcePath, req.Reason, userID, tx); err != nil {
			return err
		}
		return h.Database.LogActivity(userID, "exclusion_created", path, details, tx)
	})
	if err != nil {
		http.Error(w, `{"error":"no se pudo crear la exclusion"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"message": "exclusion creada"})
}

func (h *ExclusionsHandler) handleRevert(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	projectIDStr := r.URL.Query().Get("project_id")
	idStr := r.URL.Query().Get("id")
	extStr := r.URL.Query().Get("ext")
	resetStr := r.URL.Query().Get("reset")
	collabRuleIDStr := r.URL.Query().Get("collaborator_rule_id")
	if projectIDStr == "" || (idStr == "" && extStr == "" && resetStr != "1" && collabRuleIDStr == "") {
		http.Error(w, `{"error":"project_id e id o ext requeridos"}`, http.StatusBadRequest)
		return
	}
	projectID, err := strconv.ParseInt(projectIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"project_id invalido"}`, http.StatusBadRequest)
		return
	}
	var exclusionID int64
	if idStr != "" {
		exclusionID, err = strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			http.Error(w, `{"error":"id invalido"}`, http.StatusBadRequest)
			return
		}
	}

	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"proyecto no encontrado"}`, http.StatusNotFound)
		return
	}

	if project.OwnerID != userID {
		http.Error(w, `{"error":"solo el propietario puede revertir exclusiones"}`, http.StatusForbidden)
		return
	}

	// 24.19-08: borrar restricción de sincronización por colaborador.
	if collabRuleIDStr != "" {
		ruleID, perr := strconv.ParseInt(collabRuleIDStr, 10, 64)
		if perr != nil || ruleID <= 0 {
			http.Error(w, `{"error":"collaborator_rule_id invalido"}`, http.StatusBadRequest)
			return
		}
		if err := h.Database.DeleteCollaboratorRule(project.ID, ruleID); err != nil {
			http.Error(w, `{"error":"no se pudo eliminar la restricción"}`, http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"message": "restricción eliminada"})
		return
	}

	// Â«RestablecerÂ» drops every override of this project through the same
	// DELETE endpoint (?reset=1) so the application-wide rules take over again.
	// No second route, table or settings surface (INV-18).
	if resetStr == "1" {
		rules, err := h.Database.GetProjectExtensionRules(project.ID)
		if err != nil {
			http.Error(w, `{"error":"error de base de datos"}`, http.StatusInternalServerError)
			return
		}
		for _, rule := range rules {
			if err := h.Database.DeleteProjectExtensionRule(project.ID, rule.Ext); err != nil {
				http.Error(w, `{"error":"no se pudieron restablecer las reglas"}`, http.StatusInternalServerError)
				return
			}
		}
		json.NewEncoder(w).Encode(map[string]string{"message": "reglas restablecidas"})
		return
	}

	// Deleting a per-extension rule uses this same DELETE endpoint with
	// ?ext=... instead of ?id=...: no second route (INV-18).
	if extStr != "" {
		if err := h.Database.DeleteProjectExtensionRule(project.ID, extStr); err != nil {
			http.Error(w, `{"error":"extension no valida"}`, http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"message": "regla eliminada"})
		return
	}

	// The revert is scoped by project id AND exclusion id inside the same
	// statement, so an id belonging to another project matches no row: the
	// transaction rolls back and the answer is not found (T-22-02-04).
	err = h.Database.WithTx(func(tx *sql.Tx) error {
		ok, err := h.Database.RevertProjectExclusion(project.ID, exclusionID, tx)
		if err != nil {
			return err
		}
		if !ok {
			return errExclusionNotFound
		}
		// Audit trail names the project and the exclusion id â€” enough to
		// explain the decision without exposing any content hash.
		return h.Database.LogActivity(userID, "exclusion_reverted", project.Name,
			fmt.Sprintf("Exclusion revertida (id %d): el contenido vuelve a ser revisable", exclusionID), tx)
	})
	if errors.Is(err, errExclusionNotFound) {
		http.Error(w, `{"error":"exclusion no encontrada"}`, http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, `{"error":"no se pudo revertir la exclusion"}`, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"message": "contenido re-incluido"})
}
