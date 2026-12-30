package server

import (
	"crypto/rand"
	"encoding/hex"
	stdsync "sync"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

type FilesHandler struct {
	StorageRoot string
	Database    *db.Database
}

type explorerUploadSession struct {
	ID        string
	UserID    int64
	ProjectID int64
	ProjectDir string
	BasePath  string
	FileName  string
	Size      int64
	Received  int64
	PartPath  string
}

var (
	explorerUploadsMu stdsync.Mutex
	explorerUploads   = map[string]*explorerUploadSession{}
)

type FileEntry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	IsDir    bool   `json:"is_dir"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
	// PersistentKind is the F-26 (D-08) batched flag: "persistent" for an
	// ordinary delete-protection mark, "project_file" for the owner label,
	// empty when the path is not marked. Annotated from ONE query per
	// listing (see handleList) — never a per-row IsPersistent lookup.
	PersistentKind string `json:"persistent_kind,omitempty"`
}

func (h *FilesHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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

	project, err := h.Database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}

	projectDir := project.StoragePath
	if projectDir == "" {
		projectDir = filepath.Join(h.StorageRoot, "projects", project.Name)
	}
	if err := os.MkdirAll(projectDir, 0755); err != nil {
		http.Error(w, `{"error":"failed to create project directory"}`, http.StatusInternalServerError)
		return
	}

	switch r.Method {
	case "GET":
		action := r.URL.Query().Get("action")
		switch action {
		case "download":
			h.handleDownload(w, r, userID, projectID, projectDir)
		case "preview":
			h.handlePreview(w, r, userID, projectID, projectDir)
		case "thumbnail":
			h.handleThumbnail(w, r, userID, projectID, projectDir)
		case "upload_status":
			h.handleUploadStatus(w, r, userID, projectID, projectDir)
		default:
			h.handleList(w, r, userID, projectID, projectDir)
		}
	case "POST":
		action := r.URL.Query().Get("action")
		switch action {
		case "mkdir":
			h.handleMkdir(w, r, userID, projectID, projectDir)
		case "upload":
			h.handleUpload(w, r, userID, projectID, projectDir)
		case "upload_init":
			h.handleUploadInit(w, r, userID, projectID, projectDir)
		case "upload_complete":
			h.handleUploadComplete(w, r, userID, projectID, projectDir)
		case "move":
			h.handleMove(w, r, userID, projectID, projectDir)
		case "bulk":
			h.handleBulk(w, r, userID, projectID, projectDir)
		default:
			http.Error(w, `{"error":"unknown action"}`, http.StatusBadRequest)
		}
	case "PUT":
		action := r.URL.Query().Get("action")
		switch action {
		case "upload_chunk":
			h.handleUploadChunk(w, r, userID, projectID, projectDir)
		default:
			http.Error(w, `{"error":"unknown action"}`, http.StatusBadRequest)
		}
	case "DELETE":
		h.handleDelete(w, r, userID, projectID, projectDir)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// resolveAndOpenRoot resolves the target path and opens the project root.
// Returns the absolute target path, the relative path from the canonical root, and the os.Root handle.
func (h *FilesHandler) resolveAndOpenRoot(projectDir, targetRel string) (string, string, *os.Root, error) {
	absTarget, relPath, err := ResolvePath(projectDir, targetRel)
	if err != nil {
		return "", "", nil, err
	}
	root, err := OpenRoot(projectDir)
	if err != nil {
		return "", "", nil, err
	}
	return absTarget, relPath, root, nil
}

func (h *FilesHandler) handleList(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	reqPath := r.URL.Query().Get("path")

	absTarget, _, root, err := h.resolveAndOpenRoot(projectDir, reqPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	defer root.Close()

	if !h.Database.CheckProjectAccess(userID, projectID, reqPath, false) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	entries, err := os.ReadDir(absTarget)
	if err != nil {
		if os.IsNotExist(err) {
			json.NewEncoder(w).Encode([]FileEntry{})
			return
		}
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	files := make([]FileEntry, 0, len(entries))
	// F-26 (D-08): ONE query per listing, annotated in memory. A per-row
	// IsPersistent call here would be an N+1 against persistent_resources on
	// every folder open, so the whole mark set is loaded once and each
	// entry is looked up in the map below.
	persistentKinds, err := h.Database.ListPersistentKinds(projectID)
	if err != nil {
		slog.Warn("files/list: persistent flag lookup failed, listing without flags", "project", projectID, "error", err)
		persistentKinds = map[string]string{}
	}
	// Normalize the stored spellings once (Pitfall 1): marks arrive with
	// the spelling the UI sent ("suelto.txt") while listings build
	// filepath.Join(reqPath, name) ("/suelto.txt" from root). Both sides go
	// through normalizePersistentPath so either spelling annotates.
	normalizedKinds := make(map[string]string, len(persistentKinds))
	for p, k := range persistentKinds {
		normalizedKinds[normalizePersistentPath(p)] = k
	}
	for _, entry := range entries {
		// 22-29-gap: the project-internal subtrees (.pending holds the
		// collaborator staging area, .espejosync holds snapshots/reviews/
		// backups) are implementation detail, never project content. They are
		// filtered HERE, in the handler that feeds the explorer, and not in
		// the JS renderer: the JSON is also consumed by WebDAV-adjacent and
		// test callers, so a client-side filter would leave the leak in place
		// for every non-browser consumer. Same name set as snapshots.go uses
		// to skip them when copying a tree.
		if isInternalProjectDir(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}

		relEntryPath := filepath.ToSlash(filepath.Join(reqPath, entry.Name()))

		files = append(files, FileEntry{
			Name:           entry.Name(),
			Path:           relEntryPath,
			IsDir:          entry.IsDir(),
			Size:           info.Size(),
			Modified:       info.ModTime().UTC().Format(time.RFC3339),
			PersistentKind: normalizedKinds[normalizePersistentPath(relEntryPath)],
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(files)
}

// normalizePersistentPath is the single normalization point between stored
// persistent_resources.resource_path rows and listing entry paths (Pitfall 1).
// IsPersistent is exact-match only, while marks arrive with the spelling the
// UI sent ("suelto.txt") and listings build filepath.Join(reqPath, name)
// ("/suelto.txt" from root). Both sides are slash-normalized and stripped of
// one leading slash so either spelling annotates. All project paths are
// root-relative by construction (resolveAndOpenRoot + CheckProjectAccess gate
// them), so no absolute filesystem path can reach this comparison.
func normalizePersistentPath(p string) string {
	p = filepath.ToSlash(p)
	return strings.TrimPrefix(p, "/")
}


func (h *FilesHandler) newExplorerUploadID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func (h *FilesHandler) explorerUploadDir(projectDir string) string {
	return filepath.Join(projectDir, ".espejosync-uploads")
}

func (h *FilesHandler) handleUploadInit(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
		return
	}
	safeName := filepath.Base(strings.TrimSpace(req.Name))
	if safeName == "." || safeName == "" || safeName == string(filepath.Separator) {
		http.Error(w, `{"error":"name required"}`, http.StatusBadRequest)
		return
	}
	basePath := strings.TrimSpace(req.Path)
	_, _, root, err := h.resolveAndOpenRoot(projectDir, basePath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	root.Close()
	if !h.Database.CheckProjectAccess(userID, projectID, basePath, true) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	id, err := h.newExplorerUploadID()
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	uploadDir := h.explorerUploadDir(projectDir)
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	partPath := filepath.Join(uploadDir, id+".part")
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	f.Close()
	sess := &explorerUploadSession{ID: id, UserID: userID, ProjectID: projectID, ProjectDir: projectDir, BasePath: basePath, FileName: safeName, Size: req.Size, Received: 0, PartPath: partPath}
	explorerUploadsMu.Lock()
	explorerUploads[id] = sess
	explorerUploadsMu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"upload_id": id, "received": 0})
}

func (h *FilesHandler) getExplorerUpload(id string, userID, projectID int64) (*explorerUploadSession, bool) {
	explorerUploadsMu.Lock()
	sess, ok := explorerUploads[id]
	explorerUploadsMu.Unlock()
	if !ok || sess.UserID != userID || sess.ProjectID != projectID {
		return nil, false
	}
	return sess, true
}

func (h *FilesHandler) handleUploadStatus(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	id := r.URL.Query().Get("upload_id")
	sess, ok := h.getExplorerUpload(id, userID, projectID)
	if !ok {
		http.Error(w, `{"error":"upload not found"}`, http.StatusNotFound)
		return
	}
	explorerUploadsMu.Lock()
	received := sess.Received
	size := sess.Size
	name := sess.FileName
	explorerUploadsMu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"upload_id": id, "received": received, "size": size, "name": name})
}

func (h *FilesHandler) handleUploadChunk(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	id := r.URL.Query().Get("upload_id")
	sess, ok := h.getExplorerUpload(id, userID, projectID)
	if !ok {
		http.Error(w, `{"error":"upload not found"}`, http.StatusNotFound)
		return
	}
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || offset < 0 {
		http.Error(w, `{"error":"invalid offset"}`, http.StatusBadRequest)
		return
	}
	explorerUploadsMu.Lock()
	if offset != sess.Received {
		received := sess.Received
		explorerUploadsMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]interface{}{"error": "offset mismatch", "received": received})
		return
	}
	partPath := sess.PartPath
	explorerUploadsMu.Unlock()

	f, err := os.OpenFile(partPath, os.O_WRONLY, 0644)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		f.Close()
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	n, err := io.Copy(f, r.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	explorerUploadsMu.Lock()
	sess.Received = offset + n
	received := sess.Received
	explorerUploadsMu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"upload_id": id, "received": received})
}

func (h *FilesHandler) handleUploadComplete(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	var req struct {
		UploadID string `json:"upload_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
		return
	}
	sess, ok := h.getExplorerUpload(req.UploadID, userID, projectID)
	if !ok {
		http.Error(w, `{"error":"upload not found"}`, http.StatusNotFound)
		return
	}
	explorerUploadsMu.Lock()
	partPath := sess.PartPath
	basePath := sess.BasePath
	safeName := sess.FileName
	explorerUploadsMu.Unlock()

	reqPath := basePath
	_, _, root, err := h.resolveAndOpenRoot(projectDir, reqPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	root.Close()
	if !h.Database.CheckProjectAccess(userID, projectID, reqPath, true) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	pendingRel := filepath.ToSlash(filepath.Join(".pending", fmt.Sprintf("%d", userID), reqPath))
	pendingRel = filepath.Clean(pendingRel)
	_, _, pendingRoot, err := h.resolveAndOpenRoot(projectDir, pendingRel)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	defer pendingRoot.Close()
	if err := pendingRoot.MkdirAll(".", 0755); err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	fileRel := filepath.ToSlash(filepath.Join(pendingRel, safeName))
	parentRel := filepath.Dir(fileRel)
	if parentRel != "." && parentRel != "" {
		if err := pendingRoot.MkdirAll(parentRel, 0755); err != nil {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
	}
	src, err := os.Open(partPath)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	dst, err := pendingRoot.OpenFile(fileRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		src.Close()
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	if !VerifyHandleIdentity(pendingRoot, dst, projectDir, fileRel) {
		src.Close()
		dst.Close()
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	if _, err := io.Copy(dst, src); err != nil {
		src.Close()
		dst.Close()
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	src.Close()
	dst.Close()
	_ = os.Remove(partPath)

	targetPath := filepath.ToSlash(filepath.Join(reqPath, safeName))
	h.Database.CreatePendingChange(projectID, userID, "upload", fileRel, targetPath, safeName)
	h.Database.LogActivity(userID, "upload", reqPath, fmt.Sprintf("%s en %s", safeName, reqPath))

	explorerUploadsMu.Lock()
	delete(explorerUploads, req.UploadID)
	explorerUploadsMu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "name": safeName, "path": targetPath})
}

func (h *FilesHandler) handleDownload(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	reqPath := r.URL.Query().Get("path")
	if reqPath == "" {
		http.Error(w, `{"error":"path required"}`, http.StatusBadRequest)
		return
	}

	_, relPath, root, err := h.resolveAndOpenRoot(projectDir, reqPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	defer root.Close()

	if !h.Database.CheckProjectAccess(userID, projectID, reqPath, false) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	f, err := root.OpenFile(relPath, os.O_RDONLY, 0)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		} else {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		}
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, info.Name()))
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func (h *FilesHandler) handlePreview(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	reqPath := r.URL.Query().Get("path")
	if reqPath == "" {
		http.Error(w, `{"error":"path required"}`, http.StatusBadRequest)
		return
	}
	_, relPath, root, err := h.resolveAndOpenRoot(projectDir, reqPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	defer root.Close()

	if !h.Database.CheckProjectAccess(userID, projectID, reqPath, false) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	f, err := root.OpenFile(relPath, os.O_RDONLY, 0)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		} else {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		}
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, info.Name()))
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func (h *FilesHandler) handleThumbnail(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	reqPath := r.URL.Query().Get("path")
	if reqPath == "" {
		http.Error(w, `{"error":"path required"}`, http.StatusBadRequest)
		return
	}
	absTarget, relPath, root, err := h.resolveAndOpenRoot(projectDir, reqPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	defer root.Close()

	if !h.Database.CheckProjectAccess(userID, projectID, reqPath, false) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	f, err := root.OpenFile(relPath, os.O_RDONLY, 0)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		} else {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		}
		return
	}
	info, err := f.Stat()
	f.Close()
	if err != nil || info.IsDir() {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}

	thumbPath, err := sync.GenerateThumbnail(absTarget, 320, 320)
	if err != nil {
		http.Error(w, `{"error":"thumbnail unavailable"}`, http.StatusUnsupportedMediaType)
		return
	}
	thumbFile, err := os.Open(thumbPath)
	if err != nil {
		http.Error(w, `{"error":"thumbnail unavailable"}`, http.StatusInternalServerError)
		return
	}
	defer thumbFile.Close()
	thumbInfo, err := thumbFile.Stat()
	if err != nil {
		http.Error(w, `{"error":"thumbnail unavailable"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Disposition", "inline")
	http.ServeContent(w, r, filepath.Base(thumbPath), thumbInfo.ModTime(), thumbFile)
}

func (h *FilesHandler) handleMkdir(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if req.Name == "" {
		http.Error(w, `{"error":"name required"}`, http.StatusBadRequest)
		return
	}

	newPath := filepath.ToSlash(filepath.Join(req.Path, req.Name))

	_, relPath, root, err := h.resolveAndOpenRoot(projectDir, newPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	defer root.Close()

	if !h.Database.CheckProjectAccess(userID, projectID, newPath, true) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	// Create parent directories first
	parentRel := filepath.Dir(relPath)
	if parentRel != "." && parentRel != "" {
		if err := root.MkdirAll(parentRel, 0755); err != nil {
			http.Error(w, `{"error":"failed to create parent directory"}`, http.StatusInternalServerError)
			return
		}
	}

	if err := root.Mkdir(relPath, 0755); err != nil {
		http.Error(w, `{"error":"failed to create directory"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"message": "directory created"})
	h.Database.LogActivity(userID, "mkdir", newPath, req.Name)
}

func (h *FilesHandler) handleUpload(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	// 35 GB max: product domain is large video files (tens of GB). Keep a hard
	// cap to bound abuse, but do not break legitimate uploads with a 100 MB limit.
	const maxUploadBytes = 35 << 30
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, `{"error":"archivo demasiado grande o formulario inválido (límite 35 GB)"}`, http.StatusBadRequest)
		return
	}

	reqPath := r.FormValue("path")

	// Validate base directory access
	_, _, root, err := h.resolveAndOpenRoot(projectDir, reqPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	defer root.Close()

	if !h.Database.CheckProjectAccess(userID, projectID, reqPath, true) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		http.Error(w, `{"error":"no files provided"}`, http.StatusBadRequest)
		return
	}

	// Resolve pending directory path
	pendingRel := filepath.ToSlash(filepath.Join(".pending", fmt.Sprintf("%d", userID), reqPath))
	pendingRel = filepath.Clean(pendingRel)

	// Validate pending directory is under project root
	_, _, pendingRoot, err := h.resolveAndOpenRoot(projectDir, pendingRel)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	defer pendingRoot.Close()

	uploaded := 0
	for _, fileHeader := range files {
		// Sanitize filename to prevent path traversal
		safeName := filepath.Base(fileHeader.Filename)
		fileRel := filepath.ToSlash(filepath.Join(pendingRel, safeName))

		src, err := fileHeader.Open()
		if err != nil {
			continue
		}

		// Create parent directories
		parentRel := filepath.Dir(fileRel)
		if parentRel != "." && parentRel != "" {
			if err := pendingRoot.MkdirAll(parentRel, 0755); err != nil {
				src.Close()
				continue
			}
		}

		// Open file for writing (critical write - use O_NOFOLLOW equivalent via os.Root)
		dst, err := pendingRoot.OpenFile(fileRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
		if err != nil {
			src.Close()
			continue
		}

		// Post-open identity verification for critical write
		if !VerifyHandleIdentity(pendingRoot, dst, projectDir, fileRel) {
			src.Close()
			dst.Close()
			continue
		}

		if _, err := io.Copy(dst, src); err != nil {
			src.Close()
			dst.Close()
			continue
		}

		src.Close()
		dst.Close()
		uploaded++

		// Registrar cambio pendiente en BD
		targetPath := filepath.ToSlash(filepath.Join(reqPath, fileHeader.Filename))
		h.Database.CreatePendingChange(projectID, userID, "upload", fileRel, targetPath, fileHeader.Filename)
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": fmt.Sprintf("%d files uploaded", uploaded),
		"count":   uploaded,
	})

	if uploaded > 0 {
		detail := fmt.Sprintf("%d archivo(s) en %s", uploaded, reqPath)
		if uploaded == 1 && len(files) == 1 {
			detail = fmt.Sprintf("%s en %s", files[0].Filename, reqPath)
		}
		h.Database.LogActivity(userID, "upload", reqPath, detail)
	}
}

func (h *FilesHandler) handleDelete(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	reqPath := r.URL.Query().Get("path")
	if reqPath == "" {
		http.Error(w, `{"error":"path required"}`, http.StatusBadRequest)
		return
	}

	_, relPath, root, err := h.resolveAndOpenRoot(projectDir, reqPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	defer root.Close()

	if !h.Database.CheckProjectAccess(userID, projectID, reqPath, true) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	// Check if path exists
	_, err = root.Stat(relPath)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		} else {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		}
		return
	}

	// Protect persistent resources from deletion by non-owner/admin
	if h.Database.IsPersistent(projectID, reqPath) {
		project, _ := h.Database.GetProjectByID(projectID)
		if project == nil || project.OwnerID != userID {
			http.Error(w, `{"error":"this resource is marked as persistent, only owner can delete it"}`, http.StatusForbidden)
			return
		}
	}

	if err := root.RemoveAll(relPath); err != nil {
		http.Error(w, `{"error":"failed to delete"}`, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"message": "deleted"})
	h.Database.LogActivity(userID, "delete", reqPath, reqPath)
}

func (h *FilesHandler) handleMove(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	var req struct {
		Source string `json:"source"`
		Target string `json:"target"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if req.Source == "" || req.Target == "" {
		http.Error(w, `{"error":"source and target required"}`, http.StatusBadRequest)
		return
	}

	_, srcRel, root, err := h.resolveAndOpenRoot(projectDir, req.Source)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	_, dstRel, dstRoot, err := h.resolveAndOpenRoot(projectDir, req.Target)
	if dstRoot != nil {
		dstRoot.Close()
	}
	if err != nil {
		root.Close()
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}
	defer root.Close()

	if !h.Database.CheckProjectAccess(userID, projectID, req.Source, true) || !h.Database.CheckProjectAccess(userID, projectID, req.Target, true) {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	// CR-01: never overwrite an existing destination entry. os.Rename replaces
	// files on both Unix and Windows, so refuse with 409 unless source and
	// destination resolve to the same file (case-only rename on Windows).
	if dstInfo, err := root.Stat(dstRel); err == nil {
		if srcInfo, serr := root.Stat(srcRel); serr != nil || !os.SameFile(srcInfo, dstInfo) {
			http.Error(w, `{"error":"target already exists"}`, http.StatusConflict)
			return
		}
	}

	// Create parent directory for target
	dstParentRel := filepath.Dir(dstRel)
	if dstParentRel != "." && dstParentRel != "" {
		if err := root.MkdirAll(dstParentRel, 0755); err != nil {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
	}

	// Critical write: verify destination after rename
	if err := root.Rename(srcRel, dstRel); err != nil {
		http.Error(w, `{"error":"failed to move"}`, http.StatusInternalServerError)
		return
	}

	// Verify the moved file identity
	f, err := root.OpenFile(dstRel, os.O_RDONLY, 0)
	if err == nil {
		VerifyHandleIdentity(root, f, projectDir, dstRel)
		f.Close()
	}

	json.NewEncoder(w).Encode(map[string]string{"message": "moved"})
	h.Database.LogActivity(userID, "move", req.Source, req.Target)
}

// BulkRequest represents a bulk action request
type BulkRequest struct {
	ProjectID int64    `json:"project_id"`
	Paths     []string `json:"paths"`
	Action    string   `json:"action"` // "delete", "persistent", "project_file", "edit"
	// Kind is only read by action "edit": the mark to apply to every path.
	// "persistent" (ordinary delete-protection) or "project_file" (owner
	// label). Empty keeps the ordinary mark.
	Kind string `json:"kind"`
}

// BulkResponse represents the result of a bulk action
type BulkResponse struct {
	Succeeded []string         `json:"succeeded"`
	Failed    []BulkFailure    `json:"failed"`
}

type BulkFailure struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

func (h *FilesHandler) handleBulk(w http.ResponseWriter, r *http.Request, userID int64, projectID int64, projectDir string) {
	var req BulkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	if len(req.Paths) == 0 {
		http.Error(w, `{"error":"paths required"}`, http.StatusBadRequest)
		return
	}

	// Validate action
	validActions := map[string]bool{"delete": true, "persistent": true, "project_file": true, "edit": true}
	if !validActions[req.Action] {
		http.Error(w, `{"error":"invalid action"}`, http.StatusBadRequest)
		return
	}

	// Verify project ownership for persistent/project_file/edit actions
	if req.Action == "persistent" || req.Action == "project_file" || req.Action == "edit" {
		project, err := h.Database.GetProjectByID(projectID)
		if err != nil {
			http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
			return
		}
		if project.OwnerID != userID {
			http.Error(w, `{"error":"only owner can mark as persistent or project file"}`, http.StatusForbidden)
			return
		}
	}

	// "edit" carries the kind to stamp on every path. It is validated up
	// front so one bad request is refused whole, instead of marking some
	// paths and failing the rest. An unknown value is never stored as an
	// arbitrary string; an absent kind keeps the ordinary mark so a client
	// that sends only {action,paths} behaves like the single-file endpoint.
	if req.Action == "edit" {
		if req.Kind == "" {
			req.Kind = db.PersistentKindOrdinary
		}
		if !db.ValidPersistentKind(req.Kind) {
			http.Error(w, `{"error":"tipo de persistente no valido"}`, http.StatusBadRequest)
			return
		}
	}

	resp := BulkResponse{
		Succeeded: []string{},
		Failed:    []BulkFailure{},
	}

	for _, reqPath := range req.Paths {
		// Validate each path with CheckProjectAccess(owner)
		if !h.Database.CheckProjectAccess(userID, projectID, reqPath, req.Action == "delete") {
			resp.Failed = append(resp.Failed, BulkFailure{Path: reqPath, Reason: "access denied"})
			continue
		}

		_, relPath, root, err := h.resolveAndOpenRoot(projectDir, reqPath)
		if err != nil {
			resp.Failed = append(resp.Failed, BulkFailure{Path: reqPath, Reason: "access denied"})
			continue
		}
		defer root.Close()

		switch req.Action {
		case "delete":
			// Check if path exists
			_, err = root.Stat(relPath)
			if err != nil {
				if os.IsNotExist(err) {
					resp.Failed = append(resp.Failed, BulkFailure{Path: reqPath, Reason: "not found"})
				} else {
					resp.Failed = append(resp.Failed, BulkFailure{Path: reqPath, Reason: "internal error"})
				}
				continue
			}

			// Protect persistent resources from deletion by non-owner/admin
			if h.Database.IsPersistent(projectID, reqPath) {
				project, _ := h.Database.GetProjectByID(projectID)
				if project == nil || project.OwnerID != userID {
					resp.Failed = append(resp.Failed, BulkFailure{Path: reqPath, Reason: "este recurso está marcado como persistente, solo el propietario puede eliminarlo"})
					continue
				}
			}

			// Owner delete: move to owner's trash (not hard delete).
			// The trash lives in <projectDir>/.espejosync/trash/ and is recorded
			// with the owner's user_id so only the owner can see/restore it.
			tf, err := sync.TrashFile(projectDir, relPath)
			if err != nil {
				resp.Failed = append(resp.Failed, BulkFailure{Path: reqPath, Reason: "failed to trash"})
				continue
			}
			if tf != nil {
				// Record the trash item for the owner.
				item := db.TrashItem{
					ProjectID:       projectID,
					UserID:          userID, // owner
					RemoteProjectID: 0,      // owner's trash is not tied to a remote project
					OriginalPath:    tf.OriginalPath,
					TrashPath:       filepath.Join(projectDir, filepath.FromSlash(tf.TrashPath)),
					OriginalHash:    "",
					Size:            tf.Size,
				}
				if _, err := h.Database.AddTrashItem(item); err != nil {
					slog.Warn("files/bulk: failed to record trashed file", "path", tf.OriginalPath, "error", err)
				}
			}

			h.Database.LogActivity(userID, "delete", reqPath, reqPath)
			resp.Succeeded = append(resp.Succeeded, reqPath)

		case "persistent", "project_file":
			if err := h.Database.MarkPersistentWithKind(projectID, reqPath, req.Action, true, userID); err != nil {
				resp.Failed = append(resp.Failed, BulkFailure{Path: reqPath, Reason: "failed to mark"})
				continue
			}
			h.Database.LogActivity(userID, "mark_persistent", reqPath, req.Action)
			resp.Succeeded = append(resp.Succeeded, reqPath)

		case "edit":
			// A mark must describe something that exists. Without this
			// check a bulk edit happily writes persistent rows for paths
			// that are gone (or never were), and those rows then look
			// exactly like real marks to the delete guard and to the
			// auto-sync list.
			if _, err := root.Stat(relPath); err != nil {
				if os.IsNotExist(err) {
					resp.Failed = append(resp.Failed, BulkFailure{Path: reqPath, Reason: "not found"})
				} else {
					resp.Failed = append(resp.Failed, BulkFailure{Path: reqPath, Reason: "internal error"})
				}
				continue
			}

			// Both kinds land in the same persistent_resources row set and
			// are told apart by the kind column (D-08/22-05): "persistent"
			// is the delete-protection mark, "project_file" the owner label.
			// MarkPersistentWithKind always stores auto_sync=1.
			if err := h.Database.MarkPersistentWithKind(projectID, reqPath, req.Kind, true, userID); err != nil {
				resp.Failed = append(resp.Failed, BulkFailure{Path: reqPath, Reason: "failed to mark"})
				continue
			}
			h.Database.LogActivity(userID, "mark_persistent", reqPath, req.Kind)
			resp.Succeeded = append(resp.Succeeded, reqPath)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func parseInt64(s string) int64 {
	var n int64
	fmt.Sscanf(s, "%d", &n)
	return n
}