package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
	"espejosync/internal/sync"

	"github.com/tailscale/tailcat"
)

type ProjectsHandler struct {
	StorageRoot string
	Database    *db.Database
}

func (h *ProjectsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		h.handleList(w, r)
	case "POST":
		h.handleCreate(w, r)
	case "DELETE":
		// 23.15 (D-09/D-19): the owner's hosted-copy delete command is fused
		// into /api/projects — no new endpoint or modal (INV-18). It enqueues a
		// delete_hosted_copy change; the hub executes it from the queue.
		if r.URL.Query().Get("action") == "delete_hosted_copy" {
			h.handleDeleteHostedCopy(w, r)
			return
		}
		h.handleDelete(w, r)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *ProjectsHandler) handleList(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	// Single project by ID
	if idStr := r.URL.Query().Get("id"); idStr != "" {
		projectID, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			http.Error(w, `{"error":"invalid project id"}`, http.StatusBadRequest)
			return
		}
		project, err := h.Database.GetProjectByID(projectID)
		if err != nil {
			http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
			return
		}
		if used, err := projectUsedBytes(projectDirFor(project, h.StorageRoot)); err == nil {
			project.UsedBytes = used
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(project)
		return
	}

	// 24.15-08 (G-24.15-3d rerun test 3, S2): the server_admin operator
	// sees every hosted project so the custodian transfer panel seeds
	// (and polls) hosted ids; any other caller keeps the owner/member
	// filter untouched. Same gateMW, same bare []db.Project response,
	// no new endpoint (INV-18, T-24.15-15).
	var projects []db.Project
	var err error
	if h.Database.IsServerAdmin(userID) {
		projects, err = h.Database.ListAllProjects()
	} else {
		projects, err = h.Database.ListProjects(userID)
	}
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	if projects == nil {
		projects = []db.Project{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(projects)
}

func (h *ProjectsHandler) handleCreate(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		StoragePath string `json:"storage_path"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if req.Name == "" {
		http.Error(w, `{"error":"name required"}`, http.StatusBadRequest)
		return
	}

	// 22.11-01 (D-10): the create-project picker field is server-validated —
	// a hand-edited nonexistent path is rejected here, fail-closed, instead
	// of being auto-created. Empty stays allowed (managed default location).
	if req.StoragePath != "" {
		abs, err := filepath.Abs(req.StoragePath)
		if err != nil {
			http.Error(w, `{"error":"invalid storage_path"}`, http.StatusBadRequest)
			return
		}
		// 22.11-05 (D-10 rollout, T-22.11-09): containment under the value's
		// own volume root — symlink/junction escapes fail closed.
		root := browseVolumeRoot(abs)
		if rel, relErr := filepath.Rel(root, abs); relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			http.Error(w, `{"error":"invalid storage_path"}`, http.StatusBadRequest)
			return
		} else if _, _, resErr := ResolvePath(root, rel); resErr != nil {
			http.Error(w, `{"error":"invalid storage_path"}`, http.StatusBadRequest)
			return
		}
		fi, err := os.Stat(abs)
		if err != nil || !fi.IsDir() {
			http.Error(w, `{"error":"No se guardó: la ruta no existe en el servidor."}`, http.StatusBadRequest)
			return
		}
		req.StoragePath = abs
	}

	project, err := h.Database.CreateProject(req.Name, req.Description, req.StoragePath, userID)
	if err != nil {
		http.Error(w, `{"error":"failed to create project"}`, http.StatusInternalServerError)
		return
	}

	h.Database.AddProjectMember(project.ID, userID, "/", "rw")

	// D-10: a project created over an existing tree records that content's
	// hashes now, so the first delta after creation is small instead of
	// re-sending the whole project. Runs after the project row and the
	// storage directory exist; fail soft — an incomplete cache is
	// recoverable (the next manifest computation overwrites it), a project
	// that cannot be created is not.
	scanStart := time.Now()
	projectDir := projectDirFor(project, h.StorageRoot)
	if err := scanProjectTree(h.Database, project.ID, projectDir); err != nil {
		slog.Warn("project create: manifest cache scan failed",
			"project_id", project.ID, "error", err)
	}
	slog.Info("project create: manifest cache scan done",
		"project_id", project.ID, "duration", time.Since(scanStart))

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(project)
}

// computeManifestFn is the single seam for the project-tree hash pass. Tests
// swap it to simulate a slow or failing scan; production always calls the real
// ComputeManifestCached. handleCreate is deliberately left byte-identical: it
// keeps calling scanProjectTree, which fails soft (D-24.9-26/27).
var computeManifestFn = sync.ComputeManifestCached

// scanProjectTree walks the project tree once and records its hashes in the
// manifest cache, using the same hashing function a later delta would compute
// so the stored hashes are byte-identical. A pre-existing cache entry is
// reused as the incremental-hashing baseline (size+mtime matches skip the
// re-read) rather than re-reading every byte. One scan, at creation,
// synchronously — no background or deferred follow-up.
func scanProjectTree(database *db.Database, projectID int64, projectDir string) error {
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		return err
	}
	baseStr, err := database.GetProjectManifestCache(projectID)
	if err != nil {
		// No cache yet: walk the tree directly with an empty baseline.
		baseStr = ""
	}
	baseline, _ := sync.LoadManifest(baseStr)
	manifest, err := computeManifestFn(projectDir, baseline)
	if err != nil {
		return err
	}
	return database.SetProjectManifestCache(projectID, manifest.Marshal())
}

func (h *ProjectsHandler) handleDelete(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	idStr := r.URL.Query().Get("id")
	projectID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project id"}`, http.StatusBadRequest)
		return
	}

	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	if project.OwnerID != userID {
		http.Error(w, `{"error":"only the owner can delete the project"}`, http.StatusForbidden)
		return
	}

	if err := h.Database.DeleteProject(projectID); err != nil {
		http.Error(w, `{"error":"failed to delete project"}`, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"message": "project deleted"})
}

// handleDeleteHostedCopy emits the owner's delete command as one more change in
// the parking queue (D-09/D-19). It reuses the exact ownership guard of
// handleDelete above: only the project owner may delete the hosted copy. The
// hub consumes the command and cleans DB + files + staging with pathguard.
// No absolute filesystem path is returned to the frontend.
func (h *ProjectsHandler) handleDeleteHostedCopy(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	idStr := r.URL.Query().Get("id")
	projectID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project id"}`, http.StatusBadRequest)
		return
	}
	project, err := h.Database.GetProjectByID(projectID)
	if err != nil || project == nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if project.OwnerID != userID {
		http.Error(w, `{"error":"only the owner can delete the hosted copy"}`, http.StatusForbidden)
		return
	}

	ownerDID := ""
	if ident, ierr := NewIdentityHandler(h.Database).GetOrCreateIdentity(); ierr == nil && ident != nil {
		ownerDID = ident.UserID
	}
	// SC3: the hub command carries the project's stable global identity so
	// the custodian purges exactly the remote row that gid names, never a
	// same-int homonym. Empty only when this node cannot resolve it
	// (pre-gid projects), in which case the hub keeps the legacy path.
	globalProjectID := ""
	if gid, gerr := h.Database.GlobalIDForProject(projectID); gerr == nil {
		globalProjectID = strings.TrimSpace(gid)
	}
	payload, jerr := json.Marshal(map[string]interface{}{
		"project_id":        projectID,
		"owner_id":          userID,
		"owner_did":         ownerDID,
		"global_project_id": globalProjectID,
	})
	if jerr != nil {
		http.Error(w, `{"error":"failed to build command"}`, http.StatusInternalServerError)
		return
	}
	if _, err := h.Database.EnqueueChange(projectID, ownerDID, "hub", "owner", "delete_hosted_copy", string(payload), h.Database.ParkingExpiry().Format(time.RFC3339)); err != nil {
		http.Error(w, `{"error":"failed to enqueue deletion"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    "borrado de la copia alojada encolado",
		"queued":     true,
		"project_id": projectID,
	})
}

type ProjectMembersHandler struct {
	Database    *db.Database
	StorageRoot string
	// 22.12-07 (G-22.12-1-4 part 4a): share/token machinery for the
	// cross-machine card-invite leg, mirroring ProjectInviteHandler.
	// Wired in server.go; nil Network falls back to settings/host
	// resolution so handler-level tests stay hermetic.
	JoinSecret []byte
	Port       int
	Network    *NetworkHandler
}

func (h *ProjectMembersHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		h.handleList(w, r)
	case "POST":
		h.handleAdd(w, r)
	case "DELETE":
		h.handleRemove(w, r)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *ProjectMembersHandler) handleList(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	projectIDStr := r.URL.Query().Get("project_id")
	projectID, err := strconv.ParseInt(projectIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project_id"}`, http.StatusBadRequest)
		return
	}

	// Scope check: caller must be member or owner of the project
	member, err := h.Database.GetProjectMember(projectID, userID)
	if err != nil && !h.Database.IsProjectOwner(projectID, userID) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	// If not a member but is owner, allow (owner may not be in project_members)
	if member == nil && !h.Database.IsProjectOwner(projectID, userID) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	members, err := h.Database.GetProjectMembers(projectID, userID)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	// Hosted/remote memberships live in remote_project_members (written by
	// the custodian grant flow and materialized from member_added notices),
	// not in project_members — projecting only local rows made a joined
	// collaborator invisible in the owner's list. Merge approved remote
	// rows as synthesized entries (Remote=true, UserID=0).
	members = appendRemoteMembersForDisplay(h.Database, members, projectID, userID)

	if members == nil {
		members = []db.ProjectMember{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(members)
}

// appendRemoteMembersForDisplay merges approved remote_project_members into
// the local member list as synthesized rows (UserID=0, Remote=true, DID set).
// Rows already represented by a local member (same contact) are skipped, and
// the owner's own remote row is skipped: the projects UNION in
// GetProjectMembers already synthesizes the owner.
func appendRemoteMembersForDisplay(d *db.Database, members []db.ProjectMember, projectID, viewerID int64) []db.ProjectMember {
	if d == nil {
		return members
	}
	remote, err := d.GetRemoteProjectMembers(projectID)
	if err != nil || len(remote) == 0 {
		return members
	}
	localUserIDs := make(map[int64]bool, len(members))
	for _, m := range members {
		if m.UserID > 0 {
			localUserIDs[m.UserID] = true
		}
	}
	for _, rm := range remote {
		if rm.Status != "approved" {
			continue
		}
		role := strings.TrimSpace(rm.Role)
		if strings.EqualFold(role, "owner") {
			continue
		}
		displayName := ""
		if contact, cerr := d.GetContactByDID(viewerID, rm.DID); cerr == nil && contact != nil {
			if contact.RemoteUserID > 0 && localUserIDs[contact.RemoteUserID] {
				continue // already shown as a local member row
			}
			displayName = strings.TrimSpace(contact.DisplayName)
		}
		if displayName == "" {
			displayName = rm.DID
		}
		access := "rw"
		if strings.EqualFold(role, "ro") {
			access = "ro"
		}
		members = append(members, db.ProjectMember{
			ProjectID:   projectID,
			UserID:      0,
			Username:    rm.DID,
			DisplayName: displayName,
			FolderPath:  "/",
			Access:      access,
			Remote:      true,
			DID:         rm.DID,
		})
	}
	return members
}

func (h *ProjectMembersHandler) handleAdd(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	var req struct {
		ProjectID  int64  `json:"project_id"`
		UserID     int64  `json:"user_id"`
		FolderPath string `json:"folder_path"`
		Access     string `json:"access"`
		// 22.12-01 (D-07): the known person's DID, carried like join-accept's
		// JoinerDID so the contact upsert below matches by DID first.
		// Optional: absent or malformed values are tolerated without failing
		// the 201. Never trusted for access — identity-correlation only,
		// stamped after this authenticated owner exchange (T-22.12-01).
		JoinerDID string `json:"joiner_did"`
		// 22.12-07 (G-22.12-1-4 part 4a): cross-machine delivery target.
		// The card general-invite forwards the contact's LAN address here
		// (peer_ip/peer_port from the DID-matched LAN peer). Absent = the
		// historical same-instance local member add, byte-identical below.
		// Present = the ownership-gated share-push leg (token plus peer
		// incoming_shares row), mirroring handleShare. Never a user_id:
		// the local id is meaningless in the peer id space (T-22.12-07-01).
		PeerIP          string `json:"peer_ip"`
		PeerPort        int    `json:"peer_port"`
		PeerTailcatAddr string `json:"peer_tailcat_addr"`
		PeerServerURL   string `json:"peer_server_url"`
		// 22.12-15 (G-22.12-2-6): true only when the request originates from
		// the contact-card "Invitar" action (a genuine peer invite). A local
		// direct-add may carry joiner_did for DID-first contact correlation
		// but must never be treated as the degraded card-invite shape.
		CardInvite bool `json:"card_invite"`
		// 24.6 membership resolution (additive on this existing endpoint):
		// `action:"resolve_membership"` with did + change_id + include/exclude.
		Action   string `json:"action"`
		DID      string `json:"did"`
		ChangeID int64  `json:"change_id"`
		Decision string `json:"decision"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if !h.Database.IsProjectOwner(req.ProjectID, userID) {
		http.Error(w, `{"error":"only the owner can add members"}`, http.StatusForbidden)
		return
	}

	// 24.6-02 (D-24.6-04/09/10/11): resolve a parked change whose real author
	// has no `approved` membership. Connection, membership and change are three
	// separate decisions; this only touches membership + change state, never
	// the contact row. Authority-gated (owner check above); no new route, no
	// new change state, no `approved` change; `include` leaves `parked`;
	// `exclude` rejects canonically with a logged reason. No cascade.
	if strings.TrimSpace(req.Action) == "resolve_membership" {
		h.handleResolveMembership(w, userID, req.ProjectID, req.DID, req.ChangeID, req.Decision)
		return
	}

	// 22.12-15 (G-22.12-2-6): degraded shape — a well-formed joiner_did with
	// no peer address. Refuse truthfully: delivered:false manual-link shape
	// with a minted token, zero AddProjectMember (no phantom row from the
	// foreign remote_user_id), and an INFO slog carrying the degradation
	// signature for live UAT visibility. joiner_did is correlation-only,
	// never access (T-22.12-15-02).
	joinerDid := strings.TrimSpace(req.JoinerDID)
	hasPeer := strings.TrimSpace(req.PeerIP) != "" || req.PeerPort != 0 ||
		strings.TrimSpace(req.PeerTailcatAddr) != "" || strings.TrimSpace(req.PeerServerURL) != ""
	// Degraded card-invite shape: a genuine peer invite (card_invite=true)
	// with a well-formed joiner_did but no network address. Refuse truthfully:
	// delivered:false manual-link shape, zero AddProjectMember (no phantom
	// row from the foreign remote_user_id). A local direct-add (card_invite
	// absent/false, possibly carrying joiner_did for DID-first contact
	// correlation) must never be intercepted here. joiner_did is
	// correlation-only, never access (T-22.12-15-02).
	if req.CardInvite && db.IsDIDShape(joinerDid) && !hasPeer {
		h.refuseDegradedCardInvite(w, userID, req.ProjectID, req.UserID, req.FolderPath, req.Access, joinerDid)
		return
	}

	// 22.12-07: the delivery leg branches here, AFTER the ownership gate
	// so a non-owner attempt 403s before any peer artifact exists
	// (T-22.12-07-02, same gate position as handleShare).
	if strings.TrimSpace(req.PeerIP) != "" || req.PeerPort != 0 ||
		strings.TrimSpace(req.PeerTailcatAddr) != "" || strings.TrimSpace(req.PeerServerURL) != "" {
		h.handleAddCrossMachine(w, r, userID, req.ProjectID, req.UserID, req.FolderPath, req.Access, req.JoinerDID, strings.TrimSpace(req.PeerIP), req.PeerPort, strings.TrimSpace(req.PeerTailcatAddr), strings.TrimSpace(req.PeerServerURL))
		return
	}

	if req.FolderPath == "" {
		req.FolderPath = "/"
	}
	if req.Access == "" {
		req.Access = "rw"
	}

	if err := h.Database.AddProjectMember(req.ProjectID, req.UserID, req.FolderPath, req.Access); err != nil {
		http.Error(w, `{"error":"failed to add member"}`, http.StatusInternalServerError)
		return
	}

	// 22.12-01 (D-07): DID-first contact match with Bind plus verify,
	// mirroring the join-accept path. Every step below is warn-only: a
	// failure never turns this 201 into a 500; it appends one fixed Spanish
	// entry (never raw err text) and member creation stands.
	// BL-04: bind/unify by DID (D-07 merge intact) but NEVER stamp verified
	// here — this path carries a bare self-asserted DID with no exchange at
	// all (the owner types it), so anyone could claim any victim's DID and
	// earn the "verificado" badge (impersonation). The verified stamp stays
	// exclusive to the token-authenticated join/accept round trip (F-UAT-11),
	// where the joiner proves possession of the owner's HMAC invite bearer
	// token; rows bound here read sin verificar until that exchange happens.
	warnings := []string{}
	const memberContactWarning = "No se pudo registrar el contacto del miembro; el miembro se añadió correctamente, pero el contacto no aparecerá unificado en Conexiones."
	if did := strings.TrimSpace(req.JoinerDID); db.IsDIDShape(did) {
		// 22.12-10 (G-22.12-1-2): resolve the display name from the known
		// contact row FIRST (DID match, plan 22.12-08 single-row invariant —
		// the row the merge guarantees exists carries the real name learned
		// from a previous accept), then the local users table. A local
		// users-table miss or a machine username (operator, collab_N_N)
		// degrades to "": the guarded upsert keeps the stored row name, and
		// the neutral display fallback renders instead of a machine string.
		name := ""
		if c, cerr := h.Database.GetContactByDID(userID, did); cerr == nil && c != nil {
			if n := strings.TrimSpace(c.DisplayName); n != "" && !db.RejectsDisplayNameShape(n) {
				name = n
			}
		}
		if name == "" {
			if u, uerr := h.Database.GetUserByID(req.UserID); uerr == nil && u != nil {
				if n := strings.TrimSpace(u.DisplayName.String); n != "" && !db.RejectsDisplayNameShape(n) {
					name = n
				}
			}
		}
		if _, cerr := h.Database.UpsertContactDIDFirst(userID, req.UserID, did, name, "", ""); cerr != nil {
			slog.Warn("projects/members: failed to upsert DID-first contact", "error", cerr)
			warnings = append(warnings, memberContactWarning)
		}
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{"message": "member added", "warnings": warnings})
}

// handleAddCrossMachine delivers a card general-invite to a contact on
// another instance (22.12-07, G-22.12-1-4 part 4a). It reuses the LAN
// share/token machinery (GenerateJoinTokenWithPort plus a share-incoming
// push), never inventing a protocol. Ownership was already checked by the
// caller before this leg runs.
//
// The sent userID is a local id, meaningless in the peer id space: no
// member row is written from it here (membership is minted owner-side at
// accept time through /api/project/join/accept, exactly like the LAN
// share flow) and it never crosses the wire — DID plus address travel
// instead (T-22.12-07-01). joinerDID stays correlation-only for the
// warn-only contact upsert, exactly as on the same-instance path.
func (h *ProjectMembersHandler) handleAddCrossMachine(w http.ResponseWriter, r *http.Request, userID, projectID, contactUserID int64, folderPath, access, joinerDID, peerIP string, peerPort int, peerTailcatAddr, peerServerURL string) {
	// Si el frontend no envió tailcat_addr pero el contacto lo tiene guardado
	// en su fila de BD (por ejemplo, se añadió antes de activar Tailcat),
	// búscalo por DID para poder entregar vía Tailcat entre redes distintas.
	if strings.TrimSpace(peerTailcatAddr) == "" && strings.TrimSpace(joinerDID) != "" {
		_, kt, _, _, rerr := h.Database.ResolveDIDLiveIdentity(userID, joinerDID)
		if rerr == nil {
			peerTailcatAddr = kt
		}
	}

	if peerIP == "" || peerPort <= 0 || peerPort > 65535 {
		// A contact reachable only through its advertised URL or Tailcat
		// tunnel is a normal shape across NAT — not a reason to hand the owner
		// a manual token link.
		if strings.TrimSpace(peerTailcatAddr) == "" && strings.TrimSpace(peerServerURL) == "" {
			http.Error(w, `{"error":"falta una dirección alcanzable del contacto (LAN, URL o Tailcat)"}`, http.StatusBadRequest)
			return
		}
	}

	if len(h.JoinSecret) == 0 {
		http.Error(w, `{"error":"invite signing unavailable"}`, http.StatusInternalServerError)
		return
	}

	if folderPath == "" {
		folderPath = "/"
	}
	if access == "" {
		access = "rw"
	}
	// Project-relative shape, fail-closed like handleShare: the folder
	// travels signed inside the token, so an escape must never be minted.
	cleanFolder, folderOK := cleanShareFolderPath(folderPath)
	if !folderOK {
		http.Error(w, `{"error":"carpeta inválida: usa una ruta dentro del proyecto como / o /footage"}`, http.StatusBadRequest)
		return
	}
	folderPath = cleanFolder

	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	// Server URL the peer dials back on: active tunnel URL wins, else the
	// LAN invite host, else loopback. Same precedence family as the
	// invite/token handlers; no new resolution machinery.
	serverURL := ""
	if h.Network != nil {
		if ext, ok := h.Network.GetInviteURL(); ok {
			serverURL = ext
		}
	}
	if serverURL == "" && h.Port > 0 {
		host := resolveInviteHostWithDB(h.Database)
		if host == "" {
			host = "127.0.0.1"
		}
		if h.Network != nil {
			h.Network.mu.RLock()
			serverURL = h.Network.lanURL(host, h.Port)
			h.Network.mu.RUnlock()
		} else {
			serverURL = localNodeURL(h.Database, host, h.Port)
		}
	}
	if serverURL == "" {
		http.Error(w, `{"error":"no se pudo resolver la URL de invitación en este equipo"}`, http.StatusInternalServerError)
		return
	}

	tcAddr := ""
	tcPort := 0
	if h.Network != nil {
		tcAddr = h.Network.TailcatAddrForInvite()
		if tcAddr != "" {
			tcPort = h.Port
		}
	}

	// La URL del token debe ser la de QUIÉN LO FIRMA (la autoridad): el
	// join/accept se valida en /api/project/join/accept con SU join_secret.
	// El custodio viaja DENTRO del token como custodian_url firmado, para que
	// el aceptador offline sepa dónde bajar sin preguntarle a la autoridad.

	expiresAt := h.Database.ParkingExpiry()
	// The invitation token is the single grant. It is signed by this authority
	// (Ed25519) so the custodio and a sleeping collaborator can verify it
	// without a second delegation credential or the local join_secret. Its
	// lifetime follows the parking row, not the 15-minute push TTL.
	identity, err := NewIdentityHandler(h.Database).GetOrCreateIdentity()
	if err != nil || identity == nil {
		http.Error(w, `{"error":"no se pudo firmar la invitación con la identidad de la autoridad"}`, http.StatusInternalServerError)
		return
	}
	// The verified custodian URL comes from the same remote_projects row that
	// mintInviteForProject reads for the Tailcat identity and exact port: one
	// verified triple, no parallel credential decision and no fifth mint.
	localCertFP := ""
	if h.Network != nil && h.Network.tlsCertPath != "" {
		if fp, fpErr := caThumbprint(h.Network.tlsCertPath); fpErr == nil {
			localCertFP = fp
		}
	}
	token, _, _, _, _, mintErr := mintInviteForProject(
		h.Database, h.JoinSecret, identity, serverURL, project.Name, projectID,
		folderPath, access, joinerDID, expiresAt, tcAddr, tcPort, localCertFP)
	if mintErr != nil {
		http.Error(w, `{"error":"`+mintErr.Error()+`"}`, http.StatusBadRequest)
		return
	}
	// Persist owner-side so Gestión de Miembros lists it as Pendiente
	// until accepted. Delivery to the peer is the critical path; a
	// failed INSERT only hides the row in the modal (handleShare rule).
	if err := h.Database.AddShareInvite(token, projectID, userID, folderPath, access, expiresAt, serverURL); err != nil {
		slog.Warn("projects/members: failed to persist card-invite", "error", err)
	}

	// DID-first contact correlation, warn-only: identical contract to the
	// same-instance path (never trusted for access, never verified here).
	warnings := []string{}
	const memberContactWarning = "No se pudo registrar el contacto del miembro; el miembro se añadió correctamente, pero el contacto no aparecerá unificado en Conexiones."
	if did := strings.TrimSpace(joinerDID); db.IsDIDShape(did) {
		name := ""
		// Only resolve a name from a real local user (contactUserID > 0).
		// Server contacts have no local user_id (0); resolving from user 0
		// would return the operator's name, clobbering the server's identity.
		if contactUserID > 0 {
			if u, uerr := h.Database.GetUserByID(contactUserID); uerr == nil && u != nil {
				name = u.DisplayName.String
				if name == "" {
					name = u.Username
				}
			}
		}
		if _, cerr := h.Database.UpsertContactDIDFirst(userID, contactUserID, did, name, "", ""); cerr != nil {
			slog.Warn("projects/members: failed to upsert DID-first contact", "error", cerr)
			warnings = append(warnings, memberContactWarning)
		}
	}

	// Payload identical to handleShare's: token plus addresses, from_name
	// for the peer's inbox row — never the local user_id (T-22.12-07-01).
	shareData := map[string]interface{}{
		"token":        token,
		"server_url":   serverURL,
		"project_id":   project.ID,
		"project_name": project.Name,
		"folder_path":  folderPath,
		"access":       access,
		"expires_at":   expiresAt.Format(time.RFC3339),
		"tc_addr":      tcAddr,
		"tc_port":      tcPort,
		"from_name":    shareFromName(h.Database),
	}
	base := map[string]interface{}{"warnings": warnings}

	peerLabel := firstNonEmpty(peerIP, peerServerURL, peerTailcatAddr)

	// 23.18-09: the delivery mechanism for project invitations issued from
	// Conexiones is no longer the direct POST to the peer's share-incoming
	// endpoint. The authority parks a signed project_invite in the custodio's
	// single parking queue over the existing authenticated sync hop (Basic
	// Auth server-to-server; the browser keeps only the gate cookie). The
	// manual link is kept solely as the explicit fallback when that hop fails.
	// Registrar al colaborador como miembro activo (approved) del proyecto
	// SIEMPRE, independientemente de si el custodio está disponible o no.
	// El propietario ha decidido invitarlo; no hace falta que el colaborador
	// acepte la invitación para ser miembro. El propietario puede revocarlo
	// después si se arrepiente.
	if strings.TrimSpace(joinerDID) != "" && db.IsDIDShape(joinerDID) {
		if err := h.Database.AddRemoteProjectMember(project.ID, nil, joinerDID, "collaborator", "approved"); err != nil {
			slog.Warn("projects/members: failed to add remote project member as approved", "project_id", project.ID, "did", joinerDID, "error", err)
		}
	}

	if parkCardInviteInCustodian(h, project, joinerDID, token, folderPath, access, expiresAt,
		shareData, peerIP, peerPort, peerServerURL, peerTailcatAddr, tcAddr, tcPort) {
		slog.Info("projects/members: card invite parked in custodian", "project", project.Name, "recipient", joinerDID)
		base["parked"] = true
		base["delivered"] = true
		base["directDelivered"] = false
		// Local-custodian (LAN direct) case: notify connected peer now.
		if !h.projectHostedElsewhere(project.ID, serverURL) {
			_, _, verifiedURL, _, credOK := custodianSyncCredentials(h.Database, peerServerURL, peerTailcatAddr, project.ID)
			if !credOK || strings.TrimSpace(verifiedURL) == "" {
				shareBody, signErr := signShareIncoming(h.Database, crypto.SignedPayload{
					ToDID:         strings.TrimSpace(joinerDID),
					Token:         token,
					ServerURL:     serverURL,
					FromServerURL: serverURL,
					ProjectID:     project.ID,
					ProjectName:   project.Name,
					FolderPath:    folderPath,
					Access:        access,
					ExpiresAt:     expiresAt.Format(time.RFC3339),
					TcAddr:        tcAddr,
					TcPort:        tcPort,
					FromName:      shareFromName(h.Database),
				})
				if signErr != nil {
					slog.Warn("projects/members: could not sign direct share-incoming", "error", signErr)
				} else {
					targets := peerPostTargets(h.Port, peerIP, peerPort, peerServerURL, peerTailcatAddr, 0)
					if resp, err := postJSONToTargets(targets, "/api/network/share-incoming", shareBody); err == nil && resp != nil {
						_, _ = io.Copy(io.Discard, resp.Body)
						resp.Body.Close()
						base["message"] = fmt.Sprintf("Invitación enviada a %s", peerLabel)
						base["directDelivered"] = true
						base["token"] = token
						base["server_url"] = serverURL
						base["tc_addr"] = tcAddr
						base["tc_port"] = tcPort
						w.WriteHeader(http.StatusCreated)
						json.NewEncoder(w).Encode(base)
						return
					}
					slog.Warn("projects/members: parked locally but peer push failed; collaborator will see it on pull", "project_id", project.ID, "recipient", joinerDID)
				}
			}
		}
		base["message"] = "Invitación enviada al custodio; aparecerá en los Pendientes del colaborador al despertar."
		base["token"] = token
		base["server_url"] = serverURL
		base["tc_addr"] = tcAddr
		base["tc_port"] = tcPort
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(base)
		return
	}

	// The custodio itself could not be reached. Report that honestly and hand
	// the authority-signed link back as an explicit fallback (INV-12) — never
	// claim the invitation was delivered.
	slog.Warn("projects/members: custodian hop unreachable for card invite", "peer", peerLabel)
	base["message"] = "No se pudo entregar la invitación al custodio; usa el enlace para invitar manualmente"
	base["delivered"] = false
	base["parked"] = false
	base["directDelivered"] = false
	base["token"] = token
	base["server_url"] = serverURL
	base["tc_addr"] = tcAddr
	base["tc_port"] = tcPort
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(base)
}

// The deferred invitation no longer mints a parallel Ed25519 delegation.
// GenerateAuthorityJoinToken signs the invitation itself with the authority
// identity, so its holder can verify it without a second credential, a
// hand-seeded owner binding or a separate TTL. The token's exp already follows
// ParkingExpiry(), the same window as the parked row.

// custodianSyncCredentials resolves the Basic Auth principal stored for the
// owner-to-custodian sync hop. It is the already-registered remote_projects
// row — no credential is invented here (INV-01/10). The custodian is
// identified by its verified server URL OR by its Tailcat address (WR-09-01):
// a Tailcat-only contact has neither peer_ip nor peer_port, so reassembling
// "http://%s:%d" from them would yield an empty-host URL and no credentials.
// The validated URL is returned alongside the pair: it is the ONLY address
// allowed to receive those credentials and the signed body (WR-09-02).
// viaTailcat reports which identity matched so the hop can dial the tunnel.
func custodianSyncCredentials(database *db.Database, serverURL, tailcatAddr string, projectID int64) (string, string, string, bool, bool) {
	if database == nil {
		return "", "", "", false, false
	}
	base := strings.TrimSuffix(strings.TrimSpace(serverURL), "/")
	if base != "" {
		if rp, err := database.GetRemoteProject(base, projectID); err == nil && rp != nil && rp.Username != "" && rp.Password != "" {
			return rp.Username, rp.Password, base, false, true
		}
		rows, err := database.ListRemoteProjects()
		if err != nil {
			return "", "", "", false, false
		}
		for _, rp := range rows {
			if strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(rp.ServerURL), "/"), base) && rp.Username != "" && rp.Password != "" {
				return rp.Username, rp.Password, base, false, true
			}
		}
		return "", "", "", false, false
	}
	tc := strings.TrimSpace(tailcatAddr)
	if tc == "" {
		return "", "", "", false, false
	}
	rows, err := database.ListRemoteProjects()
	if err != nil {
		return "", "", "", false, false
	}
	for _, rp := range rows {
		if !strings.EqualFold(strings.TrimSpace(rp.TailcatAddr), tc) || rp.Username == "" || rp.Password == "" {
			continue
		}
		verified := strings.TrimSuffix(strings.TrimSpace(rp.ServerURL), "/")
		if verified == "" {
			continue
		}
		return rp.Username, rp.Password, verified, true, true
	}
	return "", "", "", false, false
}

// postJSONToTargetsWithAuth is the authenticated owner-to-custodian sync hop.
// It accepts exactly one target — the URL already validated against
// remote_projects — and refuses to run otherwise, so an accidentally passed
// peerPostTargets slice can never leak Basic Auth or the signed body to an
// unverified LAN/Tailcat peer (WR-09-02 / T-23.18-22). Any 2xx completes the
// hop; push-to-server answers 202, not 200.
func postJSONToTargetsWithAuth(targets []peerHTTPTarget, path string, body []byte, username, password string) (*http.Response, error) {
	if len(targets) != 1 {
		return nil, fmt.Errorf("authenticated custodian hop requires exactly one verified target")
	}
	target := targets[0]
	req, err := http.NewRequest(http.MethodPost, target.url+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if username != "" || password != "" {
		req.SetBasicAuth(username, password)
	}
	resp, err := target.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return nil, fmt.Errorf("custodian answered %d", resp.StatusCode)
}

// parkCardInviteInCustodian parks the authority-signed invitation in the
// custodio's one parking queue as kind=project_invite. The token IS the grant:
// it is verified by its own Ed25519 signature, so no parallel delegation and
// no hand-seeded owner binding are needed. The recipient is the addressed DID,
// never a local numeric id or "owner".
func parkCardInviteInCustodian(h *ProjectMembersHandler, project *db.Project, joinerDID, token, folderPath, access string, expiresAt time.Time, shareData map[string]interface{}, peerIP string, peerPort int, peerServerURL, peerTailcatAddr, tcAddr string, tcPort int) bool {
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims.ProjectID != project.ID || !strings.EqualFold(strings.TrimSpace(claims.Audience), strings.TrimSpace(joinerDID)) {
		slog.Warn("projects/members: invitation token is not a valid authority grant for this recipient",
			"project_id", project.ID, "recipient", joinerDID, "error", err)
		return false
	}
	ownerDID := claims.Issuer

	// Never generate a project_invite addressed to this same node: when the
	// server (custodio) is treated as a collaborator of a hosted project it
	// must not receive an invitation to itself (ghost invite that confuses
	// the custodian operator).
	localDID, _, _, _, _ := contactRequestIdentityFor(h.Database, h.Network, h.Port)
	if strings.EqualFold(strings.TrimSpace(localDID), strings.TrimSpace(joinerDID)) {
		slog.Info("projects/members: skipping project_invite addressed to this same node",
			"project_id", project.ID, "recipient", joinerDID)
		return false
	}

	targets := peerPostTargets(h.Port, peerIP, peerPort, peerServerURL, peerTailcatAddr, tcPort)

	// The parked payload is identical for the local and remote hops; build it
	// once. The token IS the grant: it is re-verified at redemption (INV-10).
	payload, err := json.Marshal(map[string]interface{}{
		"token":         token,
		"from_did":      ownerDID,
		"to_did":        joinerDID,
		"project_id":    project.ID,
		"project_name":  project.Name,
		"folder_path":   folderPath,
		"access":        access,
		"server_url":    shareData["server_url"],
		"custodian_url": claims.CustodianURL,
		"expires_at":    expiresAt.Format(time.RFC3339),
	})
	if err != nil {
		return false
	}

	// WR-09-01/02: identity first, never a URL reassembled from peer_ip and
	// peer_port. The one resolver returns the validated URL next to the
	// credential pair, so the target and the secret cannot drift apart.
	//
	// peerServerURL/peerTailcatAddr name the CONTACT's own address, not
	// necessarily the project's custodian. When the project is hosted on a
	// distinct custodian, resolve credentials against that custodian
	// (claims.CustodianURL / hosting remote_project row), not the invited
	// contact. When no stored owner-to-custodian sync credential matches, a
	// NON-hosted project means the custodian IS this node (PRODUCT:
	// authority==custodio by default; INV-09/10): park directly in our own
	// single queue instead of degrading to a manual token link. A hosted
	// project still requires the verified remote_projects sync row and
	// otherwise keeps the honest manual-link fallback. No new credential.
	hostedElsewhere := h.projectHostedElsewhere(project.ID, claims.ServerURL)
	credServerURL, credTailcatAddr := peerServerURL, peerTailcatAddr
	if hostedElsewhere {
		credServerURL = strings.TrimSuffix(strings.TrimSpace(claims.CustodianURL), "/")
		credTailcatAddr = ""
	}
	username, password, verifiedURL, viaTailcat, ok := custodianSyncCredentials(h.Database, credServerURL, credTailcatAddr, project.ID)
	if !ok || strings.TrimSpace(verifiedURL) == "" {
		// U3 guard: a project hosted on a DISTINCT custodian must not be
		// parked here when its verified sync row is missing — that created
		// a spurious local project_invite/solicitud. A NON-hosted project
		// has THIS node as its custodian (PRODUCT: authority==custodio by
		// default, INV-09/10), so park the authority-signed token in our
		// single queue instead of degrading to a manual link. Reuses
		// parkInviteLocally: idempotent by token, no member row is
		// manufactured (INV-01/05/10/12).
		if !hostedElsewhere && parkInviteLocally(h.Database, project.ID, joinerDID, string(payload), expiresAt) {
			slog.Info("projects/members: card invite parked in local custodian queue",
				"project_id", project.ID, "recipient", joinerDID)
			return true
		}
		slog.Warn("projects/members: no stored custodian sync credentials",
			"server_url", credServerURL, "tailcat", credTailcatAddr, "project_id", project.ID, "hosted_elsewhere", hostedElsewhere)
		return false
	}
	if len(targets) == 0 {
		return false
	}
	// Only the URL validated against remote_projects may receive Basic Auth
	// or the signed delegation. peerPostTargets stays reserved for the
	// anonymous share-incoming POST; reuse its client only for the exact
	// matching URL, or dial the tunnel when the custodian was identified by
	// its Tailcat address. Every other LAN/Tailcat route is dropped here.
	authTarget := peerHTTPTarget{url: verifiedURL, client: peerPostClient}
	if viaTailcat {
		authTarget = peerHTTPTarget{url: verifiedURL, client: tailcatHTTPClientFn(peerTailcatAddr, tcPort)}
	} else {
		for _, target := range targets {
			if strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(target.url), "/"), verifiedURL) {
				authTarget = target
				break
			}
		}
	}
	// Legacy top-level keys are kept for older peers that still inspect the
	// envelope; the authoritative values ride inside payload for the queue.
	body, err := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"member_did": joinerDID,
		"kind":       "project_invite",
		"payload":    string(payload),
		"token":      token,
		"server_url": shareData["server_url"],
		"tc_addr":    tcAddr,
		"tc_port":    tcPort,
	})
	if err != nil {
		return false
	}
	resp, err := postJSONToTargetsWithAuth([]peerHTTPTarget{authTarget}, "/api/sync/push-to-server", body, username, password)
	if err != nil || resp == nil {
		slog.Warn("projects/members: custodio push-to-server hop failed", "server", verifiedURL, "tailcat", viaTailcat, "error", err)
		return false
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return true
}

// projectHostedElsewhere reports whether the project lives on a DISTINCT
// custodian (a live remote_projects hosting row that does not point back at
// this node), reusing the single resolution mintInviteForProject uses. When
// false, this node is its own custodian and can park locally (INV-01/02/10).
func (h *ProjectMembersHandler) projectHostedElsewhere(projectID int64, ownURL string) bool {
	hosted, _, _, _, _ := hostedInviteCustodian(h.Database, projectID, ownURL)
	return hosted
}

// parkInviteLocally enqueues a kind=project_invite row in THIS node's single
// parking queue, mirroring handlePushToServer's project_invite branch. Used
// when the custodian IS this node (non-hosted project): no self syncAuth hop,
// no new credential, no parallel queue (INV-05/06/10). Admission stays
// fail-closed at redemption — the parked token is re-verified then; we never
// manufacture a member row. Idempotent like handlePushToServer (UAT-01).
func parkInviteLocally(database *db.Database, projectID int64, memberDID, payload string, expiresAt time.Time) bool {
	if database == nil {
		return false
	}
	memberDID = strings.TrimSpace(memberDID)
	if memberDID == "" {
		return false
	}
	if existingID, found := existingParkedInvite(database, projectID, memberDID); found {
		slog.Info("inbox: duplicate project_invite ignored", "id", existingID, "project_id", projectID)
		return true
	}
	expires := expiresAt.Format(time.RFC3339)
	id, err := database.EnqueueInboxReceived(projectID, memberDID, "project_invite", payload, expires)
	if err != nil {
		slog.Warn("projects/members: local parking enqueue failed", "project_id", projectID, "error", err)
		return false
	}
	if _, uerr := database.Exec(
		`UPDATE parking SET recipient = ?, dest_did = ? WHERE id = ? AND source = 'pending_inbox' AND kind = 'project_invite'`,
		memberDID, memberDID, id); uerr != nil {
		slog.Warn("projects/members: local parking recipient update failed", "project_id", projectID, "error", uerr)
		return false
	}
	slog.Info("projects/members: card invite parked in custodian", "project_id", projectID, "recipient", memberDID, "local", true)
	return true
}

// refuseDegradedCardInvite handles the degraded card-invite shape: a
// well-formed joiner_did with no peer address. It mints a manual-link token
// (same envelope as handleAddCrossMachine) but never pushes to the peer and
// never writes a member row — zero phantom rows from the foreign remote_user_id.
// joiner_did is correlation-only, never access (T-22.12-15-02).
func (h *ProjectMembersHandler) refuseDegradedCardInvite(w http.ResponseWriter, userID, projectID, contactUserID int64, folderPath, access, joinerDID string) {
	if len(h.JoinSecret) == 0 {
		http.Error(w, `{"error":"invite signing unavailable"}`, http.StatusInternalServerError)
		return
	}
	if folderPath == "" {
		folderPath = "/"
	}
	if access == "" {
		access = "rw"
	}
	// Project-relative shape, fail-closed like handleShare.
	cleanFolder, folderOK := cleanShareFolderPath(folderPath)
	if !folderOK {
		http.Error(w, `{"error":"carpeta inválida: usa una ruta dentro del proyecto como / o /footage"}`, http.StatusBadRequest)
		return
	}
	folderPath = cleanFolder

	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	// Server URL the peer dials back on: active tunnel URL wins, else the
	// LAN invite host, else loopback.
	serverURL := ""
	if h.Network != nil {
		if ext, ok := h.Network.GetInviteURL(); ok {
			serverURL = ext
		}
	}
	if serverURL == "" && h.Port > 0 {
		host := resolveInviteHostWithDB(h.Database)
		if host == "" {
			host = "127.0.0.1"
		}
		if h.Network != nil {
			h.Network.mu.RLock()
			serverURL = h.Network.lanURL(host, h.Port)
			h.Network.mu.RUnlock()
		} else {
			serverURL = localNodeURL(h.Database, host, h.Port)
		}
	}
	if serverURL == "" {
		http.Error(w, `{"error":"no se pudo resolver la URL de invitación en este equipo"}`, http.StatusInternalServerError)
		return
	}

	tcAddr := ""
	tcPort := 0
	if h.Network != nil {
		tcAddr = h.Network.TailcatAddrForInvite()
		if tcAddr != "" {
			tcPort = h.Port
		}
	}

	// La URL del token debe ser la de QUIÉN LO FIRMA (la autoridad): el
	// join/accept se valida en /api/project/join/accept con SU join_secret.
	// El custodio viaja DENTRO del token como custodian_url firmado, para que
	// el aceptador offline sepa dónde bajar sin preguntarle a la autoridad.

	expiresAt := h.Database.ParkingExpiry()
	// The invitation token is the single grant. It is signed by this authority
	// (Ed25519) so the custodio and a sleeping collaborator can verify it
	// without a second delegation credential or the local join_secret. Its
	// lifetime follows the parking row, not the 15-minute push TTL.
	identity, err := NewIdentityHandler(h.Database).GetOrCreateIdentity()
	if err != nil || identity == nil {
		http.Error(w, `{"error":"no se pudo firmar la invitación con la identidad de la autoridad"}`, http.StatusInternalServerError)
		return
	}
	// Degraded shape: no peer address was supplied, so the shared mint
	// resolves the custodio from the already-registered hosted project. A
	// hosted project without a custodian Tailcat identity fails closed here.
	localCertFP := ""
	if h.Network != nil && h.Network.tlsCertPath != "" {
		if fp, fpErr := caThumbprint(h.Network.tlsCertPath); fpErr == nil {
			localCertFP = fp
		}
	}
	token, _, _, _, _, mintErr := mintInviteForProject(
		h.Database, h.JoinSecret, identity, serverURL, project.Name, projectID,
		folderPath, access, joinerDID, expiresAt, tcAddr, tcPort, localCertFP)
	if mintErr != nil {
		http.Error(w, `{"error":"`+mintErr.Error()+`"}`, http.StatusBadRequest)
		return
	}
	// Persist owner-side so Gestión de Miembros lists it as Pendiente until
	// accepted. Delivery to the peer is impossible (degraded shape); the
	// minted token lets the inviter retry manually.
	if err := h.Database.AddShareInvite(token, projectID, userID, folderPath, access, expiresAt, serverURL); err != nil {
		slog.Warn("projects/members: failed to persist card-invite", "error", err)
	}

	// DID-first contact correlation, warn-only: identical contract to the
	// same-instance path (never trusted for access, never verified here).
	if did := strings.TrimSpace(joinerDID); db.IsDIDShape(did) {
		name := ""
		// Only resolve a name from a real local user (contactUserID > 0).
		// Server contacts have no local user_id (0); resolving from user 0
		// would return the operator's name, clobbering the server's identity.
		if contactUserID > 0 {
			if u, uerr := h.Database.GetUserByID(contactUserID); uerr == nil && u != nil {
				name = u.DisplayName.String
				if name == "" {
					name = u.Username
				}
			}
		}
		if _, cerr := h.Database.UpsertContactDIDFirst(userID, contactUserID, did, name, "", ""); cerr != nil {
			slog.Warn("projects/members: failed to upsert DID-first contact", "error", cerr)
		}
	}

	slog.Info("projects/members: card invite degraded shape refused",
		"project", project.Name, "joiner_did", joinerDID,
		"reason", "joiner_did present without peer address")

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    "no se pudo contactar con el equipo del contacto; usa el enlace para invitar manualmente",
		"delivered":  false,
		"token":      token,
		"server_url": serverURL,
		"tc_addr":    tcAddr,
		"tc_port":    tcPort,
	})
}

// handleResolveMembership resolves a pending membership detected in read
// time (24.6). `include` grants `approved` membership (change stays parked for
// normal review); `exclude` denies membership and canonically rejects this
// change with a logged reason. It never touches contacts, never approves a
// change, never cascades, never writes `approved` as a change state.
func (h *ProjectMembersHandler) handleResolveMembership(w http.ResponseWriter, userID, projectID int64, didRaw string, changeID int64, decision string) {
	if projectID <= 0 || changeID <= 0 {
		http.Error(w, `{"error":"project_id y change_id son obligatorios"}`, http.StatusBadRequest)
		return
	}
	did := normalizeInviteDID(strings.TrimSpace(didRaw))
	if !db.IsDIDShape(did) {
		http.Error(w, `{"error":"did inválido"}`, http.StatusBadRequest)
		return
	}
	if decision != "include" && decision != "exclude" {
		http.Error(w, `{"error":"decision debe ser include o exclude"}`, http.StatusBadRequest)
		return
	}

	change, err := h.Database.GetPendingChange(changeID)
	if err != nil || change == nil {
		http.Error(w, `{"error":"change not found"}`, http.StatusNotFound)
		return
	}
	if change.ProjectID != projectID {
		http.Error(w, `{"error":"change not found"}`, http.StatusNotFound)
		return
	}

	m, merr := h.Database.GetRemoteProjectMember(projectID, did)
	memberExists := merr == nil && m != nil
	memberWriteDID := did
	if memberExists {
		memberWriteDID = m.DID
	}

	if decision == "include" {
		if err := h.Database.AddRemoteProjectMember(projectID, nil, did, "collaborator", "approved"); err != nil {
			http.Error(w, `{"error":"no se pudo otorgar membresía"}`, http.StatusInternalServerError)
			return
		}
		if err := addProjectMemberIfAbsent(h.Database, projectID, change.UserID, "/", "rw"); err != nil {
			slog.Warn("projects/members: failed to grant local member on include", "project_id", projectID, "change_id", changeID, "error", err)
		}
		_ = h.Database.LogActivity(userID, "membership_included", change.TargetPath, "Miembro incluido en el proyecto; el cambio sigue pendiente de decisión")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": "approved", "change_status": "parked"})
		return
	}

	// exclude
	if memberExists && m.Status != "approved" {
		if err := h.Database.UpdateRemoteProjectMemberStatus(projectID, memberWriteDID, "revoked"); err != nil {
			slog.Warn("projects/members: failed to revoke pending member", "project_id", projectID, "error", err)
		}
	}
	if err := h.Database.WithTx(func(tx *sql.Tx) error {
		if err := h.Database.RejectPendingChange(changeID, userID, "", tx); err != nil {
			return err
		}
		return h.Database.LogActivity(change.UserID, "membership_excluded", change.TargetPath, "Miembro no incluido en el proyecto; cambio rechazado por la autoridad", tx)
	}); err != nil {
		http.Error(w, `{"error":"no se pudo rechazar el cambio"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": "revoked", "change_status": "rejected"})
}

// enqueueRevokeMemberOrder parks the owner's revoke decision as one more
// hub command in the parking queue (qt5 Task 3a, delete_hosted_copy
// precedent): the custodian's inbox deliverer executes drainRevokeMember,
// which marks (gid, member_did) revoked or persists a revoked tombstone.
// Best-effort like the member_revoked notice: the owner-side revoke has
// already landed, so an enqueue failure is logged, never fatal here.
func enqueueRevokeMemberOrder(database *db.Database, projectID int64, memberDID string) {
	if database == nil || projectID <= 0 || strings.TrimSpace(memberDID) == "" {
		return
	}
	ownerDID := ""
	if ident, ierr := NewIdentityHandler(database).GetOrCreateIdentity(); ierr == nil && ident != nil {
		ownerDID = ident.UserID
	}
	payload, jerr := json.Marshal(map[string]interface{}{
		"global_project_id": globalProjectIDFor(database, projectID),
		"project_id":        projectID,
		"member_did":        normalizeInviteDID(strings.TrimSpace(memberDID)),
		"owner_did":         ownerDID,
	})
	if jerr != nil {
		slog.Warn("projects/members: failed to build revoke_member order", "project_id", projectID, "error", jerr)
		return
	}
	if _, err := database.EnqueueChange(projectID, ownerDID, "hub", "owner", "revoke_member", string(payload), database.ParkingExpiry().Format(time.RFC3339)); err != nil {
		slog.Warn("projects/members: failed to enqueue revoke_member order", "project_id", projectID, "error", err)
	}
}

// handleRemoveRemoteMember revokes a remote-synthesized member by DID.
// Only the project owner may do it. The membership row is marked revoked
// (kept, so identity-based gates refuse later pushes and a fresh join can
// re-approve), a linked local membership is removed when the contact maps
// to one, and a member_revoked notice is parked for the subject.
func (h *ProjectMembersHandler) handleRemoveRemoteMember(w http.ResponseWriter, r *http.Request, projectID, userID int64, didParam string) {
	if !h.Database.IsProjectOwner(projectID, userID) {
		http.Error(w, `{"error":"only the owner can remove other members"}`, http.StatusForbidden)
		return
	}
	did := normalizeInviteDID(didParam)
	if !db.IsDIDShape(did) {
		http.Error(w, `{"error":"invalid did"}`, http.StatusBadRequest)
		return
	}
	if existing, gerr := h.Database.GetRemoteProjectMember(projectID, did); gerr == nil && existing != nil && strings.EqualFold(strings.TrimSpace(existing.Role), "owner") {
		http.Error(w, `{"error":"cannot remove the owner"}`, http.StatusForbidden)
		return
	}
	matched, err := h.Database.RevokeRemoteProjectMember(projectID, did)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}
	if !matched {
		http.Error(w, `{"error":"member not found"}`, http.StatusNotFound)
		return
	}
	// Defensive: if the contact maps to a local user that also holds a
	// local membership, revoke that too so no gate keeps accepting them.
	if contact, cerr := h.Database.GetContactByDID(userID, did); cerr == nil && contact != nil && contact.RemoteUserID > 0 {
		if rerr := h.Database.RemoveProjectMember(projectID, contact.RemoteUserID, &db.RevokeCleanupOptions{}); rerr != nil {
			slog.Warn("projects/members: linked local membership revoke failed", "project_id", projectID, "error", rerr)
		}
	}
	enqueueMemberRevoked(h.Database, projectID, did)
	// qt5 Task 3a: additionally order the custodian (hub command) to fence
	// this DID there. The custodian only executes the owner's already-taken
	// decision; it never decides membership itself (INV-01/02).
	enqueueRevokeMemberOrder(h.Database, projectID, did)
	if project, perr := h.Database.GetProjectByID(projectID); perr == nil && project != nil {
		_ = h.Database.LogActivity(userID, "member_revoked", project.Name, "Colaborador revocado por el propietario")
	}
	json.NewEncoder(w).Encode(map[string]string{"message": "member removed"})
}

func (h *ProjectMembersHandler) handleRemove(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	projectIDStr := r.URL.Query().Get("project_id")
	projectID, err := strconv.ParseInt(projectIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project_id"}`, http.StatusBadRequest)
		return
	}

	// Remote-synthesized members (hosted/direct collaborators materialized
	// from member_added notices) have no local user_id: their identity here
	// is the DID. The owner revokes them by DID: the remote membership row
	// is marked revoked on THIS node (which gates this node's push/pull
	// acceptance and hides the row from the member list), any linked local
	// membership is removed, and a member_revoked notice is parked for the
	// subject's pull. Owner-only, exactly like the numeric path below.
	if didParam := strings.TrimSpace(r.URL.Query().Get("did")); didParam != "" {
		h.handleRemoveRemoteMember(w, r, projectID, userID, didParam)
		return
	}

	targetUserIDStr := r.URL.Query().Get("user_id")
	targetUserID, err := strconv.ParseInt(targetUserIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid user_id"}`, http.StatusBadRequest)
		return
	}

	// Parse optional cleanup flags (default false for backward compatibility)
	cleanupPending := r.URL.Query().Get("cleanup_pending") == "true"
	cleanupIncoming := r.URL.Query().Get("cleanup_incoming") == "true"
	cleanupExclusions := r.URL.Query().Get("cleanup_exclusions") == "true"
	forceSyncNonPersistent := r.URL.Query().Get("force_sync_non_persistent") == "true"

	isOwner := h.Database.IsProjectOwner(projectID, userID)

	// Two permitted shapes:
	// 1. Owner removing another member (not themselves, not the owner)
	// 2. Member removing themselves
	if isOwner {
		// Owner can remove any non-owner member
		if targetUserID == userID {
			http.Error(w, `{"error":"owner cannot remove themselves via this endpoint"}`, http.StatusForbidden)
			return
		}
		// Check if target is the owner (should not happen since owner is not in project_members, but guard anyway)
		targetMember, err := h.Database.GetProjectMember(projectID, targetUserID)
		if err == nil && targetMember.Access == "owner" {
			http.Error(w, `{"error":"cannot remove the owner"}`, http.StatusForbidden)
			return
		}
	} else {
		// Non-owner can only remove themselves
		if targetUserID != userID {
			http.Error(w, `{"error":"only the owner can remove other members"}`, http.StatusForbidden)
			return
		}
	}

	// Optional force-sync of non-persistent files BEFORE revoke (uses 22-13 logic)
	// Only if membership is still active
	if forceSyncNonPersistent {
		// Verify membership is still active before force-sync
		_, err := h.Database.GetProjectMember(projectID, targetUserID)
		if err != nil {
			http.Error(w, `{"error":"member not found, cannot force-sync"}`, http.StatusBadRequest)
			return
		}
		// Call internal force-push logic for non-persistent files
		if err := h.forcePushNonPersistentForRevoke(projectID, targetUserID, userID); err != nil {
			slog.Warn("revoke: force-sync non-persistent failed", "error", err)
			// Continue with revoke even if force-sync fails (non-blocking)
		}
	}

	// Perform revoke with optional cleanup
	opts := &db.RevokeCleanupOptions{
		PendingChanges:  cleanupPending,
		IncomingChanges: cleanupIncoming,
		Exclusions:      cleanupExclusions,
	}
	if err := h.Database.RemoveProjectMember(projectID, targetUserID, opts); err != nil {
		http.Error(w, `{"error":"failed to remove member"}`, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"message": "member removed"})
}

// forcePushNonPersistentForRevoke enqueues a force-push of all non-persistent
// files for a specific target user before revoking their membership.
// This reuses the logic from handleForcePush (22-13) but scoped to one user.
func (h *ProjectMembersHandler) forcePushNonPersistentForRevoke(projectID, targetUserID, ownerID int64) error {
	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		return err
	}

	// Verify target is a member (not owner)
	if targetUserID == ownerID {
		return fmt.Errorf("cannot force-sync owner")
	}
	_, err = h.Database.GetProjectMember(projectID, targetUserID)
	if err != nil {
		return fmt.Errorf("target user is not a member")
	}

	projectDir := projectDirFor(project, h.StorageRoot)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		return err
	}

	// Get current manifest
	baseStr, _ := h.Database.GetProjectManifestCache(project.ID)
	baseline, _ := sync.LoadManifest(baseStr)
	manifest, err := sync.ComputeManifestCached(projectDir, baseline)
	if err != nil {
		return err
	}
	h.Database.SetProjectManifestCache(project.ID, manifest.Marshal())

	// Get persistent paths to exclude them
	persistent, err := h.Database.ListPersistentPaths(project.ID)
	if err != nil {
		slog.Warn("revoke/force-sync: persistent path lookup failed", "error", err)
		persistent = nil
	}
	persistentSet := make(map[string]bool, len(persistent))
	for _, p := range persistent {
		persistentSet[p] = true
	}

	// Build list of non-persistent paths
	paths := make([]string, 0, len(manifest))
	for p := range manifest {
		if !persistentSet[p] {
			paths = append(paths, p)
		}
	}

	// Filter by target member's section access
	allowed := make([]string, 0, len(paths))
	for _, p := range paths {
		if h.Database.CheckProjectAccess(targetUserID, projectID, p, false) {
			allowed = append(allowed, p)
		}
	}

	// Enqueue force-push intent (same as 22-13)
	if err := h.Database.EnqueueForcePush(project.ID, targetUserID, allowed); err != nil {
		return err
	}

	h.Database.LogActivity(ownerID, "force_push", project.Name,
		fmt.Sprintf("Sincronizacion forzada (pre-revoke) para usuario %d (%d ruta(s))", targetUserID, len(allowed)))

	return nil
}

// KnownMembersHandler es el hub "Conexiones viables" (R22-07): devuelve los
// usuarios de otros proyectos del mismo owner que aún no son miembros del
// proyecto consultado, para invitarlos rápido desde la gestión de miembros.
// Solo el owner del proyecto puede verlos (GET, readonly).
type KnownMembersHandler struct {
	Database *db.Database
}

func (h *KnownMembersHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := GetUserID(r)

	projectIDStr := r.URL.Query().Get("project_id")
	if projectIDStr == "" {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}
	projectID, err := strconv.ParseInt(projectIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project_id"}`, http.StatusBadRequest)
		return
	}

	// Solo el owner consulta el hub: los candidatos se derivan de SUS
	// proyectos, así que un no-owner no tiene nada que ver aquí.
	if !h.Database.IsProjectOwner(projectID, userID) {
		http.Error(w, `{"error":"solo el owner puede ver las conexiones viables"}`, http.StatusForbidden)
		return
	}

	members, err := h.Database.GetKnownMembers(userID, projectID)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}
	if members == nil {
		members = []db.KnownMember{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(members)
}

// ConnectionsHandler sirve la sección "Mis conexiones" del dashboard (22-20):
// el agregado cross-proyecto de lo que el owner ya conoce, con los proyectos
// donde cada persona es invitingible. No necesita project_id porque el
// alcance es el owner entero; aun así es GET y de solo lectura.
type ConnectionsHandler struct {
	Database *db.Database
}

func (h *ConnectionsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	conns, err := h.Database.GetKnownConnections(GetUserID(r))
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}
	if conns == nil {
		conns = []db.KnownConnection{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(conns)
}

type ProjectInviteHandler struct {
	Database   *db.Database
	JoinSecret []byte
	ServerURL  string
	Port       int
	Network    *NetworkHandler
}

func (h *ProjectInviteHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		h.handleList(w, r)
	case "POST":
		h.handleCreate(w, r)
	case "DELETE":
		h.handleDelete(w, r)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *ProjectInviteHandler) handleList(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	projectIDStr := r.URL.Query().Get("project_id")
	if projectIDStr == "" {
		http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
		return
	}

	projectID, err := strconv.ParseInt(projectIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid project_id"}`, http.StatusBadRequest)
		return
	}

	// Scope check: only the owner can list invites for a project
	if !h.Database.IsProjectOwner(projectID, userID) {
		http.Error(w, `{"error":"only the owner can list invites"}`, http.StatusForbidden)
		return
	}

	invites, err := h.Database.ListProjectInvites(projectID)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	if invites == nil {
		invites = []db.ProjectInvite{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(invites)
}

func (h *ProjectInviteHandler) handleCreate(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	var req struct {
		ProjectID      int64  `json:"project_id"`
		TargetUsername string `json:"target_username"`
		TargetPassword string `json:"target_password"`
		FolderPath     string `json:"folder_path"`
		Access         string `json:"access"`
		ExpiresDays    int    `json:"expires_days"`
		// 22.12-01 (D-07): the known person's DID for the general card
		// invite flow. Optional: absent or malformed values are tolerated
		// without failing the 201. Correlation only, never access
		// (T-22.12-01); no verify stamp here — minting an invite is not an
		// authenticated peer exchange.
		JoinerDID string `json:"joiner_did"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if !h.Database.IsProjectOwner(req.ProjectID, userID) {
		http.Error(w, `{"error":"only the owner can create invites"}`, http.StatusForbidden)
		return
	}

	if req.FolderPath == "" {
		req.FolderPath = "/"
	}
	if req.Access == "" {
		req.Access = "rw"
	}
	if req.ExpiresDays == 0 {
		req.ExpiresDays = 7
	}

	project, err := h.Database.GetProjectByID(req.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	// Build server URL: prefer active tunnel URL, fall back to LAN IP
	serverURL := h.ServerURL
	if h.Network != nil {
		if ext, ok := h.Network.GetInviteURL(); ok {
			serverURL = ext
		} else {
			http.Error(w, `{"error":"el tunel de internet no esta listo: espera a que aparezca la URL publica en la pestana Red e intenta de nuevo"}`, http.StatusServiceUnavailable)
			return
		}
	} else if h.Port > 0 {
		if host := resolveInviteHostWithDB(h.Database); host != "" {
			if h.Network != nil {
				h.Network.mu.RLock()
				serverURL = h.Network.lanURL(host, h.Port)
				h.Network.mu.RUnlock()
			} else {
				serverURL = localNodeURL(h.Database, host, h.Port)
			}
		}
	}

	expiresAt := time.Now().AddDate(0, 0, req.ExpiresDays)

	tcAddr := ""
	tcPort := 0
	if h.Network != nil {
		// La identidad tailcat se genera automáticamente en la primera
		// invitación (sin paso manual obligatorio): esa misma invitación ya
		// lleva la conexión que sobrevive a cambios de red. El puerto tailcat
		// es el puerto HTTP del owner, que es el que el servidor tailcat
		// embebido sirve — el server_url público (frp) lleva el puerto del
		// vhost, que NO coincide, por eso viaja firmado en el token.
		tcAddr = h.Network.TailcatAddrForInvite()
		if tcAddr != "" {
			tcPort = h.Port
		}
	}

	// The manual-link invitation is the same self-verifiable grant: signed by
	// the authority, addressed to the joiner DID, and carrying the custodian
	// address so a late wake does not depend on the authority being alive.
	identity, identityErr := NewIdentityHandler(h.Database).GetOrCreateIdentity()
	if identityErr != nil || identity == nil {
		http.Error(w, `{"error":"no se pudo firmar la invitación con la identidad de la autoridad"}`, http.StatusInternalServerError)
		return
	}
	// The manual link is the fourth and last mint: same shared triple, same
	// fail-closed rule as Conexiones and the two card entries.
	localCertFP := ""
	if h.Network != nil && h.Network.tlsCertPath != "" {
		if fp, fpErr := caThumbprint(h.Network.tlsCertPath); fpErr == nil {
			localCertFP = fp
		}
	}
	signedToken, _, _, _, _, mintErr := mintInviteForProject(
		h.Database, h.JoinSecret, identity, serverURL, project.Name, req.ProjectID,
		req.FolderPath, req.Access, req.JoinerDID, expiresAt, tcAddr, tcPort, localCertFP)
	if mintErr != nil {
		http.Error(w, `{"error":"`+mintErr.Error()+`"}`, http.StatusBadRequest)
		return
	}

	// Persist the invitation so Gestión de Miembros lists it as Pendiente
	// (and later Vencida/Usada) with the full share link.
	if err := h.Database.AddShareInvite(signedToken, req.ProjectID, userID, req.FolderPath, req.Access, expiresAt, serverURL); err != nil {
		http.Error(w, `{"error":"failed to store invite: `+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	// 22.12-01 (D-07): inviting a known contact by DID refreshes their
	// DID-keyed row in place, so the invite path produces zero new contact
	// rows. Warn-only with one fixed Spanish entry; the mint stands on
	// failure. Unknown DIDs seed a pending-first-encounter row with the
	// D-25 auto-default name (same shape as the +Nuevo Contacto DID paste).
	warnings := []string{}
	const inviteContactWarning = "No se pudo registrar el contacto de la invitación; la invitación se creó correctamente, pero el contacto no aparecerá unificado en Conexiones."
	if did := strings.TrimSpace(req.JoinerDID); db.IsDIDShape(did) {
		name := ""
		if existing, rerr := h.Database.GetContacts(userID); rerr == nil {
			for _, c := range existing {
				if c.DID == did {
					name = c.DisplayName
					break
				}
			}
		}
		if name == "" && len(did) >= 8 {
			name = "Usuario " + did[len(did)-8:]
		}
		if _, cerr := h.Database.UpsertContactByDID(userID, did, name, "", ""); cerr != nil {
			slog.Warn("projects/invites: failed to refresh DID contact", "error", cerr)
			warnings = append(warnings, inviteContactWarning)
		}
	}

	type InviteResponse struct {
		Token       string   `json:"token"`
		ProjectID   int64    `json:"project_id"`
		ProjectName string   `json:"project_name"`
		FolderPath  string   `json:"folder_path"`
		Access      string   `json:"access"`
		ExpiresAt   string   `json:"expires_at"`
		ServerURL   string   `json:"server_url"`
		TcAddr      string   `json:"tc_addr,omitempty"`
		Warnings    []string `json:"warnings"`
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(InviteResponse{
		Token:       signedToken,
		ProjectID:   req.ProjectID,
		ProjectName: project.Name,
		FolderPath:  req.FolderPath,
		Access:      req.Access,
		ExpiresAt:   expiresAt.Format(time.RFC3339),
		ServerURL:   serverURL,
		TcAddr:      tcAddr,
		Warnings:    warnings,
	})
}

// handleDelete cancela una invitación pendiente. Solo el owner del proyecto
// puede eliminarla; una invitación ya usada (aceptada o rechazada) responde
// 409 para que el owner no pueda borrar silenciosamente el rastro de
// auditoría (T-22-12-01: la carrera owner-borra/collaborator-acepta se corta
// con el check status=pending en el DELETE y en la actualización).
func (h *ProjectInviteHandler) handleDelete(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	projectIDStr := r.URL.Query().Get("project_id")
	inviteIDStr := r.URL.Query().Get("invite_id")
	if projectIDStr == "" || inviteIDStr == "" {
		http.Error(w, `{"error":"project_id e invite_id son obligatorios"}`, http.StatusBadRequest)
		return
	}

	projectID, err := strconv.ParseInt(projectIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"project_id inválido"}`, http.StatusBadRequest)
		return
	}
	inviteID, err := strconv.ParseInt(inviteIDStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invite_id inválido"}`, http.StatusBadRequest)
		return
	}

	if !h.Database.IsProjectOwner(projectID, userID) {
		http.Error(w, `{"error":"solo el owner puede eliminar invitaciones"}`, http.StatusForbidden)
		return
	}

	invite, err := h.Database.GetProjectInvite(projectID, inviteID)
	if err != nil {
		http.Error(w, `{"error":"invitación no encontrada"}`, http.StatusNotFound)
		return
	}

	if invite.Used {
		http.Error(w, `{"error":"la invitación ya fue utilizada y no se puede eliminar"}`, http.StatusConflict)
		return
	}

	// Entre el lookup y el DELETE el colaborador pudo aceptar: el guard
	// used=0 de la query devuelve 0 filas y respondemos 409 como si el
	// estado ya reflejara la aceptación.
	affected, err := h.Database.DeleteProjectInvite(projectID, inviteID)
	if err != nil {
		http.Error(w, `{"error":"error de base de datos"}`, http.StatusInternalServerError)
		return
	}
	if affected == 0 {
		http.Error(w, `{"error":"la invitación ya fue utilizada y no se puede eliminar"}`, http.StatusConflict)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"message": "invitación eliminada"})
}

// hostedSyncCredentials are the Basic Auth credentials a custodio issues for
// a hosted project. The authority stores the pair at host time and hands it
// to collaborators at join time, so the collaborator authenticates against
// the custodio instead of presenting an owner-issued account the custodio
// cannot recognise (the 401 that blocked the E2E flow).
func hostedSyncUserKey(projectID int64) string { return fmt.Sprintf("hosted_sync_user:%d", projectID) }
func hostedSyncPassKey(projectID int64) string { return fmt.Sprintf("hosted_sync_pass:%d", projectID) }

// Global-keyed credential settings. Two owners whose local project id is 1
// must not share one hosted_* pair on the same custodian (G-24.15-5A).
func hostedSyncUserKeyGlobal(globalID string) string {
	return "hosted_sync_user:" + strings.TrimSpace(globalID)
}
func hostedSyncPassKeyGlobal(globalID string) string {
	return "hosted_sync_pass:" + strings.TrimSpace(globalID)
}

// getHostedSyncUserSetting reads the hosted user for a remote project by its
// global identity first, falling back to the legacy local-id key so rows
// created before v64 keep working.
func getHostedSyncUserSetting(d *db.Database, rp *db.RemoteProject) (string, error) {
	if rp != nil && strings.TrimSpace(rp.GlobalProjectID) != "" {
		if v, err := d.GetSetting(hostedSyncUserKeyGlobal(rp.GlobalProjectID)); err == nil && strings.TrimSpace(v) != "" {
			return v, nil
		}
	}
	pid := int64(0)
	if rp != nil {
		pid = rp.ProjectID
	}
	return d.GetSetting(hostedSyncUserKey(pid))
}

func getHostedSyncPassSetting(d *db.Database, rp *db.RemoteProject) (string, error) {
	if rp != nil && strings.TrimSpace(rp.GlobalProjectID) != "" {
		if v, err := d.GetSetting(hostedSyncPassKeyGlobal(rp.GlobalProjectID)); err == nil && strings.TrimSpace(v) != "" {
			return v, nil
		}
	}
	pid := int64(0)
	if rp != nil {
		pid = rp.ProjectID
	}
	return d.GetSetting(hostedSyncPassKey(pid))
}

func ensureHostedSyncCredentials(d *db.Database, projectID int64, globalID ...string) (string, string, error) {
	gid := ""
	if len(globalID) > 0 {
		gid = strings.TrimSpace(globalID[0])
	}
	userKey, passKey := hostedSyncUserKey(projectID), hostedSyncPassKey(projectID)
	if gid != "" {
		userKey, passKey = hostedSyncUserKeyGlobal(gid), hostedSyncPassKeyGlobal(gid)
	}
	user, _ := d.GetSetting(userKey)
	pass, _ := d.GetSetting(passKey)
	if user != "" && pass != "" {
		return user, pass, nil
	}
	// Continuity: a pair minted under the legacy local key (host time before
	// the identity travelled in tokens, or a v64 rekey that could not map)
	// IS the project's pair — collaborators may already hold it. Reuse it
	// and copy it under the global keys instead of minting a second pair
	// that would orphan the first.
	if gid != "" {
		if legacyUser, _ := d.GetSetting(hostedSyncUserKey(projectID)); legacyUser != "" {
			if legacyPass, _ := d.GetSetting(hostedSyncPassKey(projectID)); legacyPass != "" {
				_ = d.SetSetting(userKey, legacyUser)
				_ = d.SetSetting(passKey, legacyPass)
				return legacyUser, legacyPass, nil
			}
		}
	}
	identityKey := fmt.Sprintf("%d", projectID)
	if gid != "" {
		identityKey = gid
	}
	user = "hosted_" + identityKey
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	pass = hex.EncodeToString(buf)
	if _, err := d.CreateUser(user, pass, "user", 0); err != nil {
		return "", "", err
	}
	if err := d.SetSetting(userKey, user); err != nil {
		return "", "", err
	}
	if err := d.SetSetting(passKey, pass); err != nil {
		return "", "", err
	}
	return user, pass, nil
}

// ensureLocalCredentialUser makes an owner-side user with the custodio's
// credentials so the project-member grant can be recorded locally too.
func ensureLocalCredentialUser(d *db.Database, username, password string) (int64, error) {
	var id int64
	if err := d.QueryRow(`SELECT id FROM users WHERE username = ?`, username).Scan(&id); err == nil {
		return id, nil
	}
	u, err := d.CreateUser(username, password, "user", 0)
	if err != nil {
		return 0, err
	}
	return u.ID, nil
}

type ProjectJoinHandler struct {
	Database   *db.Database
	JoinSecret []byte
}

func (h *ProjectJoinHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Error(w, `{"error":"token required"}`, http.StatusBadRequest)
		return
	}

	// LEGACY confined entry (C-03/D-24.3-05): ValidateJoinToken verifies the
	// historical HMAC link ONLY to enter this local project. It never grants a
	// new permission, never amplifies payload.Access, and is not used on any
	// other consumer. Legacy HMAC links scheduled for removal after 2026-12-05
	// (owner decision); no parallel delegation (INV-10/16).
	payload, err := ValidateJoinToken(h.JoinSecret, token)
	if err != nil {
		http.Error(w, `{"error":"invalid or expired token: `+err.Error()+`"}`, http.StatusNotFound)
		return
	}

	// A token minted before the project was hosted carries the authority's
	// own URL. Re-resolve the address at JOIN time, when the owner already
	// holds the custodian row: this makes even a reused pre-hosting link
	// point the collaborator at the custodio (PRODUCT "cadena de custodia",
	// INV-14 "Tailcat primero, LAN como proveedor").
	serverURL := payload.ServerURL
	tcAddr, tcPort := "", 0
	if custURL, custTc, custPort := custodianAddressForProject(h.Database, payload.ProjectID, serverURL); custURL != "" {
		slog.Info("project/join: resolving invite to hosted custodian",
			"project_id", payload.ProjectID, "server_url", custURL)
		serverURL = custURL
		tcAddr, tcPort = custTc, custPort
		if tcAddr != "" && tcPort == 0 {
			if u, uerr := url.Parse(custURL); uerr == nil {
				if p, perr := strconv.Atoi(u.Port()); perr == nil {
					tcPort = p
				}
			}
		}
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"valid":        true,
		"server_url":   serverURL,
		"tc_addr":      tcAddr,
		"tc_port":      tcPort,
		"project_id":   payload.ProjectID,
		"project_name": payload.ProjectName,
		"folder_path":  payload.FolderPath,
		"access":       payload.Access,
		"expires_at":   payload.ExpiresAt,
	})
}

type ProjectJoinAcceptHandler struct {
	Database   *db.Database
	JoinSecret []byte
	// SyncClient is retained for compatibility but no longer used by this
	// handler: 22.10-GAP-GHOST-REMOTE removed the owner-side remote row
	// and its self-pull (the row pointed at self). The joiner drives its
	// own initial pull from its own remote row.
	SyncClient *SyncClient
	// Network feeds the owner tunnel triple in the accept response
	// (22.11-01, D-15). Optional: nil (as in unit tests) means the triple
	// stays empty and the joiner tolerates its absence.
	Network *NetworkHandler
	// Port is the app HTTP port: the tailcat service port that pairs with
	// the tailcat address (same shape as the invite minting in
	// handleCreate — the public server_url port is the vhost one, NOT this).
	Port int
}

func (h *ProjectJoinAcceptHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Token       string `json:"token"`
		DisplayName string `json:"display_name"`
		// 22.11-01 (D-15): the joiner's reachable tunnel pair, stored into
		// the collaborator contact row warn-only. Optional: older
		// joiners/direct browsers send neither and the fill is skipped.
		TailcatAddr string `json:"tailcat_addr"`
		ServerURL   string `json:"server_url"`
		// F-UAT-09 (owner UAT 2026-10-13): the joiner's own DID, bound to
		// the collaborator row so it can verify. Optional, empty tolerated.
		JoinerDID string `json:"joiner_did"`
		// A custodio that accepts the share sends the credentials it will
		// recognise for this hosted project. The authority stores them so
		// later collaborators get an account the custodio actually has.
		HostedSyncUser string `json:"hosted_sync_user"`
		HostedSyncPass string `json:"hosted_sync_pass"`
		// 23.4: contact_request=true signals this is a contact request acceptance,
		// not a project join. The token is a contact-request sentinel.
		ContactRequest bool `json:"contact_request"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	// 23.4: Handle contact request acceptance (project_id=0 sentinel)
	isContactRequest := req.ContactRequest

	var payload *JoinTokenPayload
	var err error
	if isContactRequest {
		// For contact requests, the token is a sentinel (not HMAC-signed).
		// We don't validate it cryptographically; we just need the request
		// to carry the joiner's info. The token format is "contact-request-<userID>-<timestamp>".
		// We still parse it to extract any embedded info, but don't fail on signature.
		// The real authentication is the mutual contact request flow: owner initiated,
		// server accepted, now server notifies owner.
		payload = &JoinTokenPayload{
			ProjectID:   0,
			ProjectName: "Contacto",
		}
	} else {
		// LEGACY confined entry (C-03/D-24.3-05): ValidateJoinToken verifies
		// the historical HMAC link ONLY to accept locally. Membership is
		// granted exactly payload.FolderPath + payload.Access, never widened;
		// legacy HMAC links scheduled for removal after 2026-12-05 (owner
		// decision); no parallel delegation (INV-10/16).
		payload, err = ValidateJoinToken(h.JoinSecret, req.Token)
		if err != nil {
			http.Error(w, `{"error":"invalid or expired token: `+err.Error()+`"}`, http.StatusNotFound)
			return
		}
	}

	// The custodio's credentials travel in the accept request. Store them on
	// the authority so collaborators that join later receive an account the
	// custodio recognises instead of an owner-only one.
	if !isContactRequest && strings.TrimSpace(req.HostedSyncUser) != "" && req.HostedSyncPass != "" {
		userKey, passKey := hostedSyncUserKey(payload.ProjectID), hostedSyncPassKey(payload.ProjectID)
		if payload.GlobalProjectID != "" {
			userKey, passKey = hostedSyncUserKeyGlobal(payload.GlobalProjectID), hostedSyncPassKeyGlobal(payload.GlobalProjectID)
		}
		_ = h.Database.SetSetting(userKey, req.HostedSyncUser)
		_ = h.Database.SetSetting(passKey, req.HostedSyncPass)
	}

	warnings := []string{}
	const inviteWarning = "No se pudo marcar la invitación como usada; podría seguir apareciendo como pendiente, pero el proyecto se unió correctamente."
	const activityWarning = "No se pudo registrar la actividad de unión; el proyecto se unió correctamente, pero no aparecerá en el historial."
	const contactWarning = "No se pudo registrar el contacto en el propietario; el proyecto se unió correctamente, pero el contacto no aparecerá en Conexiones."
	const displayNameWarning = "No se pudo aplicar el nombre visible del colaborador; el proyecto se unió correctamente, pero el miembro mostrará su nombre por defecto."
	const contactTunnelWarning = "No se pudo guardar la dirección de conexión del colaborador; el proyecto se unió correctamente, pero el contacto no mostrará su dirección alcanzable."

	var creds *db.CollaboratorCredentials
	if !isContactRequest {
		// If the project is hosted, hand out the custodio's credentials: the
		// collaborator will authenticate against the custodio, not the owner.
		// Read through the global-preferring helpers (the pair above was just
		// stored global-keyed when the token carries the identity) — a
		// local-key-only read here missed it and silently fell through to
		// owner-local credentials the custodio does not recognise.
		hostedIdentity := &db.RemoteProject{ProjectID: payload.ProjectID, GlobalProjectID: payload.GlobalProjectID}
		hostedUser, _ := getHostedSyncUserSetting(h.Database, hostedIdentity)
		hostedPass, _ := getHostedSyncPassSetting(h.Database, hostedIdentity)
		if hostedUser != "" && hostedPass != "" {
			uid, uerr := ensureLocalCredentialUser(h.Database, hostedUser, hostedPass)
			if uerr != nil {
				http.Error(w, `{"error":"failed to prepare hosted credentials"}`, http.StatusInternalServerError)
				return
			}
			creds = &db.CollaboratorCredentials{UserID: uid, Username: hostedUser, Password: hostedPass}
		} else {
			creds, err = h.Database.EnsureCollaboratorUser(payload.ProjectID, payload.FolderPath, payload.Access)
			if err != nil {
				http.Error(w, `{"error":"failed to create/join member"}`, http.StatusInternalServerError)
				return
			}
		}

		// 24.6-01 token lifecycle: single-use, consumed at real membership
		// materialization. Check BEFORE writing membership. Consumed +
		// already-member retries are traced `rechazado_ya_usado`, not blocked;
		// consumed + NOT member rejects honestly. Strict reuse rejection
		// applies here (join/accept), not in `handlePush`. Additive sha256
		// fingerprint; raw token never persisted or logged; passive validation
		// never reaches this point. `MarkProjectInviteUsed` stays intact.
		tokenConsume := !isContactRequest && payload.ProjectID > 0
		consumerDID := normalizeInviteDID(req.JoinerDID)
		if !db.IsDIDShape(consumerDID) {
			consumerDID = normalizeInviteDID(creds.Username)
			if !db.IsDIDShape(consumerDID) {
				consumerDID = ""
			}
		}
		// 24.7-03: el token de invitación está ligado al DID del destinatario
		// (aud). El holder (joiner_did) debe coincidir con aud; si no, el
		// canje falla antes de consumir el token o materializar la membresía.
		// Los tokens sin holder identificado (joiner_did vacío) y los tokens
		// legacy sin destinatario (aud vacío) no se ven afectados: la
		// vinculación estricta se aplica solo cuando ambos se conocen.
		if consumerDID != "" && strings.TrimSpace(payload.Audience) != "" &&
			!strings.EqualFold(normalizeInviteDID(payload.Audience), consumerDID) {
			http.Error(w, `{"error":"Invitación no válida para este destinatario"}`, http.StatusForbidden)
			return
		}

		// 24.7-04 (D-24.7-04): si el holder del token no es un contacto
		// verificado del propietario, se dispara un contact_request dirigido
		// al propietario y el canje NO se completa hasta que el propietario
		// apruebe (fail-closed: sin push/pull/member para ese usuario). El
		// token no se consume, así el titular puede canjear de nuevo una vez
		// el propietario apruebe el contacto.
		if consumerDID != "" {
			ownerID := int64(0)
			if project, gErr := h.Database.GetProjectByID(payload.ProjectID); gErr == nil && project != nil {
				ownerID = project.OwnerID
			}
			isVerifiedContact := false
			if ownerID > 0 {
				if contact, gErr2 := h.Database.GetContactByDID(ownerID, consumerDID); gErr2 == nil && contact != nil && contact.VerifiedAt != "" {
					isVerifiedContact = true
				}
			}
			isMember := false
			if m, mErr := h.Database.GetRemoteProjectMember(payload.ProjectID, consumerDID); mErr == nil && m != nil && m.Status == "approved" {
				isMember = true
			}
			if !isVerifiedContact && !isMember {
				ownerDID := ""
				if ident, identErr := NewIdentityHandler(h.Database).GetOrCreateIdentity(); identErr == nil && ident != nil {
					ownerDID = ident.UserID
				}
				if ownerDID != "" {
					expires := h.Database.ParkingExpiry().Format(time.RFC3339)
					reqMap := map[string]interface{}{
						"holder_did":   consumerDID,
						"project_id":   payload.ProjectID,
						"project_name": payload.ProjectName,
						"from_name":    req.DisplayName,
						"server_url":   req.ServerURL,
						"tailcat_addr": req.TailcatAddr,
						"expires_at":   expires,
					}
					if b, merr := json.Marshal(reqMap); merr == nil {
						if _, qerr := h.Database.EnqueueInbox(0, ownerDID, "contact_request", string(b), expires); qerr != nil {
							slog.Warn("join/accept: failed to park contact_request", "holder_did", consumerDID, "error", qerr)
						} else {
							slog.Info("join/accept: contact_request parked for owner",
								"holder_did", consumerDID, "project_id", payload.ProjectID)
						}
					}
				}
				http.Error(w, `{"error":"El titular no es un contacto verificado del propietario; se ha enviado una solicitud de contacto al propietario. Espere su aprobación antes de unirse al proyecto."}`, http.StatusForbidden)
				return
			}
		}

		alreadyUsedBefore := false
		alreadyMemberBefore := false
		if tokenConsume && consumerDID != "" {
			fp := inviteTokenFingerprint(req.Token)
			alreadyUsedBefore, _ = h.Database.HasInviteTokenOutcome(fp, "consumido")
			if m, merr := h.Database.GetRemoteProjectMember(payload.ProjectID, consumerDID); merr == nil && m != nil && m.Status == "approved" {
				alreadyMemberBefore = true
			}
			if alreadyUsedBefore {
				if terr := h.Database.TraceInviteTokenReuse(fp, payload.ProjectID, consumerDID); terr != nil {
					slog.Warn("join/accept: reuse trace failed", "error", terr)
				}
				slog.Info("invite_token_reuse", "project_id", payload.ProjectID, "consumer_did", consumerDID, "outcome", "rechazado_ya_usado", "already_member", alreadyMemberBefore)
				if !alreadyMemberBefore {
					http.Error(w, `{"error":"Invitación ya usada; solicita una nueva"}`, http.StatusForbidden)
					return
				}
			}
		}

		if err := h.Database.AddProjectMember(payload.ProjectID, creds.UserID, payload.FolderPath, payload.Access); err != nil {
			http.Error(w, `{"error":"failed to join project"}`, http.StatusInternalServerError)
			return
		}

		// The token may be a share-link invitation persisted by the owner's
		// create/share flow: once accepted it must stop showing as Pendiente in
		// Gestión de Miembros, and the used_by/used_at columns record WHO accepted
		// it and when (audit trail, R22-06). Non-fatal — a token minted outside
		// that flow has no row to mark.
		if err := h.Database.MarkProjectInviteUsed(req.Token, creds.UserID); err != nil {
			slog.Warn("join/accept: failed to mark invite used", "error", err)
			warnings = append(warnings, inviteWarning)
		}
		if tokenConsume && consumerDID != "" && !alreadyUsedBefore {
			if inserted, _ := consumeInviteTokenByFingerprint(h.Database, req.Token, payload.ProjectID, consumerDID); inserted {
				slog.Info("invite_token_consumed", "project_id", payload.ProjectID, "consumer_did", consumerDID, "outcome", "consumido")
			}
		}
		// 23.19-10 (Task 5): a redeemed project_invite is fulfilled for its
		// sender. Acknowledge the parked row on this node by its exact token;
		// best-effort, because an ack failure must not undo a valid membership.
		// On a separate custodian the row lives elsewhere and stays until TTL —
		// there is no callback today to reach it.
		if !isContactRequest {
			if _, aerr := h.Database.AcknowledgeDeferredParkingByToken("project_invite", req.Token); aerr != nil {
				slog.Warn("join/accept: deferred invite ack failed", "error", aerr)
			}
		}

		// 22.12-12 (G-22.12-2-1): the display-name step is non-fatal. The member
		// row and the used-invite mark are already committed above, so a hard 400
		// here would leave the membership without a contact row and no way for the
		// joiner to recover — the exact stranding shape this plan removes. An
		// invalid name is skipped (the existing name stands) and records one fixed
		// Spanish warning instead. Validation itself stays authoritative
		// (22.12-10 rename rules): UpdateDisplayName rejects and we keep going.
		displayName := req.DisplayName
		if displayName != "" {
			if err := h.Database.UpdateDisplayName(creds.UserID, displayName); err != nil {
				slog.Warn("join/accept: invalid display name skipped", "error", err)
				warnings = append(warnings, displayNameWarning)
				displayName = ""
			}
		}
		if displayName == "" {
			displayName = creds.Username
		}

		// Log the join activity with the actor's display_name
		if err := h.Database.LogActivity(creds.UserID, "join", payload.ProjectName,
			fmt.Sprintf("%s se unió al proyecto", displayName)); err != nil {
			slog.Warn("join/accept: failed to log join activity", "error", err)
			warnings = append(warnings, activityWarning)
		}
	} else {
		// Contact request: no project membership, just create mutual contact
		creds = &db.CollaboratorCredentials{
			Username: req.DisplayName,
			UserID:   0, // No local user for server contact
		}
	}

	// Auto-create contact for the local operator (this instance's user)
	// linking to the remote collaborator/server that just joined/accepted.
	// The operator is typically user ID 1 (first user), but we resolve it from settings.
	// 22.10-01 tracer (D-06): warn-only step. Member creation above is the
	// hard path — a skipped or failed contact write stays visible to the
	// accepting user via the warnings array, never silent. Fixed Spanish
	// template, never raw err text (T-22.10-01).
	operatorID, err := h.Database.GetOperatorUserID()
	if err != nil || operatorID <= 0 {
		// Fallback to first available user (mirrors upsertOwnerContact).
		if users, lerr := h.Database.ListUsers(); lerr == nil && len(users) > 0 {
			operatorID = users[0].ID
			err = nil
		}
	}
	if err != nil || operatorID <= 0 {
		warnings = append(warnings, contactWarning)
	} else if !isContactRequest && operatorID == creds.UserID {
		warnings = append(warnings, contactWarning)
	} else {
		// Use the collaborator/server's display_name if provided, otherwise their username
		contactDisplayName := req.DisplayName
		if contactDisplayName == "" {
			contactDisplayName = creds.Username
		}
		// 22.11-01 (D-15): the joiner tunnel pair from the accept request
		// binds to the collaborator row via the same COALESCE pattern —
		// empty values never clobber. Warn-only like every post-member
		// step above: a failure appends one fixed Spanish entry, never a
		// 500. Absent pair (older joiners) skips the tunnel template and
		// keeps the legacy contact warning.
		if did := strings.TrimSpace(req.JoinerDID); db.IsDIDShape(did) {
			if !isContactRequest {
				// 22.12-08 (G-22.12-1-5): fold a same-membership stranded
				// DID-less row — minted by a pre-fix DID-less accept for
				// this membership (EnsureCollaboratorUser re-adopts the
				// member id, so the orphan shares creds.UserID) — into
				// the DID row BEFORE the upsert below: the upsert's
				// placeholder adoption would otherwise collide with the
				// orphan's live remote id on the (local, remote) unique
				// index. With no survivor present this degrades to the
				// BindContactDID backfill; with no orphan it is a no-op.
				// Warn-only like every post-member step: the merge writes
				// its own activity row on success (T-22.12-08-03), a
				// failure never fails the join. One-way per D-07: undoing
				// needs a row re-split.
				if keptID, merged, merr := h.Database.MergeStrandedContactIntoDID(operatorID, creds.UserID, did); merr != nil {
					slog.Warn("join/accept: failed to merge stranded contact", "error", merr)
				} else if merged {
					slog.Info("join/accept: merged stranded DID-less contact into DID row", "survivor_id", keptID, "membership", creds.UserID)
				}
			}
			// For contact requests, the joiner is the SERVER, so we use its DID
			// to create a contact for the server on the owner side. The server
			// has no local user on this instance, so it must NEVER be given a
			// real user id / project membership: use the DID-keyed contact path
			// (negative placeholder remote_user_id) instead of the
			// collaborator path, so it can never be mistaken for a project
			// member or collaborator.
			if _, err := h.Database.UpsertContactByDID(operatorID, did, contactDisplayName, req.TailcatAddr, req.ServerURL); err != nil {
				slog.Warn("join/accept: failed to create contact", "error", err)
				if req.TailcatAddr != "" || req.ServerURL != "" {
					warnings = append(warnings, contactTunnelWarning)
				} else {
					warnings = append(warnings, contactWarning)
				}
			}
			// For contact requests, we don't mark verified (no authenticated exchange yet)
			if !isContactRequest {
				if err := h.Database.MarkContactVerified(operatorID, did); err != nil {
					slog.Warn("join/accept: failed to mark collaborator verified", "error", err)
				}
			}
		} else if !isContactRequest {
			if _, err := h.Database.UpsertContact(operatorID, creds.UserID, contactDisplayName, req.TailcatAddr, req.ServerURL); err != nil {
				slog.Warn("join/accept: failed to create contact", "error", err)
				if req.TailcatAddr != "" || req.ServerURL != "" {
					warnings = append(warnings, contactTunnelWarning)
				} else {
					warnings = append(warnings, contactWarning)
				}
			}
		} else {
			// Contact request without a usable DID: cannot create a
			// DID-keyed contact; skip so the server is never registered as a
			// collaborator/member.
			slog.Warn("join/accept: contact request missing DID; skipping contact creation")
			warnings = append(warnings, contactWarning)
		}
		// 22.12-08 (T-22.12-08-01): a non-empty but malformed joiner_did is
		// never bound — binding the raw client value would plant garbage in
		// the DID column (and verify it). An absent DID stays tolerated:
		// the row mints DID-less and a later DID-carrying accept for the
		// same membership heals it via MergeStrandedContactIntoDID above.
	}

	// 23.2-04 (D-15): warn-only reachability check of the owner. Runs after
	// the contact write; a failure is non-blocking and surfaces as a warning
	// plus an activity row (never a 500).
	if !isContactRequest {
		if ok, warn := CheckOwnerReachable(ownerServerURL(h)); !ok {
			slog.Warn("join/accept: owner not reachable", "project", payload.ProjectName)
			if operatorID > 0 {
				_ = h.Database.LogActivity(operatorID, "join_warning", payload.ProjectName, warn)
			}
			warnings = append(warnings, warn)
		}
	}

	// 22.10-02 (D-05): the owner DID correlates both sides of the accept —
	// the joiner keys its contact row by it (E1 both-DBs trigger). Resolved
	// once; a failure leaves it empty (the joiner tolerates an absent
	// owner_did) but never fails the join.
	ownerDID := ""
	if ident, identErr := NewIdentityHandler(h.Database).GetOrCreateIdentity(); identErr != nil {
		slog.Warn("join/accept: failed to resolve owner identity", "error", identErr)
	} else if ident != nil {
		ownerDID = ident.UserID
	}

	// A share link may have been minted before the project was hosted, so its
	// server_url is the authority's own address. Resolve the custodio at accept
	// time in SEPARATE keys: the owner's triple must still describe the owner
	// for the joiner's contact vault. Skip when the joiner IS the custodio
	// (the server accepting the project): it must keep pointing at the owner.
	custodianServerURL, custodianTcAddr, custodianTcPort := "", "", 0
	ownerAcceptURL := ownerServerURL(h)
	if !isContactRequest {
		if custURL, custTc, custPort := custodianAddressForProject(h.Database, payload.ProjectID, ownerAcceptURL); custURL != "" {
			joinerIsCustodian := strings.EqualFold(strings.TrimSpace(req.ServerURL), strings.TrimSuffix(custURL, "/")) ||
				(req.TailcatAddr != "" && strings.EqualFold(req.TailcatAddr, custTc))
			if !joinerIsCustodian {
				slog.Info("join/accept: resolving invite to hosted custodian",
					"project_id", payload.ProjectID, "server_url", custURL)
				custodianServerURL = custURL
				custodianTcAddr, custodianTcPort = custTc, custPort
				if custodianTcAddr != "" && custodianTcPort == 0 {
					if u, uerr := url.Parse(custURL); uerr == nil {
						if p, perr := strconv.Atoi(u.Port()); perr == nil {
							custodianTcPort = p
						}
					}
				}
			}
		}
	}

	resp := map[string]interface{}{
		"project_id":   payload.ProjectID,
		"project_name": payload.ProjectName,
		"warnings":     warnings,
		"owner_did":    ownerDID,
		// 22.12-17 (G-22.12-3-5): relay the owner's true human display name
		// so the joiner can store the owner contact with the real name
		// immediately instead of the DID-tail "Usuario <tail>" default.
		// collaboratorIdentityName resolves the operator's configured display
		// name (the owner's true name); empty when not set.
		"owner_name": collaboratorIdentityName(h.Database),
		// 22.11-01 (D-15): the owner tunnel triple next to owner_did. The
		// joiner binds it to its owner contact row (DID-keyed). Empty
		// until the owner enables a reachable address; older joiners
		// ignore unknown keys. Never fails the join when unresolvable.
		"server_url":   ownerServerURL(h),
		"tailcat_addr": ownerTailcatAddr(h),
		"tailcat_port": ownerTailcatPort(h),
	}
	if custodianServerURL != "" {
		resp["custodian_server_url"] = custodianServerURL
		resp["custodian_tc_addr"] = custodianTcAddr
		resp["custodian_tc_port"] = custodianTcPort
	}
	if !isContactRequest {
		resp["folder_path"] = payload.FolderPath
		resp["username"] = creds.Username
		resp["user_id"] = creds.UserID
		resp["auto_syncing"] = false
		if creds.Password != "" {
			resp["password"] = creds.Password
		}
	}

	json.NewEncoder(w).Encode(resp)
}

// ownerServerURL resolves the owner's reachable address for the accept
// response triple (22.11-01, D-15). Empty when the network handler is not
// wired (unit tests) or no URL is currently reachable.
func ownerServerURL(h *ProjectJoinAcceptHandler) string {
	if h.Network == nil {
		return ""
	}
	url, _ := h.Network.GetInviteURL()
	return url
}

// ownerTailcatAddr resolves the owner's tailcat identity for the accept
// response triple. GetTailcatAddr (no auto-start): the invite minting
// already ensured the identity via TailcatAddrForInvite, so the accept
// path never spawns network activity as a side effect.
func ownerTailcatAddr(h *ProjectJoinAcceptHandler) string {
	if h.Network == nil {
		return ""
	}
	return h.Network.GetTailcatAddr()
}

// ownerTailcatPort pairs the app HTTP port with a non-empty tailcat
// address (same shape as the invite minting: the public server_url port
// is the vhost one, never this).
func ownerTailcatPort(h *ProjectJoinAcceptHandler) int {
	if h.Network == nil || ownerTailcatAddr(h) == "" {
		return 0
	}
	return h.Port
}

type ContactsHandler struct {
	Database *db.Database
	Network  *NetworkHandler
	Port     int
}

func (h *ContactsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)

	// Check for sub-paths like /api/contacts/:id/shared-projects
	path := strings.TrimPrefix(r.URL.Path, "/api/contacts/")
	if strings.Contains(path, "/") {
		parts := strings.Split(path, "/")
		if len(parts) == 2 && parts[1] == "shared-projects" {
			h.handleSharedProjects(w, r, userID)
			return
		}
	}

	switch r.Method {
	case "GET":
		h.handleList(w, r, userID)
	case "POST":
		h.handleCreate(w, r, userID)
	case "DELETE":
		h.handleDelete(w, r, userID)
	case "PUT":
		h.handleUpdate(w, r, userID)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *ContactsHandler) handleList(w http.ResponseWriter, r *http.Request, userID int64) {
	contacts, err := h.Database.GetContacts(userID)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	// A node is not its own contact: registering as a member of a remote
	// project can materialise a nameless row carrying this node's own DID,
	// which rendered as a phantom "Contacto sin nombre" card. The row stays
	// stored (lookups by DID keep working); only the served list drops it.
	if ownDID, derr := h.Database.GetSetting("identity_user_id"); derr == nil && strings.TrimSpace(ownDID) != "" {
		own := normalizeInviteDID(ownDID)
		filtered := contacts[:0]
		for _, c := range contacts {
			if strings.TrimSpace(c.DID) != "" && strings.EqualFold(normalizeInviteDID(c.DID), own) {
				continue
			}
			filtered = append(filtered, c)
		}
		contacts = filtered
	}

	if contacts == nil {
		contacts = []db.Contact{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(contacts)
}

func (h *ContactsHandler) handleCreate(w http.ResponseWriter, r *http.Request, userID int64) {
	var req struct {
		RemoteUserID int64  `json:"remote_user_id"`
		DisplayName  string `json:"display_name"`
		TailcatAddr  string `json:"tailcat_addr"`
		TailcatPort  int    `json:"tailcat_port"`
		ServerURL    string `json:"server_url"`
		DID          string `json:"did"`
		LocalOnly    bool   `json:"local_only"`
		// Kind marks a hosting node ("server") vs a person ("" / "user"). The
		// add-server link sends it, so the UI can render the server card
		// without the user-invite affordance.
		Kind string `json:"kind"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	kind := ""
	if strings.TrimSpace(req.Kind) == db.ContactKindServer {
		kind = db.ContactKindServer
	}

	// 22.10-04 (F-20, D-04/D-22..D-25): optional DID paste path for the +Nuevo
	// Contacto dialog — an address-book entry, never auth, on the existing
	// route (no new endpoint). Never accepts a private key or seed: anything
	// failing crypto.VerifyUserID is rejected outright (T-22.10-09).
	if strings.TrimSpace(req.DID) != "" {
		// D-S2/D-U1: any DID contact MUST go through the request/accept flow.
		// The legacy local_only shortcut (handleCreateLocalByDID) created a
		// verified contact without sending a request and is hard-disabled.
		h.handleCreateByDID(w, userID, req.DID, req.DisplayName, req.ServerURL, req.TailcatAddr, req.TailcatPort, kind)
		return
	}

	if req.RemoteUserID == 0 {
		http.Error(w, `{"error":"remote_user_id required"}`, http.StatusBadRequest)
		return
	}

	id, err := h.Database.UpsertContact(userID, req.RemoteUserID, req.DisplayName, req.TailcatAddr, "")
	if err != nil {
		http.Error(w, `{"error":"failed to create contact"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":             id,
		"local_user_id":  userID,
		"remote_user_id": req.RemoteUserID,
		"display_name":   req.DisplayName,
		"tailcat_addr":   req.TailcatAddr,
		"message":        "contact saved",
	})
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// handleCreateLocalByDID is the add-server path: the user already knows the
// server's DID/URL from its presentation link and creates the contact locally
// without triggering another delivery. The server creates its own contact
// from the from_did carried in the contact request.
func (h *ContactsHandler) handleCreateLocalByDID(w http.ResponseWriter, userID int64, rawDID, displayName, serverURL, tailcatAddr, kind string) {
	// Hard-disabled (phase 23.9): creating a verified contact without going
	// through the request/accept flow violated D-S2/D-U1 and caused contacts to
	// appear in "conexiones" without any accepted request. All DID contacts must
	// use handleCreateByDID, which mints an outgoing request.
	http.Error(w, `{"error":"local-only contact creation is disabled; use the request/accept flow"}`, http.StatusGone)
}

// 22.10-04 (D-22/D-23/D-24/D-25): DID paste create behind the existing POST
// /api/contacts. crypto.VerifyUserID is the only backend DID validator —
// never hand-rolled regex, never key handling.
func (h *ContactsHandler) handleCreateByDID(w http.ResponseWriter, userID int64, rawDID, displayName, serverURL, tailcatAddr string, peerTcPort int, kind string) {
	did := strings.TrimSpace(rawDID)

	// D-24: broken DIDs get 400 with the message plus the literal example,
	// and zero rows are persisted.
	if !crypto.VerifyUserID(did) {
		http.Error(w, `{"error":"Token de identidad inválido. Pega el DID tal como aparece en el perfil, por ejemplo: did:ed25519:..."}`, http.StatusBadRequest)
		return
	}

	// D-25: the bare DID token carries no name, so an empty name defaults to
	// the DID suffix (same `Usuario <sufijo>` shape as the dialog); the stored
	// name stays editable afterwards through the existing PUT name path.
	// 22.12-10 (G-22.12-1-2): a typed name shaped like a DID or a machine
	// username is treated as no-name — a literal DID is never stored as a
	// display name on any path.
	name := strings.TrimSpace(displayName)
	if db.RejectsDisplayNameShape(name) {
		name = ""
	}
	// D-23.5-09 / symptom 9: do NOT fabricate "Usuario <did-suffix>" as a
	// display name for an unnamed DID contact. An empty name stays empty so
	// the neutral UI fallback renders and the real name can arrive later via
	// the mutual-contact accept path (handleAcceptShare upserts owner contact
	// with the peer's actual name). Fabricating a machine-looking default
	// previously blocked the accept flow from completing.

	// 22.12-14 (G-22.12-2-2, T-22.12-14-01): resolve the live member identity
	// for the DID against the caller's OWN rows BEFORE minting anything — a
	// DID-bearing contact row that already carries a positive remote_user_id
	// is the known identity, and a project_members row under a project the
	// caller owns confirms it is a live membership. The negative placeholder
	// stays the fallback for truly-unknown DIDs only; the DID is correlation
	// against local rows, never a client-supplied member id.
	knownRemoteID, knownTailcat, knownServerURL, liveMember, rerr := h.Database.ResolveDIDLiveIdentity(userID, did)
	if rerr != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	contacts, err := h.Database.GetContacts(userID)
	if err != nil {
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	// Where the request can be delivered: an explicit address from the caller
	// (add-server link), an address already stored on the contact, or the DID
	// resolved against the LAN peer feed. A bare DID only works while that peer
	// announces itself on the LAN; with no address at all the request is stored
	// locally and retried later.
	peerURL := firstNonEmpty(serverURL, knownServerURL)
	peerTailcat := firstNonEmpty(tailcatAddr, knownTailcat)
	if peerURL == "" && peerTailcat == "" && h.Network != nil {
		if ip, peerPort := h.Network.PeerAddrForDID(did); ip != "" {
			knownScheme := ""
			if u, err := url.Parse(firstNonEmpty(knownServerURL, serverURL)); err == nil && u.Scheme != "" {
				knownScheme = u.Scheme
			}
			peerURL = peerLANAddrURL(ip, peerPort, knownScheme)
		}
	}
	isServerContact := kind == db.ContactKindServer

	// D-27/D-29 (23.17.1-10): the add-server button sends kind=server on the
	// FIRST connection, so custodian admission must not be checked here — that
	// made the button dead on a clean node (INV-13). This handler only opens
	// the DID request/accept handshake; the mutual-custodian check lives in
	// handleShare, the entry point that actually hosts a project. The peer's
	// acceptance (handleContactRequestAnswer) is what types the contact.

	// D-23 / D-1.1: duplicate DIDs merge into the existing row instead of
	// creating a second contact. A re-add is still a request: the peer must be
	// able to receive it again (e.g. a user already accepted by a server asks
	// to be re-added), so a fresh handshake is minted when none is pending.
	for _, c := range contacts {
		if c.DID != did {
			continue
		}
		if name != "" && name != c.DisplayName && !isAutoDefaultDIDName(did, name) {
			if uerr := h.Database.UpdateContactName(userID, c.ID, name); uerr != nil {
				slog.Warn("contacts: duplicate-DID merge kept existing name", "contact_id", c.ID, "error", uerr)
			} else {
				c.DisplayName = name
			}
		}
		if knownRemoteID > 0 {
			if _, uerr := h.Database.UpsertContactDIDFirst(userID, knownRemoteID, did, "", firstNonEmpty(knownTailcat, tailcatAddr), firstNonEmpty(knownServerURL, serverURL)); uerr != nil {
				slog.Warn("contacts: duplicate-DID refresh failed", "contact_id", c.ID, "error", uerr)
			}
		} else {
			if _, uerr := h.Database.UpsertContactByDID(userID, did, "", tailcatAddr, serverURL); uerr != nil {
				slog.Warn("contacts: duplicate-DID fill addresses failed", "contact_id", c.ID, "error", uerr)
			}
		}
		if isServerContact {
			if kerr := h.Database.MarkContactKind(userID, did, db.ContactKindServer); kerr != nil {
				slog.Warn("contacts: failed to mark server contact", "did", did, "error", kerr)
			}
		}
		if liveMember {
			if verr := h.Database.MarkContactVerified(userID, did); verr != nil {
				slog.Warn("contacts: failed to mark DID contact verified", "contact_id", c.ID, "error", verr)
			}
		}
		// A live membership is already a functional contact on this instance;
		// a peer on another machine (server included) gets a new request.
		var shareID int64
		var token string
		delivery := "none"
		if !liveMember {
			shareID, token, delivery = h.ensureContactRequest(userID, did, name, peerURL, peerTailcat, peerTcPort)
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":            c.ID,
			"local_user_id": userID,
			"did":           did,
			"display_name":  c.DisplayName,
			"merged":        true,
			"warning":       "El contacto ya existe: se conserva en tu lista sin duplicados.",
			"share_id":      shareID,
			"share_token":   token,
			// R3: same delivery honesty as the create path.
			"delivery": delivery,
		})
		return
	}

	// No existing contact — create new contact as pending-first-encounter
	// (verified=false). This is the owner's local contact for the server.
	id, err := h.Database.UpsertContactByDID(userID, did, name, tailcatAddr, serverURL)
	if err != nil {
		http.Error(w, `{"error":"failed to create contact"}`, http.StatusInternalServerError)
		return
	}
	if isServerContact {
		if kerr := h.Database.MarkContactKind(userID, did, db.ContactKindServer); kerr != nil {
			slog.Warn("contacts: failed to mark server contact", "did", did, "error", kerr)
		}
	}

	shareID, token, delivery := h.ensureContactRequest(userID, did, name, peerURL, peerTailcat, peerTcPort)

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":            id,
		"local_user_id": userID,
		"did":           did,
		"display_name":  name,
		// The contact exists and a handshake is pending: it is verified only
		// when the peer answers (handleContactRequestAnswer), never on delivery.
		"pending":                 true,
		"pending_first_encounter": true,
		"message":                 "contact saved",
		"share_id":                shareID,
		"share_token":             token,
		// R3: tells the DID dialog whether delivery can be attempted right now
		// ("attempted") or is deferred until a reachable address is known.
		"delivery": delivery,
	})
}

// ensureContactRequest returns the pending outgoing handshake for did, minting
// and delivering a new one when there is none. Idempotent while a request is
// pending; a later re-add (after the peer accepted or rejected) starts a new
// handshake on purpose — the server must be able to receive requests from a
// user it already knows.
func (h *ContactsHandler) ensureContactRequest(userID int64, did, name, peerURL, peerTailcat string, peerTcPort int) (shareID int64, token, delivery string) {
	delivery = deliveryForResponse(peerURL, "", peerTailcat, "")
	if pending, err := h.Database.GetPendingOutgoingContactRequest(userID, did); err == nil && pending != nil {
		return pending.ID, pending.Token, delivery
	}
	ownDID, ownName, ownURL, ownTc, ownTcPort := h.contactRequestIdentity()
	expiresAt := h.Database.ParkingExpiry()
	token = newContactRequestToken()
	share, err := h.Database.CreateOutgoingContactRequest(userID, token, ownDID, did, ownName, ownURL, ownTc, ownTcPort, expiresAt)
	if err != nil {
		slog.Warn("contacts: failed to store outgoing contact request", "did", did, "error", err)
		// Don't fail the request — the contact exists; the peer simply cannot
		// answer it yet.
		return 0, token, delivery
	}
	h.deliverContactRequestAsync(userID, did, name, peerURL, peerTailcat, ownDID, ownURL, ownTc, ownTcPort, peerTcPort, token, expiresAt)
	return share.ID, token, delivery
}

// deliverContactRequestAsync attempts delivery with backoff and parks the
// request in the existing inbox when the peer cannot be reached. Parked
// requests are retried by the inbox worker and by the LAN sweep.
func (h *ContactsHandler) deliverContactRequestAsync(userID int64, did, name, peerURL, peerTailcat, ownDID, ownURL, ownTc string, ownTcPort int, peerTcPort int, token string, expiresAt time.Time) {
	go func() {
		// Phase 23.10, Capa 1: try to resolve the peer's address by DID via
		// discovery before giving up. This makes contact-by-DID autonomous.
		if dialablePeerAddress(peerURL) == "" && peerTailcat == "" {
			if h.Network != nil && h.Network.discovery != nil {
				if rURL, rTc := h.Network.discovery.ResolveDialable(did); rURL != "" || rTc != "" {
					if rURL != "" {
						peerURL = rURL
					}
					if rTc != "" {
						peerTailcat = rTc
					}
					slog.Info("contacts: resolved peer by DID via discovery", "did", did, "peer_url", peerURL, "tailcat", peerTailcat)
				}
			}
		}
		if dialablePeerAddress(peerURL) == "" && peerTailcat == "" {
			// No peer address even after discovery: park the request in the
			// single queue so the recipient pulls it on wake. The custodian
			// only stores and serves the signed row; it never retries a push
			// or decides the request. Never silently drop.
			slog.Warn("contacts: no dialable peer address now; parking contact request for recipient pull", "did", did, "user_id", userID)
			payload := map[string]interface{}{
				"peer_url":     peerURL,
				"peer_tailcat": peerTailcat,
				"token":        token,
				"expires_at":   expiresAt.Format(time.RFC3339),
				"from_did":     ownDID,
				"did":          did,
				"display_name": name,
				"server_url":   ownURL,
				"tc_addr":      ownTc,
				"tc_port":      ownTcPort,
				"user_id":      userID,
			}
			if b, err := json.Marshal(payload); err == nil {
				if _, qerr := h.Database.EnqueueInbox(0, did, "contact_request", string(b), expiresAt.Format(time.RFC3339)); qerr != nil {
					slog.Warn("contacts: failed to enqueue contact request for recipient pull", "did", did, "error", qerr)
				} else {
					slog.Info("contacts: contact request parked for recipient pull", "did", did, "user_id", userID)
				}
			}
			return
		}
		// R2d-lite (D-23.5-7'): retry with backoff before giving up. The
		// delivery is best-effort; on ultimate failure the request is
		// re-queued in the existing inbox so a peer that boots later still
		// gets it (one parking, INV-06).
		backoff := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second}
		for attempt := 0; attempt <= len(backoff); attempt++ {
			if attempt > 0 {
				slog.Info("contacts: retrying contact request delivery", "did", did, "attempt", attempt+1, "max", len(backoff)+1)
				time.Sleep(backoff[attempt-1])
			}
			if deliverContactRequest(h.Database, h.Network, h.Port, ownDID, did, peerURL, peerTailcat, peerTcPort, token, expiresAt) {
				return
			}
		}
		slog.Warn("contacts: contact request delivery failed after retries", "did", did, "user_id", userID)
		// Park the signed request in the single queue for recipient pull
		// (survives restart); the custodian stores and serves, never decides.
		payload := map[string]interface{}{
			"peer_url":          peerURL,
			"peer_tailcat":      peerTailcat,
			"peer_tailcat_port": peerTcPort,
			"token":             token,
			"expires_at":        expiresAt.Format(time.RFC3339),
			"from_did":          ownDID,
			"did":               did,
			"display_name":      name,
			"server_url":        ownURL,
			"tc_addr":           ownTc,
			"tc_port":           ownTcPort,
			"user_id":           userID,
		}
		if b, err := json.Marshal(payload); err == nil {
			if _, qerr := h.Database.EnqueueInbox(0, did, "contact_request", string(b), expiresAt.Format(time.RFC3339)); qerr != nil {
				slog.Warn("contacts: failed to enqueue contact request for recipient pull", "did", did, "error", qerr)
			} else {
				slog.Info("contacts: contact request parked for recipient pull", "did", did, "user_id", userID, "project_id", 0, "kind", "contact_request")
			}
		}
	}()
}

// deliverContactRequest performs a best-effort POST of a contact-request
// share to the peer's /api/network/share-incoming (project_id=0), with
// Tailcat fallback when direct LAN is unreachable. Used by handleCreateByDID
// so the peer is notified of the contact request immediately. Delivery is not
// acceptance: the contact stays "sin verificar" until the peer answers through
// handleContactRequestAnswer. Offsets and local identity travel in the payload
// so the peer can create its contact and later call this node back.
// Delivery failure never rolls back the locally created contact.
// Returns true when the peer acknowledged receiving the request.
func deliverContactRequest(
	database *db.Database,
	network *NetworkHandler,
	port int,
	fromDID, toDID, peerURL, peerTailcat string,
	peerTcPort int,
	token string, expiresAt time.Time,
) bool {
	if peerURL == "" && peerTailcat == "" {
		return false
	}

	// R2a (D-23.5-08/1'): validate the peer address BEFORE dialing. A D-08
	// metadata server_url ("share_id:1|origen:...") is not a URL — it used to
	// be blindly prefixed with http:// and turned into a malformed target that
	// both the LAN push and the Tailcat fallback failed on. Only an embedded
	// |url: value (or a plain host[:port]) may be dialed; otherwise skip the
	// LAN leg and go straight to Tailcat.
	lanBase := dialablePeerAddress(peerURL)

	// Resolve local server URL for the payload.
	localHost := resolveInviteHostWithDB(database)
	localServerURL := localNodeURL(database, localHost, port)

	var localTcAddr string
	var localTcPort int
	if network != nil {
		localTcAddr = network.TailcatAddrForInvite()
		if localTcAddr != "" {
			localTcPort = port
		}
	}

	_ = fromDID
	// share-incoming requires a canonical payload signed with this node's
	// Ed25519 identity; to_did targets the peer, ts+nonce are fresh. The
	// requester's own DID is bound by the signature, not a declared field.
	shareBody, signErr := signShareIncoming(database, crypto.SignedPayload{
		ToDID:       strings.TrimSpace(toDID),
		Token:       token,
		ServerURL:   localServerURL,
		ProjectID:   int64(0),
		ProjectName: "Contacto",
		FolderPath:  "/",
		Access:      "rw",
		ExpiresAt:   expiresAt.Format(time.RFC3339),
		TcAddr:      localTcAddr,
		TcPort:      localTcPort,
		FromName:    shareFromName(database),
	})
	if signErr != nil {
		slog.Warn("deliverContactRequest: could not sign share-incoming", "error", signErr)
		return false
	}

	// 23.10-02 T3: cuando la pata tailcat se necesita, se usa el puerto que el
	// peer anuncio en el enlace de contacto (peerTcPort) en lugar de aproximar
	// con localPort. Si el peer no anuncio puerto (DID suelto, peerTcPort == 0),
	// peerPostTargets sigue recayendo en localPort.
	targets := peerPostTargets(port, "", 0, lanBase, peerTailcat, peerTcPort)
	resp, err := postJSONToTargets(targets, "/api/network/share-incoming", shareBody)
	if resp == nil || err != nil {
		slog.Warn("deliverContactRequest: peer unreachable", "peer", peerURL, "tailcat", peerTailcat, "error", err)
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return true
}

// peerHTTPTarget is one way to reach a peer: a base URL plus the client that
// can dial it. Order is preference order (LAN, advertised HTTP URL, Tailcat).
type peerHTTPTarget struct {
	url    string
	client *http.Client
}

// peerPostClient bounds one peer POST attempt. The 60s LAN client is right for
// a whole share/accept flow, but a single small JSON POST to a peer that is
// not there must not freeze the button that started it; the Tailcat leg keeps
// its own (longer) timeout because tunnel setup is slower.
var peerPostClient = &http.Client{Timeout: 10 * time.Second}

// tailcatHTTPClientFn is the single tunnel dialer used for peer POSTs. Tests
// swap it for a loopback client to exercise a Tailcat-only identity without a
// real WireGuard network; production keeps tailcatHTTPClient.
var tailcatHTTPClientFn = tailcatHTTPClient

// peerPostTargets lists the routes that can carry a small JSON POST to a peer.
// localPort is this node's HTTP port, used only as the Tailcat service-port
// fallback when the peer did not advertise one (both ends run the same app on
// the same default port, so this keeps the tunnel leg usable instead of dead).
func peerPostTargets(localPort int, lanIP string, lanPort int, serverURL, tcAddr string, tcPort int) []peerHTTPTarget {
	var out []peerHTTPTarget
	seen := map[string]bool{}
	add := func(raw string, client *http.Client) {
		base := strings.TrimSuffix(strings.TrimSpace(raw), "/")
		if base == "" || seen[base] {
			return
		}
		seen[base] = true
		out = append(out, peerHTTPTarget{url: base, client: client})
	}
	// Detectar IP LAN privada (RFC 1918): entre redes distintas, una IP privada
	// no es alcanzable y hacer el intento LAN primero solo añade un timeout de
	// 60 s antes de llegar a Tailcat. Cuando hay dirección tailcat, priorizarla.
	isPrivateLAN := false
	if ip := net.ParseIP(strings.TrimSpace(lanIP)); ip != nil {
		isPrivateLAN = ip.IsPrivate()
	}
	if tc := strings.TrimSpace(tcAddr); tc != "" && isPrivateLAN {
		p := tcPort
		if p <= 0 {
			p = localPort
		}
		// The Tailcat DialContext ignores the URL host; it only needs to parse.
		add("http://tailcat-peer", tailcatHTTPClientFn(tc, p))
		add(dialablePeerAddress(serverURL), peerPostClient)
		return out
	}
	if ip := strings.TrimSpace(lanIP); ip != "" && lanPort > 0 && lanPort <= 65535 {
		knownScheme := ""
		if u, err := url.Parse(strings.TrimSpace(serverURL)); err == nil && u.Scheme != "" {
			knownScheme = u.Scheme
		}
		add(peerLANAddrURL(ip, lanPort, knownScheme), peerPostClient)
	}
	add(dialablePeerAddress(serverURL), peerPostClient)
	if tc := strings.TrimSpace(tcAddr); tc != "" {
		p := tcPort
		if p <= 0 {
			p = localPort
		}
		// The Tailcat DialContext ignores the URL host; it only needs to parse.
		add("http://tailcat-peer", tailcatHTTPClientFn(tc, p))
	}
	return out
}

// postJSONToTargets POSTs body to path on each target in order and returns the
// first 200. Failures are remembered so the caller can log a useful reason.
func postJSONToTargets(targets []peerHTTPTarget, path string, body []byte) (*http.Response, error) {
	var lastErr error
	for _, t := range targets {
		resp, err := t.client.Post(t.url+path, "application/json", bytes.NewReader(body))
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode == http.StatusOK {
			return resp, nil
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		lastErr = fmt.Errorf("peer answered %d", resp.StatusCode)
	}
	return nil, lastErr
}

// dialablePeerAddress extracts a dialable base URL from a peer address that
// may be a plain http(s) URL, a host[:port], or a D-08 metadata string
// ("share_id:N|origen:invitacion|fecha:...[|url:http://ip:port]" written by
// upsertOwnerContact). Returns "" when nothing dialable can be derived —
// metadata-only strings must never become malformed POST targets (R2a).
func dialablePeerAddress(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "|") {
		found := ""
		for _, part := range strings.Split(raw, "|") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(part), "url:"); ok {
				found = strings.TrimSpace(v)
				break
			}
		}
		if found == "" {
			return ""
		}
		raw = found
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return strings.TrimSuffix(raw, "/")
}

// tailcatHTTPClient returns an HTTP client that dials the peer through its
// Tailcat addr instead of the LAN (shared by contact-request delivery and the
// exchange-time verify probe). The URL host is never dialed — DialContext
// connects to the Tailcat port.
func tailcatHTTPClient(peerTailcat string, port int) *http.Client {
	tc := &tailcat.Client{Server: tailcat.Addr(peerTailcat), Logf: func(format string, args ...interface{}) {}}
	dialPort := uint16(port)
	if dialPort == 0 {
		dialPort = 9091
	}
	return &http.Client{
		Timeout: lanShareTimeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return tc.DialTCPPort(ctx, dialPort)
			},
			TLSHandshakeTimeout: 10 * time.Second,
		},
	}
}

// probePeerAndVerify performs a lightweight reachability probe of the peer
// (GET /api/version — unauthenticated by design) over LAN or Tailcat and
// marks the contact verified when the peer answers (R4 / D-23.5-3'):
// exchange-time verification for re-added DID contacts, so no ghost
// 'sin verificar' row lingers forever.
func probePeerAndVerify(database *db.Database, port int, userID int64, did, peerURL, peerTailcat string) {
	answered := false
	if base := dialablePeerAddress(peerURL); base != "" {
		resp, err := lanShareClient.Get(base + "/api/version")
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			answered = resp.StatusCode == http.StatusOK
		}
	}
	if !answered && peerTailcat != "" {
		resp, err := tailcatHTTPClient(peerTailcat, port).Get("http://tailcat-peer/api/version")
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			answered = resp.StatusCode == http.StatusOK
		}
	}
	if answered {
		if verr := database.MarkContactVerified(userID, did); verr != nil {
			slog.Warn("probePeerAndVerify: failed to mark contact verified", "did", did, "error", verr)
		}
	}
}

// deliveryForResponse tells the DID dialog whether a contact request can be
// attempted right now ("attempted") or is deferred until a reachable address
// is known ("deferred") — the dialog shows an honest toast instead of
// claiming the peer was notified when it cannot be (R3).
func deliveryForResponse(serverURL, knownServerURL, tailcatAddr, knownTailcat string) string {
	if dialablePeerAddress(serverURL) != "" || dialablePeerAddress(knownServerURL) != "" ||
		strings.TrimSpace(tailcatAddr) != "" || strings.TrimSpace(knownTailcat) != "" {
		return "attempted"
	}
	return "deferred"
}

// isAutoDefaultDIDName reports whether name is exactly what the +Nuevo
// Contacto dialog auto-fills for did (D-25 suffix default) — i.e. the user
// never typed a name. Mirrors isAutoDefaultName in did_dialog.js.
func isAutoDefaultDIDName(did, name string) bool {
	if len(did) < 8 {
		return false
	}
	return name == "Usuario "+did[len(did)-8:]
}

// contactRequestAnswerToken is the path a peer POSTs to when it answers a
// contact request. It is intentionally public: the requesting instance has no
// shared auth with the peer, so the unguessable token minted by the requester
// IS the capability, and the handler binds it to the DID it was addressed to.
const contactRequestAnswerPath = "/api/contacts/requests/answer"

// contactRequestAnswer is the wire shape of that answer.
type contactRequestAnswer struct {
	Token       string `json:"token"`
	Accepted    bool   `json:"accepted"`
	DID         string `json:"did"`
	DisplayName string `json:"display_name"`
	ServerURL   string `json:"server_url"`
	TailcatAddr string `json:"tailcat_addr"`
	TailcatPort int    `json:"tailcat_port"`
	// IsServer tells the requester that the node that answered is a hosting
	// server (custodian), not a person. The contact is typed accordingly and
	// the UI stops offering "Invitar" for it.
	IsServer bool `json:"is_server"`
}

// newContactRequestToken mints the capability carried by a contact handshake.
// It must be unguessable: the answer endpoint trusts it as proof that the
// caller saw the request, so a predictable "userID+nanos" string is not enough.
func newContactRequestToken() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("contact-request-%d", time.Now().UnixNano())
	}
	return "contact-request-" + hex.EncodeToString(buf)
}

// resolveLocalOperator returns the address book that owns this instance's
// single-user UI: the configured operator, else the first user.
func resolveLocalOperator(d *db.Database) int64 {
	if d == nil {
		return 0
	}
	if id, err := d.GetOperatorUserID(); err == nil && id > 0 {
		return id
	}
	if users, err := d.ListUsers(); err == nil && len(users) > 0 {
		return users[0].ID
	}
	return 0
}

// contactRequestIdentity resolves what this node stamps on an outgoing contact
// request: its own DID, its human name, and the addresses the peer can use to
// answer. Empty values are tolerated — the peer then keeps the request pending.
// localNodeScheme returns the effective local HTTP scheme. TLS is on when the
// persisted setting is enabled (the listener is TLS-only in that case).
func localNodeScheme(database *db.Database) string {
	if database != nil {
		if v, err := database.GetSetting("tls_enabled"); err == nil && strings.TrimSpace(v) == "1" {
			return "https"
		}
	}
	return "http"
}

// localNodeURL builds this node's local URL with the effective scheme.
func localNodeURL(database *db.Database, host string, port int) string {
	return fmt.Sprintf("%s://%s:%d", localNodeScheme(database), host, port)
}

// peerLANAddrURL builds a LAN URL for a peer, preserving an explicitly known
// http/https scheme. Unknown schemes default to http (never guessed as https).
func peerLANAddrURL(ip string, port int, knownScheme string) string {
	scheme := "http"
	switch strings.ToLower(strings.TrimSpace(knownScheme)) {
	case "http", "https":
		scheme = strings.ToLower(strings.TrimSpace(knownScheme))
	}
	return fmt.Sprintf("%s://%s:%d", scheme, ip, port)
}

func (h *ContactsHandler) contactRequestIdentity() (did, name, serverURL, tcAddr string, tcPort int) {
	return contactRequestIdentityFor(h.Database, h.Network, h.Port)
}

// contactRequestIdentityFor is the shared resolver behind both the requester
// (ContactsHandler) and the accepting server (NetworkHandler): same identity,
// same address precedence, so both halves of the handshake speak the same shape.
func contactRequestIdentityFor(database *db.Database, network *NetworkHandler, port int) (did, name, serverURL, tcAddr string, tcPort int) {
	if database != nil {
		if ident, err := NewIdentityHandler(database).GetOrCreateIdentity(); err == nil && ident != nil {
			did = ident.UserID
		}
		name = shareFromName(database)
	}
	if network != nil {
		if u, ok := network.GetInviteURL(); ok {
			serverURL = u
		}
		tcAddr = network.TailcatAddrForInvite()
		if tcAddr != "" {
			tcPort = port
		}
	}
	if serverURL == "" && port > 0 {
		host := resolveInviteHostWithDB(database)
		if host == "" {
			host = "127.0.0.1"
		}
		if network != nil {
			network.mu.RLock()
			serverURL = network.lanURL(host, port)
			network.mu.RUnlock()
		} else {
			serverURL = localNodeURL(database, host, port)
		}
	}
	return
}

// contactRequestAnswerNotify is the outbound hop that tells the requester the
// answer. It is a variable so handler tests can replace the network with a
// deterministic stub (same pattern as bestEffortNotifyOwnerRevoke); the
// end-to-end test restores the real implementation to exercise the HTTP path.
var contactRequestAnswerNotify = notifyContactRequestAnswer

// notifyContactRequestAnswer tells the requester that its request was answered.
// Best-effort by design (a failed call leaves the requester pending, never the
// acceptor broken); the caller reports it honestly to the operator.
func notifyContactRequestAnswer(share *db.IncomingShare, accepted bool, did, name, serverURL, tcAddr string, tcPort int, isServer bool) bool {
	if share == nil || share.Token == "" || did == "" {
		return false
	}
	body, err := json.Marshal(contactRequestAnswer{
		Token:       share.Token,
		Accepted:    accepted,
		DID:         did,
		DisplayName: name,
		ServerURL:   serverURL,
		TailcatAddr: tcAddr,
		TailcatPort: tcPort,
		IsServer:    isServer,
	})
	if err != nil {
		return false
	}
	// The requester advertised its own reachable URL in from_url, and its
	// Tailcat address in tc_addr; those are the only routes back.
	targets := peerPostTargets(tcPort, "", 0, share.FromURL, share.TcAddr, share.TcPort)
	resp, err := postJSONToTargets(targets, contactRequestAnswerPath, body)
	if resp != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	if err != nil {
		slog.Warn("contact answer: requester unreachable", "share_id", share.ID, "from_url", share.FromURL, "error", err)
		return false
	}
	return true
}

// handleContactRequestAnswer is the public endpoint a peer calls when it
// accepts or rejects a contact request this node sent. The token selects the
// outgoing row; the DID must match the one the row was addressed to, so a
// leaked token cannot bind the requester to a different identity. Accepting
// creates the mutual contact on this side and marks it verified: the answer
// itself is the authenticated exchange.
func (h *ContactsHandler) handleContactRequestAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	if h.Database == nil {
		http.Error(w, `{"error":"database not available"}`, http.StatusInternalServerError)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req contactRequestAnswer
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}
	token := strings.TrimSpace(req.Token)
	did := strings.TrimSpace(req.DID)
	if token == "" || !crypto.VerifyUserID(did) {
		http.Error(w, `{"error":"token y did válidos son obligatorios"}`, http.StatusBadRequest)
		return
	}
	share, err := h.Database.GetIncomingShareByToken(token)
	var userID int64
	var isParking bool
	if err == nil && share != nil && share.Direction == db.ShareDirectionOut && share.IsContactRequest() {
		if share.Status != "pending" {
			http.Error(w, `{"error":"solicitud ya resuelta"}`, http.StatusConflict)
			return
		}
		if share.ToDID != "" && share.ToDID != did {
			http.Error(w, `{"error":"la solicitud no estaba dirigida a esa identidad"}`, http.StatusForbidden)
			return
		}
		userID = share.LocalUserID
		if userID <= 0 {
			userID = resolveLocalOperator(h.Database)
		}
	} else {
		// Fallback: contact_request aparcado por canje de token (fila de
		// parking, sin incoming_share). Localiza la fila por token, toma el
		// holder DID como destinatario y al operador local como quien decide
		// (24.7-04).
		memberDID, perr := h.Database.GetParkingContactRequestByToken(token)
		if perr != nil || memberDID == "" {
			http.Error(w, `{"error":"solicitud no encontrada"}`, http.StatusNotFound)
			return
		}
		did = memberDID
		isParking = true
		userID = resolveLocalOperator(h.Database)
	}
	if userID <= 0 {
		http.Error(w, `{"error":"no hay usuario local para el contacto"}`, http.StatusInternalServerError)
		return
	}
	_ = isParking
	_ = err

	if !req.Accepted {
		if share != nil {
			if err := h.Database.UpdateIncomingShare(share.ID, "rejected", ""); err != nil {
				http.Error(w, `{"error":"no se pudo registrar el rechazo"}`, http.StatusInternalServerError)
				return
			}
		}
		_ = h.Database.LogActivity(userID, "contact_request_rejected", did, "Solicitud de contacto rechazada")
		// 23.19-10 (Task 5): a rejected request is also consumed by the sender.
		if _, aerr := h.Database.AcknowledgeDeferredParkingByToken("contact_request", token); aerr != nil {
			slog.Warn("contact answer: deferred request ack failed", "error", aerr)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": "rejected"})
		return
	}

	if _, err := h.Database.UpsertContactByDID(userID, did, req.DisplayName, req.TailcatAddr, req.ServerURL); err != nil {
		http.Error(w, `{"error":"no se pudo crear el contacto"}`, http.StatusInternalServerError)
		return
	}
	if req.IsServer {
		if kerr := h.Database.MarkContactKind(userID, did, db.ContactKindServer); kerr != nil {
			slog.Warn("contact answer: failed to mark server contact", "did", did, "error", kerr)
		}
	}
	if err := h.Database.MarkContactVerified(userID, did); err != nil {
		slog.Warn("contact answer: failed to mark contact verified", "did", did, "error", err)
	}
	if share != nil {
		if err := h.Database.UpdateIncomingShare(share.ID, "accepted", ""); err != nil {
			slog.Warn("contact answer: failed to mark request accepted", "share_id", share.ID, "error", err)
		}
	}
	_ = h.Database.LogActivity(userID, "contact_request_accepted", did,
		"Solicitud de contacto aceptada: "+firstNonEmpty(req.DisplayName, did))
	// 23.19-10 (Task 5): the token was redeemed, so the parked copy on this
	// node is fulfilled. Best-effort: a valid acceptance never turns into 500.
	if _, aerr := h.Database.AcknowledgeDeferredParkingByToken("contact_request", token); aerr != nil {
		slog.Warn("contact answer: deferred request ack failed", "error", aerr)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": "accepted"})
}

func (h *ContactsHandler) handleDelete(w http.ResponseWriter, r *http.Request, userID int64) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}

	// 23.4-04 (D-6.1): Mutual contact deletion with cascade.
	// 1. Get the contact by ID for the current user to access its ServerURL.
	// 2. If contact.ServerURL != "": revoke all remote_projects matching that server_url.
	// 3. Delete local contact (cascades to memberships, invites via DeleteContactWithCleanup).
	// 4. Peer discovers deletion on next poll (contact missing + remote_projects revoked_at set) — no push needed for MVP.

	contact, err := h.Database.GetContactByID(id, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, `{"error":"contact not found"}`, http.StatusNotFound)
			return
		}
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	// Revoke remote_projects by server_url BEFORE deleting the contact
	// so the cascade in DeleteContactWithCleanup doesn't double-count.
	var serverURLRevokedCount int
	// Collect the rows we are about to revoke so we can delete their local
	// copies and notify the peer (best-effort mutual delete, 23.5-06).
	var revokedRows []db.RemoteProject
	if contact.ServerURL != "" {
		if all, err := h.Database.ListRemoteProjects(); err == nil {
			for _, rp := range all {
				if rp.ServerURL == contact.ServerURL && rp.RevokedAt == nil {
					revokedRows = append(revokedRows, rp)
				}
			}
		}
		revokedCount, err := h.Database.RevokeRemoteProjectsByServerURL(userID, contact.ServerURL)
		if err != nil {
			slog.Warn("contacts: failed to revoke remote_projects by server_url", "error", err)
			// Continue with contact deletion — the revoke is best-effort cleanup.
		} else if revokedCount > 0 {
			slog.Info("contacts: revoked remote_projects for mutual delete", "count", revokedCount, "server_url", contact.ServerURL)
			serverURLRevokedCount = revokedCount
		}
	}

	// Delete local contact with cascade (memberships, invites, remaining remote_projects via D-19 union)
	report, err := h.Database.DeleteContactWithCleanup(userID, id)
	if err != nil {
		if errors.Is(err, db.ErrContactNotFound) {
			http.Error(w, `{"error":"contact not found"}`, http.StatusNotFound)
			return
		}
		http.Error(w, `{"error":"failed to delete contact"}`, http.StatusInternalServerError)
		return
	}

	// Combine counts: serverURL revokes + D-19 cascade revokes
	totalRemoteProjectsRevoked := serverURLRevokedCount + report.RemoteProjectsRevoked

	// 23.5-06: best-effort mutual delete — delete local copies (guarded by
	// LocalPath != "") and notify the peer via its public revoke endpoint.
	// Errors are swallowed (no retry; 23.6 owns the queue).
	for _, rp := range revokedRows {
		if rp.LocalPath != "" {
			if err := os.RemoveAll(rp.LocalPath); err != nil {
				slog.Warn("contacts: failed to remove local folder", "path", rp.LocalPath, "error", err)
			}
		}
		if rp.ServerURL != "" {
			_ = bestEffortNotifyOwnerRevoke(rp.ServerURL, rp)
		}
	}

	// Create a combined report for the message
	combinedReport := &db.ContactDeleteReport{
		RemoteProjectsRevoked: totalRemoteProjectsRevoked,
		MembersRevoked:        report.MembersRevoked,
		InvitesCancelled:      report.InvitesCancelled,
		ContactDID:            report.ContactDID,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":                 contactDeleteMessage(combinedReport),
		"remote_projects_revoked": totalRemoteProjectsRevoked,
		"members_revoked":         report.MembersRevoked,
		"invites_cancelled":       report.InvitesCancelled,
	})
}

// contactDeleteMessage composes the truthful Spanish toast the client renders:
// it names every surface the cascade actually cut, with the counts the server
// measured. A surface with a count of zero is omitted so the message never
// claims work that did not happen (G-22.12-2-5 must_have: per-surface truth).
func contactDeleteMessage(rep *db.ContactDeleteReport) string {
	parts := make([]string, 0, 3)
	appendCount := func(n int, singular, plural string) {
		if n <= 0 {
			return
		}
		word := singular
		if n != 1 {
			word = plural
		}
		parts = append(parts, strconv.Itoa(n)+" "+word)
	}
	appendCount(rep.RemoteProjectsRevoked, "proyecto remoto desvinculado", "proyectos remotos desvinculados")
	appendCount(rep.MembersRevoked, "miembro revocado", "miembros revocados")
	appendCount(rep.InvitesCancelled, "invitación cancelada", "invitaciones canceladas")

	if len(parts) == 0 {
		return "Contacto eliminado. No tenía proyectos vinculados."
	}
	return "Contacto eliminado. Se cortó el acceso a " + strings.Join(parts, ", ") + "."
}

func (h *ContactsHandler) handleUpdate(w http.ResponseWriter, r *http.Request, userID int64) {
	// PUT /api/contacts/:id/name - update display_name
	path := strings.TrimPrefix(r.URL.Path, "/api/contacts/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[1] != "name" {
		http.Error(w, `{"error":"invalid path, use /api/contacts/:id/name"}`, http.StatusBadRequest)
		return
	}

	contactID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid contact id"}`, http.StatusBadRequest)
		return
	}

	var req struct {
		DisplayName string `json:"display_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if req.DisplayName == "" {
		http.Error(w, `{"error":"display_name required"}`, http.StatusBadRequest)
		return
	}

	// 22.12-10 (G-22.12-1-2, T-22.12-10-01): the rename PUT is a caller-
	// supplied write at a trust boundary — a literal DID or a machine
	// username (operator, collab_N_N) is rejected with 400 and a fixed
	// Spanish message, never echoed back as a stored name. Defense-in-depth
	// below: UpdateContactName itself rejects the same shapes.
	const renameShapeError = "Nombre no válido: no se puede usar un DID ni un nombre de máquina como nombre de contacto."
	if db.RejectsDisplayNameShape(req.DisplayName) {
		http.Error(w, `{"error":"`+renameShapeError+`"}`, http.StatusBadRequest)
		return
	}

	if err := h.Database.UpdateContactName(userID, contactID, req.DisplayName); err != nil {
		if errors.Is(err, db.ErrContactNameRejected) {
			http.Error(w, `{"error":"`+renameShapeError+`"}`, http.StatusBadRequest)
			return
		}
		http.Error(w, `{"error":"failed to update contact name"}`, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"message": "contact name updated"})
}

// handleSharedProjects returns the projects shared with a contact.
// GET /api/contacts/:id/shared-projects
func (h *ContactsHandler) handleSharedProjects(w http.ResponseWriter, r *http.Request, userID int64) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api/contacts/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[1] != "shared-projects" {
		http.Error(w, `{"error":"invalid path, use /api/contacts/:id/shared-projects"}`, http.StatusBadRequest)
		return
	}

	contactID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid contact id"}`, http.StatusBadRequest)
		return
	}

	// T-23.19-04 (IDOR): the contact must belong to the caller. GetContactByID
	// is scoped by local_user_id, so another user's row never resolves here.
	contact, err := h.Database.GetContactByID(contactID, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, `{"error":"contacto no encontrado"}`, http.StatusNotFound)
			return
		}
		http.Error(w, `{"error":"failed to get contact"}`, http.StatusInternalServerError)
		return
	}

	// D-11 / T-23.19-05: a pending contact (empty verified_at) is neither a
	// member nor an owner. Return the same empty shape instead of omitting it.
	if strings.TrimSpace(contact.VerifiedAt) == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(db.ContactSharedProjects{
			TheirProjectsWhereICollaborate: []db.Project{},
			MyProjectsWhereTheyCollaborate: []db.Project{},
		})
		return
	}

	shared, err := h.Database.GetContactSharedProjects(userID, contactID)
	if err != nil {
		http.Error(w, `{"error":"failed to get shared projects"}`, http.StatusInternalServerError)
		return
	}

	// T-23.19-04: never expose ownership the caller cannot reach. Locally
	// owned projects use the same member-or-owner gate as the sync path;
	// remote rows are authorized by the verified contact's own grant, not by
	// a colliding local project id.
	accessible := make([]db.Project, 0, len(shared.MyProjectsWhereTheyCollaborate))
	for _, p := range shared.MyProjectsWhereTheyCollaborate {
		if h.Database.CheckProjectAccess(userID, p.ID, "", false) {
			accessible = append(accessible, p)
		}
	}
	shared.MyProjectsWhereTheyCollaborate = accessible

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(shared)
}

// handleProjectPingStatus returns the last ping timestamp and notified count
// for the current user's projects. Mounted at /api/projects/ping-status
// behind gate middleware for the collaborator UI.
func handleProjectPingStatus(database *db.Database) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		userID := GetUserID(r)
		projectIDStr := r.URL.Query().Get("project_id")
		if projectIDStr == "" {
			http.Error(w, `{"error":"project_id required"}`, http.StatusBadRequest)
			return
		}
		projectID, err := strconv.ParseInt(projectIDStr, 10, 64)
		if err != nil {
			http.Error(w, `{"error":"invalid project_id"}`, http.StatusBadRequest)
			return
		}

		status, err := database.GetProjectPingStatus(userID, projectID)
		if err != nil {
			http.Error(w, `{"error":"failed to get ping status"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(status)
	}
}
