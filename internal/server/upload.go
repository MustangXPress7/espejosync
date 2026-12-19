package server

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	stdsync "sync"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// uploadSession tracks one resumable large-file upload (RP-01). Chunks are
// appended sequentially into a blob under .espejosync/uploads/ and committed
// into .pending/<userID>/<path> by the complete step.
//
// SourcePath is empty for plain uploads. A large move (D-21) sets it to the
// move's old path, and completion records a "move" pending change carrying
// that source instead of an "upload" — so the owner removes the old path at
// review. The destination (RelPath) is fixed at init and every later request
// only references the session id, so a resumed session can never write
// outside the destination it was created with.
type uploadSession struct {
	ID        string
	UserID    int64
	ProjectID int64
	// GlobalProjectID / RemoteProjectID pin the resolution taken at init
	// (SC3): chunk/commit/sweep rebuild the project from these, never from
	// a same-int local homonym. Empty/zero on legacy sessions.
	GlobalProjectID string
	RemoteProjectID int64
	RelPath         string
	SourcePath      string
	Size            int64
	SHA256          string
	Received        int64
	InstanceID      string
	InstanceName    string
	Note            string // 24.19-03: nota opcional del colaborador al enviar
	CreatedAt       time.Time
	lastActivity    time.Time // guarded by uploadMu; zero until first chunk
}

// UpdatedAt reports the last known activity time for janitorial sweeps.
func (s *uploadSession) UpdatedAt() time.Time {
	if s.lastActivity.IsZero() {
		return s.CreatedAt
	}
	return s.lastActivity
}

func touchSession(sess *uploadSession) {
	sess.lastActivity = time.Now()
}

// maxChunkBytes bounds a single chunk request body (chunk + framing slack).
var maxChunkBytes = sync.MaxChunkBytes

var uploadMu stdsync.Mutex

// uploads is in-memory only: if the server restarts mid-upload the client
// gets a 404 from status and restarts the transfer from zero.
var uploads = map[string]*uploadSession{}

func newUploadID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (h *SyncHandler) uploadBlobPath(projectDir, id string) string {
	return filepath.Join(projectDir, ".espejosync", "uploads", id+".blob")
}

func jsonError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]interface{}{"error": msg})
}

// projectForUpload resolves a local project or a live custodian-hosted
// `remote_projects` project. Mirrors `handlePush`'s hosted fallback; a
// remote_projects row alone is NOT a grant. With a gid argument the
// resolution is gid-only, exactly like resolveSyncProject (SC3).
func (h *SyncHandler) projectForUpload(projectID int64, globalID ...string) (*db.Project, error) {
	project, _, err := h.resolveUploadProject(projectID, firstVariadic(globalID))
	return project, err
}

func firstVariadic(values []string) string {
	if len(values) > 0 {
		return values[0]
	}
	return ""
}

// sessionProject rebuilds the project for an existing upload session from
// its stored resolution (SC3): a gid session resolves by gid only and its
// resolved hosted row must still be the row pinned at init; a legacy
// session keeps the exact int resolution.
func (h *SyncHandler) sessionProject(sess *uploadSession) (*db.Project, error) {
	if sess == nil {
		return nil, fmt.Errorf("project not found")
	}
	project, rp, err := h.resolveUploadProject(sess.ProjectID, sess.GlobalProjectID)
	if err != nil {
		return nil, err
	}
	if sess.RemoteProjectID > 0 && (rp == nil || int64(rp.ID) != sess.RemoteProjectID) {
		return nil, fmt.Errorf("project not found")
	}
	return project, nil
}

// resolveUploadProject is projectForUpload plus the resolved hosted row
// (nil for local projects), sharing resolveSyncProject's semantics.
func (h *SyncHandler) resolveUploadProject(projectID int64, gid string) (*db.Project, *db.RemoteProject, error) {
	res := h.resolveSyncProject(projectID, gid)
	if res.status != 0 {
		return nil, nil, fmt.Errorf("project not found")
	}
	// resolveSyncProject's legacy path can surface a hosted row; the
	// gid-only path already carries it. Re-read by row id when the
	// synthetic project came from a hosted row without one attached.
	return res.project, res.rp, nil
}

// startUploadSession validates the request and creates a resumable upload
// session + blob. Shared by the HTTP init endpoint and the WebRTC data
// channel path. sourcePath is empty for uploads and carries the move's old
// path for large moves (D-21). Uses pathguard for canonical root boundary.
func (h *SyncHandler) startUploadSession(userID int64, projectID int64, globalProjectID, rel, sourcePath string, size int64, sha256Hex, instanceID, instanceName string, extraMemberOK ...bool) (*uploadSession, error) {
	// SC3: a gid-bearing init resolves by global identity only and pins
	// the resolved row in the session; an empty gid (legacy clients and
	// the WebRTC path) keeps the exact legacy resolution.
	project, resolvedRP, err := h.resolveUploadProject(projectID, globalProjectID)
	if err != nil {
		return nil, err
	}
	member, err := h.memberFor(projectID, userID)
	memberOK := err == nil && member != nil && member.Access == "rw"
	if !memberOK && len(extraMemberOK) > 0 {
		memberOK = extraMemberOK[0]
	}
	if !memberOK {
		return nil, fmt.Errorf("access denied")
	}
	rel = strings.TrimPrefix(filepath.ToSlash(rel), "/")
	if !safeRelPath(rel) {
		return nil, fmt.Errorf("invalid path")
	}
	// A move's source gets the same traversal guard as its destination:
	// the owner will remove that path from the canonical tree at review.
	if sourcePath != "" {
		sourcePath = strings.TrimPrefix(filepath.ToSlash(sourcePath), "/")
		if !safeRelPath(sourcePath) {
			return nil, fmt.Errorf("invalid path")
		}
	}
	if size <= 0 || sha256Hex == "" {
		return nil, fmt.Errorf("size and sha256 required")
	}

	projectDir := projectDirFor(project, h.StorageRoot)
	// Enforce project quota before allocating disk space.
	if growth := size; growth > 0 {
		if err := enforceProjectQuota(project, projectDir, growth); err != nil {
			return nil, err
		}
	}

	// Use pathguard to resolve and validate the uploads directory
	uploadsDirRel := filepath.ToSlash(filepath.Join(".espejosync", "uploads"))
	uploadsDirRel = filepath.Clean(uploadsDirRel)
	_, uploadsRelPath, err := ResolvePath(projectDir, uploadsDirRel)
	if err != nil {
		return nil, fmt.Errorf("resolve uploads dir: %w", err)
	}

	root, err := OpenRoot(projectDir)
	if err != nil {
		return nil, fmt.Errorf("open root: %w", err)
	}
	defer root.Close()

	if err := root.MkdirAll(uploadsRelPath, 0o755); err != nil {
		return nil, fmt.Errorf("failed to access project")
	}

	id := newUploadID()
	blobRel := filepath.ToSlash(filepath.Join(".espejosync", "uploads", id+".blob"))
	blobRel = filepath.Clean(blobRel)
	_, blobRelPath, err := ResolvePath(projectDir, blobRel)
	if err != nil {
		return nil, fmt.Errorf("resolve blob path: %w", err)
	}

	// Create blob file through root
	f, err := root.OpenFile(blobRelPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("failed to create upload")
	}
	f.Close()

	sess := &uploadSession{
		ID: id, UserID: userID, ProjectID: projectID,
		RelPath: rel, SourcePath: sourcePath, Size: size, SHA256: sha256Hex,
		InstanceID: instanceID, InstanceName: instanceName,
		CreatedAt: time.Now(),
	}
	if strings.TrimSpace(globalProjectID) != "" {
		sess.GlobalProjectID = strings.TrimSpace(globalProjectID)
		if resolvedRP != nil {
			sess.RemoteProjectID = int64(resolvedRP.ID)
			sess.ProjectID = resolvedRP.ProjectID
		}
	}
	uploadMu.Lock()
	uploads[id] = sess
	uploadMu.Unlock()

	slog.Info("sync/upload: session started", "upload_id", id, "path", rel,
		"size", size, "user_id", userID)
	h.sweepStaleUploads()
	return sess, nil
}

// sweepStaleUploads drops sessions idle for more than a day and their blobs.
func (h *SyncHandler) sweepStaleUploads() {
	type staleSess struct {
		id              string
		projectID       int64
		globalProjectID string
	}
	var stale []staleSess
	now := time.Now()
	uploadMu.Lock()
	live := make(map[string]struct{}, len(uploads))
	for id, s := range uploads {
		live[id] = struct{}{}
		if now.Sub(s.CreatedAt) > 24*time.Hour && now.Sub(s.UpdatedAt()) > 24*time.Hour {
			stale = append(stale, staleSess{id: id, projectID: s.ProjectID, globalProjectID: s.GlobalProjectID})
			delete(uploads, id)
			delete(live, id)
		}
	}
	uploadMu.Unlock()
	for _, s := range stale {
		// SC3: a gid session's blob is removed only under the tree its
		// stored gid resolves to; an unresolvable gid removes nothing.
		if strings.TrimSpace(s.globalProjectID) != "" {
			if project, _, err := h.resolveUploadProject(s.projectID, s.globalProjectID); err == nil && project != nil {
				os.Remove(h.uploadBlobPath(projectDirFor(project, h.StorageRoot), s.id))
			} else {
				slog.Warn("sync/upload: stale gid session no longer resolves; blob left in place", "upload_id", s.id, "project_id", s.projectID)
			}
			continue
		}
		if project, err := h.Database.GetProjectByID(s.projectID); err == nil {
			os.Remove(h.uploadBlobPath(projectDirFor(project, h.StorageRoot), s.id))
		}
	}

	// GC orphan upload blobs (not in any live session) and orphan staged keys
	// (no active pending/applied row). Never touch live session blobs.
	activeKeys, _ := h.Database.ActivePendingChangeStagedKeys()
	projects, err := h.Database.ListAllProjects()
	if err != nil {
		return
	}
	for _, p := range projects {
		projectDir := projectDirFor(&p, h.StorageRoot)
		// Orphan blobs: .espejosync/uploads/*.blob not belonging to a live session.
		uploadsDir := filepath.Join(projectDir, ".espejosync", "uploads")
		if entries, err := os.ReadDir(uploadsDir); err == nil {
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".blob") {
					continue
				}
				id := strings.TrimSuffix(e.Name(), ".blob")
				if _, ok := live[id]; ok {
					continue
				}
				info, err := e.Info()
				if err == nil && now.Sub(info.ModTime()) < 10*time.Minute {
					continue
				}
				_ = os.Remove(filepath.Join(uploadsDir, e.Name()))
			}
		}
		// Orphan staged keys: by-key/* not referenced by any active pending change.
		for _, root := range stagingRoots(p.ID, projectDir, h.StorageRoot, h.TempDir) {
			byKeyDir := filepath.Join(root, "by-key")
			entries, err := os.ReadDir(byKeyDir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				key := e.Name()
				if _, ok := activeKeys[key]; ok {
					continue
				}
				info, err := e.Info()
				if err == nil && now.Sub(info.ModTime()) < 10*time.Minute {
					// Grace period: in-flight push may have staged but not yet inserted row.
					continue
				}
				_ = os.Remove(filepath.Join(byKeyDir, key))
			}
		}
	}
}

// commitUploadSession verifies the assembled blob (size + total SHA-256),
// stages it under a key-derived path as a PendingChange and removes the session.
// Shared by the HTTP complete endpoint and the WebRTC path.
// Uses pathguard for canonical root boundary and post-open identity verification.
func (h *SyncHandler) commitUploadSession(sess *uploadSession, via string) (int64, error) {
	if sess.Received != sess.Size {
		return 0, fmt.Errorf("incomplete upload: %d/%d bytes", sess.Received, sess.Size)
	}
	project, err := h.sessionProject(sess)
	if err != nil {
		return 0, err
	}
	projectDir := projectDirFor(project, h.StorageRoot)

	// Restricciones de sincronización por colaborador (24.19-08): el custodio
	// evalúa la política antes de aceptar el cambio (draft->parked). Defensa en
	// profundidad (el cliente también la consulta).
	if rules, rerr := loadCollaboratorRulesForUser(h.Database, sess.ProjectID, sess.UserID); rerr != nil {
		return 0, fmt.Errorf("no se pudieron validar las restricciones de sincronización")
	} else if len(rules) > 0 {
		action := "upload"
		if strings.TrimSpace(sess.SourcePath) != "" {
			action = "move"
		}
		op := sync.Op{Type: action, Path: sess.RelPath, TargetPath: sess.SourcePath, Size: sess.Size}
		manifest := sync.Manifest{sess.RelPath: sync.FileMeta{Size: sess.Size, Hash: sess.SHA256}}
		if msg := collaboratorRuleViolation(rules, op, manifest); msg != "" {
			return 0, fmt.Errorf("%s", msg)
		}
	}

	blobRel := filepath.ToSlash(filepath.Join(".espejosync", "uploads", sess.ID+".blob"))
	blobRel = filepath.Clean(blobRel)
	_, blobRelPath, err := ResolvePath(projectDir, blobRel)
	if err != nil {
		return 0, fmt.Errorf("resolve blob path: %w", err)
	}

	root, err := OpenRoot(projectDir)
	if err != nil {
		return 0, fmt.Errorf("open root: %w", err)
	}
	defer root.Close()

	// Verify blob size via root
	blobInfo, err := root.Stat(blobRelPath)
	if err != nil || blobInfo.Size() != sess.Size {
		return 0, fmt.Errorf("uploaded data missing or wrong size")
	}
	totalHash, err := sync.HashFile(filepath.Join(projectDir, blobRelPath))
	if err != nil {
		return 0, fmt.Errorf("failed to verify upload")
	}
	if totalHash != sess.SHA256 {
		root.Remove(blobRelPath)
		uploadMu.Lock()
		delete(uploads, sess.ID)
		uploadMu.Unlock()
		return 0, fmt.Errorf("total sha256 mismatch")
	}

	// Stage at a key-derived path (24.3-05 / C-05): never user+rel.
	stagedKey := newStagingKey()
	base, err := stagingDir(sess.ProjectID, projectDir, h.StorageRoot, h.TempDir, sess.UserID)
	if err != nil {
		return 0, fmt.Errorf("failed to stage upload")
	}
	stageRoot, err := OpenRoot(base)
	if err != nil {
		return 0, fmt.Errorf("open root: %w", err)
	}
	defer stageRoot.Close()

	keyRel := stagedKeyRelPath(stagedKey)
	absKey, keyRelPath, err := ResolvePath(base, keyRel)
	if err != nil {
		return 0, fmt.Errorf("resolve pending path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absKey), 0o755); err != nil {
		return 0, fmt.Errorf("failed to stage upload")
	}
	// Move the verified blob into key staging. Copy+remove for cross-root safety.
	src, err := root.OpenFile(blobRelPath, os.O_RDONLY, 0)
	if err != nil {
		return 0, fmt.Errorf("failed to open upload")
	}
	dst, err := stageRoot.OpenFile(keyRelPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		src.Close()
		return 0, fmt.Errorf("failed to stage upload")
	}
	if !VerifyHandleIdentity(stageRoot, dst, base, keyRelPath) {
		dst.Close()
		src.Close()
		return 0, fmt.Errorf("post-open identity mismatch")
	}
	if _, err := sync.CopyLarge(dst, src); err != nil {
		dst.Close()
		src.Close()
		_ = stageRoot.Remove(keyRelPath)
		return 0, fmt.Errorf("failed to stage upload")
	}
	if err := dst.Close(); err != nil {
		src.Close()
		return 0, fmt.Errorf("failed to stage upload")
	}
	src.Close()
	// Remove blob after successful copy.
	_ = root.Remove(blobRelPath)

	// Case-safe sidecar pointer (rel -> key) for lookups without staged_key.
	sidecarRel := stagedSidecarRelPath(sess.UserID, normalizedStagingRel(sess.RelPath))
	absSide, sideRelPath, err := ResolvePath(base, sidecarRel)
	if err == nil {
		if mkErr := os.MkdirAll(filepath.Dir(absSide), 0o755); mkErr == nil {
			if sf, oerr := stageRoot.OpenFile(sideRelPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); oerr == nil {
				if VerifyHandleIdentity(stageRoot, sf, base, sideRelPath) {
					_, _ = sf.Write([]byte(stagedKey))
				}
				_ = sf.Close()
			}
		}
	}

	instanceID := sess.InstanceID
	if instanceID == "" {
		instanceID = "unknown"
	}
	// A session carrying a source path is a large move (D-21): the bytes
	// staged at the destination become a move pending change so the owner
	// removes the old path at review. Plain uploads keep the exact pending
	// change they have always produced.
	action := "upload"
	sourcePath := ""
	details := fmt.Sprintf("Subir %s", sess.RelPath)
	activity := fmt.Sprintf("Subida por chunks completada: %s (%s)", sess.RelPath, humanIBytes(sess.Size))
	if sess.SourcePath != "" {
		action = "move"
		sourcePath = sess.SourcePath
		details = fmt.Sprintf("Mover %s → %s", sess.SourcePath, sess.RelPath)
		activity = fmt.Sprintf("Movimiento por chunks completado: %s → %s (%s)", sess.SourcePath, sess.RelPath, humanIBytes(sess.Size))
	}
	// Nota opcional del colaborador al enviar (24.19-03): prima sobre la
	// descripción automática cuando el remitente la proporciona.
	if strings.TrimSpace(sess.Note) != "" {
		details = strings.TrimSpace(sess.Note)
	}
	changeID, err := func() (int64, error) {
		var changeID int64
		err := h.Database.WithTx(func(tx *sql.Tx) error {
			id, err := h.Database.CreatePendingChangeFullWithStagedKey(
				sess.ProjectID, sess.UserID, action, sourcePath, sess.RelPath, details, instanceID, sess.InstanceName, "", stagedKey, tx)
			if err != nil {
				return err
			}
			changeID = id
			if err := h.Database.LogActivity(sess.UserID, "sync_push", project.Name, activity, tx); err != nil {
				return err
			}
			// Transfer trace (R22-02): the chunked completion path writes
			// the same received event as the small-file push path, so both
			// transports leave an indistinguishable trace.
			return h.Database.LogActivity(sess.UserID, "sync_push_received", project.Name, activity, tx)
		})
		return changeID, err
	}()
	if err != nil {
		// Best-effort cleanup of staged key; GC will also collect orphans.
		_ = stageRoot.Remove(keyRelPath)
		return 0, fmt.Errorf("failed to record change")
	}

	uploadMu.Lock()
	delete(uploads, sess.ID)
	uploadMu.Unlock()

	slog.Info("sync/upload: completed", "upload_id", sess.ID, "change_id", changeID, "via", via)

	return changeID, nil
}

// handleUploadInit starts a resumable upload session.
// Body: {project_id, path, size, sha256, instance_id?, instance_name?, source_path?}
// source_path is only sent by the move leg; uploads keep their exact
// previous request shape.
func (h *SyncHandler) handleUploadInit(w http.ResponseWriter, r *http.Request) {
	// C-13/D-24.3-02: state-changing routes must not accept GET.
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "método no permitido")
		return
	}
	userID := GetUserID(r)
	var req struct {
		ProjectID       int64  `json:"project_id"`
		GlobalProjectID string `json:"global_project_id"`
		Path            string `json:"path"`
		SourcePath      string `json:"source_path"`
		Size            int64  `json:"size"`
		SHA256          string `json:"sha256"`
		InstanceID      string `json:"instance_id"`
		InstanceName    string `json:"instance_name"`
		Note            string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request")
		return
	}
	// Membership: local `project_members` rw OR `remote_project_members`
	// `approved` OR project-scoped verified token, mirroring `handlePush`.
	// No `remote_projects`-only shortcut; no self-heal (D-04/D-05/INV-16).
	memberOK := false
	if member, mErr := h.memberFor(req.ProjectID, userID); mErr == nil && member != nil && member.Access == "rw" {
		memberOK = true
	}
	if !memberOK {
		memberOK = remoteApprovedMemberForCaller(h.Database, req.ProjectID, userID, r)
	}
	// qt5 Task 3b: a revoked DID token is fenced even where the token
	// branch would otherwise grant membership.
	if tokProj := GetTokenProject(r); tokProj > 0 && tokProj == req.ProjectID && tokenMemberRevoked(h.Database, req.ProjectID, GetTokenUser(r)) {
		jsonError(w, http.StatusForbidden, "acceso denegado: la membresía fue revocada")
		return
	}
	if !memberOK && GetTokenProject(r) == req.ProjectID {
		access := strings.TrimSpace(GetTokenAccess(r))
		if access == "" || access == "rw" {
			memberOK = true
		}
	}
	// SC3: a token gid contradicting the request gid refuses before any
	// session or blob is created.
	if tokenGID := GetTokenGlobalProject(r); tokenGID != "" && strings.TrimSpace(req.GlobalProjectID) != "" &&
		!strings.EqualFold(tokenGID, strings.TrimSpace(req.GlobalProjectID)) {
		jsonError(w, http.StatusForbidden, "el token solo autoriza este proyecto")
		return
	}

	sess, err := h.startUploadSession(userID, req.ProjectID, strings.TrimSpace(req.GlobalProjectID), req.Path, req.SourcePath, req.Size, req.SHA256, req.InstanceID, req.InstanceName, memberOK)
	if err != nil {
		jsonError(w, statusForUploadErr(err.Error()), err.Error())
		return
	}
	sess.Note = strings.TrimSpace(req.Note)
	if len([]rune(sess.Note)) > 500 {
		sess.Note = string([]rune(sess.Note)[:500])
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"upload_id":  sess.ID,
		"chunk_size": sync.ChunkSize,
	})
}

// statusForUploadErr maps shared upload-session errors to HTTP codes.
func statusForUploadErr(msg string) int {
	switch {
	case msg == "project not found":
		return http.StatusNotFound
	case msg == "access denied":
		return http.StatusForbidden
	case msg == "invalid path", msg == "size and sha256 required", msg == "total sha256 mismatch":
		return http.StatusBadRequest
	case strings.HasPrefix(msg, "incomplete upload"),
		msg == "uploaded data missing or wrong size":
		return http.StatusConflict
	case strings.HasPrefix(msg, "cuota del proyecto"):
		return http.StatusForbidden
	case strings.HasPrefix(msg, "No se puede enviar"):
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}

// handleUploadChunk appends one chunk (raw body) at ?offset=. The expected
// chunk SHA-256 travels in X-Chunk-Sha256 and is verified while streaming.
// Uses pathguard for canonical root boundary and post-open identity verification.
func (h *SyncHandler) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	// C-13/D-24.3-02: state-changing routes must not accept GET.
	if r.Method != http.MethodPut {
		jsonError(w, http.StatusMethodNotAllowed, "método no permitido")
		return
	}
	userID := GetUserID(r)
	id := r.URL.Query().Get("upload_id")
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if id == "" || err != nil || offset < 0 {
		jsonError(w, http.StatusBadRequest, "upload_id and offset required")
		return
	}
	uploadMu.Lock()
	sess, ok := uploads[id]
	uploadMu.Unlock()
	if !ok || sess.UserID != userID {
		jsonError(w, http.StatusNotFound, "la sesi?n de subida no existe; la reanudaci?n no es posible, inicia la transferencia de nuevo")
		return
	}
	if offset != sess.Received {
		writeJSON(w, http.StatusConflict, map[string]interface{}{
			"error":    "offset mismatch",
			"received": sess.Received,
		})
		return
	}
	if offset >= sess.Size {
		jsonError(w, http.StatusBadRequest, "offset beyond file size")
		return
	}

	project, err := h.sessionProject(sess)
	if err != nil {
		jsonError(w, http.StatusNotFound, "project not found")
		return
	}
	projectDir := projectDirFor(project, h.StorageRoot)

	r.Body = http.MaxBytesReader(w, r.Body, int64(maxChunkBytes))
	expected := r.Header.Get("X-Chunk-Sha256")
	if len(expected) != 64 {
		jsonError(w, http.StatusBadRequest, "X-Chunk-Sha256 required")
		return
	}

	blobRel := filepath.ToSlash(filepath.Join(".espejosync", "uploads", id+".blob"))
	blobRel = filepath.Clean(blobRel)
	_, blobRelPath, err := ResolvePath(projectDir, blobRel)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "resolve blob path failed")
		return
	}

	root, err := OpenRoot(projectDir)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "open root failed")
		return
	}
	defer root.Close()

	f, err := root.OpenFile(blobRelPath, os.O_WRONLY, 0o644)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to open upload")
		return
	}
	defer f.Close()

	// Post-open identity verification for critical write
	if !VerifyHandleIdentity(root, f, projectDir, blobRelPath) {
		jsonError(w, http.StatusInternalServerError, "post-open identity mismatch")
		return
	}

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		jsonError(w, http.StatusInternalServerError, "seek failed")
		return
	}

	hasher := sha256.New()
	tee := io.TeeReader(r.Body, hasher)
	n, err := sync.CopyLarge(f, tee)
	if err != nil && err != io.ErrUnexpectedEOF {
		uploadMu.Lock()
		sess.Received = offset // discard partial chunk
		uploadMu.Unlock()
		jsonError(w, http.StatusBadRequest, "chunk truncated or too large")
		return
	}
	if err := f.Sync(); err != nil {
		jsonError(w, http.StatusInternalServerError, "write failed")
		return
	}
	got := hex.EncodeToString(hasher.Sum(nil))
	if got != expected {
		uploadMu.Lock()
		sess.Received = offset
		uploadMu.Unlock()
		jsonError(w, http.StatusBadRequest, "chunk hash mismatch")
		return
	}

	uploadMu.Lock()
	sess.Received = offset + n
	touchSession(sess)
	received := sess.Received
	uploadMu.Unlock()

	// Report real bytes received for this chunk under the session's
	// verified projectID (24.15-08; never sess.ID as the key). The
	// session id rides in sessionID so every chunk updates the same
	// composite key; intermediate chunks clear nothing, and only the
	// chunk that completes the session clears that exact key.
	if project != nil && received > 0 {
		rpID := sess.ProjectID
		ReportTransferDetailed(
			rpID, "upload", "http", received, sess.Size,
			"upload", "upload", project.Name, "", "", "",
			"", "transfer", sess.ID, false, false, false,
		)
		if received >= sess.Size {
			clearTransferComposite(rpID, "upload", "upload", sess.ID)
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"received": received})
}

// handleUploadStatus reports progress so clients can resume after a failure.
func (h *SyncHandler) handleUploadStatus(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	id := r.URL.Query().Get("upload_id")
	uploadMu.Lock()
	sess, ok := uploads[id]
	uploadMu.Unlock()
	if !ok || sess.UserID != userID {
		jsonError(w, http.StatusNotFound, "la sesión de subida no existe; la reanudación no es posible, inicia la transferencia de nuevo")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"received": sess.Received,
		"size":     sess.Size,
		"path":     sess.RelPath,
	})
}

// handleUploadComplete verifies the assembled blob (size + total SHA-256),
// stages it as a pending change and cleans up the session.
func (h *SyncHandler) handleUploadComplete(w http.ResponseWriter, r *http.Request) {
	// C-13/D-24.3-02: state-changing routes must not accept GET.
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "método no permitido")
		return
	}
	userID := GetUserID(r)
	var req struct {
		UploadID string `json:"upload_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.UploadID == "" {
		jsonError(w, http.StatusBadRequest, "upload_id required")
		return
	}
	uploadMu.Lock()
	sess, ok := uploads[req.UploadID]
	uploadMu.Unlock()
	if !ok || sess.UserID != userID {
		jsonError(w, http.StatusNotFound, "la sesi?n de subida no existe; la reanudaci?n no es posible, inicia la transferencia de nuevo")
		return
	}

	changeID, err := h.commitUploadSession(sess, "http")
	if err != nil {
		jsonError(w, statusForUploadErr(err.Error()), err.Error())
		return
	}
	// 24.15-08 (G-24.15-4D, S3): no post-completion re-report here. The
	// completing chunk already reported the final bytes before its exact
	// clear; re-reporting without a later clear re-armed the entry until
	// the TTL and painted the phantom «bajando» row. Deleted (INV-18).
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"change_id": changeID,
		"message":   "subida completa",
	})
}

func humanIBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
