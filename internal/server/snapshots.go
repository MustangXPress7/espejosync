package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"espejosync/internal/sync"
)

// Project snapshots (FASE 5): a manual full rollback point for the canonical
// tree. Each snapshot lives under
//
//	<projectDir>/.espejosync/snapshots/<name>/
//
// as a byte-for-byte copy of every file in the project root, excluding the
// project's own metadata dirs (.espejosync, .pending). Copying whole trees is
// expensive on 35 GB media, so creation/restore are explicit owner actions;
// the goal is a reliable "undo everything" — not continuous versioning.

var snapshotNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// internalProjectDirs are the project-internal subtrees that are never project
// content: .pending is the collaborator staging area (read back by applyChange,
// pending.go, bridge.go and conflict_resolve.go), .espejosync holds snapshots,
// review staging and safety backups. They are excluded from snapshots AND from
// the explorer listing (files.go), so the name set lives here once.
var internalProjectDirs = []string{".espejosync", ".pending"}

// isInternalProjectDir reports whether a directory name is one of the
// project-internal subtrees that must stay out of the explorer.
func isInternalProjectDir(name string) bool {
	for _, dir := range internalProjectDirs {
		if name == dir {
			return true
		}
	}
	return false
}

// skippedSnapshotDirs are project-internal subtrees never part of snapshots.
// Alias of internalProjectDirs, kept under the name snapshots.go reads it by.
var skippedSnapshotDirs = internalProjectDirs

func (s *Server) snapshotsDir(projectDir string) string {
	return filepath.Join(projectDir, ".espejosync", "snapshots")
}

func (s *Server) snapshotProjectDir(projectID int64) (string, error) {
	project, err := s.database.GetProjectByID(projectID)
	if err != nil {
		return "", fmt.Errorf("project not found")
	}
	return projectDirFor(project, s.config.Storage.RootPath), nil
}

// requireProjectOwner loads the project and checks the caller is the owner.
// err written to w: returns (projectDir, true) on success.
func (s *Server) requireProjectOwner(w http.ResponseWriter, r *http.Request, projectID int64) (string, bool) {
	userID := GetUserID(r)
	project, err := s.database.GetProjectByID(projectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return "", false
	}
	if project.OwnerID != userID {
		// Operadores (admin) también pueden gestionar snapshots.
		u, err := s.database.GetUserByID(userID)
		if err != nil || u.Role != "admin" {
			http.Error(w, `{"error":"only the owner can manage snapshots"}`, http.StatusForbidden)
			return "", false
		}
	}
	return projectDirFor(project, s.config.Storage.RootPath), true
}

// snapshotCreate copies the canonical tree into a new timestamped snapshot.
// POST /api/projects/snapshot {project_id, name?}
func (s *Server) snapshotCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProjectID int64  `json:"project_id"`
		Name      string `json:"name"`
	}
	if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&req) != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	projectDir, ok := s.requireProjectOwner(w, r, req.ProjectID)
	if !ok {
		return
	}

	name := req.Name
	if name == "" {
		name = time.Now().UTC().Format("20060102-150405")
	}
	if !snapshotNameRe.MatchString(name) {
		http.Error(w, `{"error":"invalid snapshot name"}`, http.StatusBadRequest)
		return
	}
	dst := filepath.Join(s.snapshotsDir(projectDir), name)
	if _, err := os.Stat(dst); err == nil {
		http.Error(w, `{"error":"snapshot already exists"}`, http.StatusConflict)
		return
	}

	files, bytesCopied, err := copyTree(projectDir, dst, true)
	if err != nil {
		os.RemoveAll(dst)
		slog.Error("snapshot create failed", "project", req.ProjectID, "error", err)
		http.Error(w, `{"error":"failed to create snapshot"}`, http.StatusInternalServerError)
		return
	}
	slog.Info("snapshot created", "project", req.ProjectID, "name", name,
		"files", files, "bytes", bytesCopied)
	s.database.LogActivity(GetUserID(r), "snapshot", projectDir,
		fmt.Sprintf("Snapshot %s creado (%d archivos, %s)", name, files, humanIBytes(bytesCopied)))

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"name": name, "files": files, "bytes": bytesCopied,
		"message": fmt.Sprintf("snapshot %s creado", name),
	})
}

// snapshotList returns metadata about existing snapshots.
// GET /api/projects/snapshots?project_id=N
func (s *Server) snapshotList(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	projectDir, ok := s.requireProjectOwner(w, r, int64(parseInt64(r.URL.Query().Get("project_id"))))
	if !ok {
		return
	}
	entries, err := os.ReadDir(s.snapshotsDir(projectDir))
	if err != nil {
		// No snapshots yet → empty list, not an error.
		writeJSON(w, http.StatusOK, map[string]interface{}{"snapshots": []interface{}{}})
		return
	}
	type snapInfo struct {
		Name    string `json:"name"`
		Files   int    `json:"files"`
		Bytes   int64  `json:"bytes"`
		Created string `json:"created"`
	}
	out := []snapInfo{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files, size := treeStats(filepath.Join(s.snapshotsDir(projectDir), e.Name()))
		out = append(out, snapInfo{
			Name: e.Name(), Files: files, Bytes: size,
			Created: info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"snapshots": out})
}

// snapshotRestore replaces the canonical tree with the snapshot's contents.
// A safety snapshot "pre-restore-<ts>" is taken first so the operation itself
// is undoable. POST /api/projects/snapshot/restore {project_id, name}
func (s *Server) snapshotRestore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProjectID int64  `json:"project_id"`
		Name      string `json:"name"`
	}
	if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&req) != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if !snapshotNameRe.MatchString(req.Name) {
		http.Error(w, `{"error":"invalid snapshot name"}`, http.StatusBadRequest)
		return
	}
	projectDir, ok := s.requireProjectOwner(w, r, req.ProjectID)
	if !ok {
		return
	}
	src := filepath.Join(s.snapshotsDir(projectDir), req.Name)
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		http.Error(w, `{"error":"snapshot not found"}`, http.StatusNotFound)
		return
	}

	// Safety net: snapshot current state before mutating it.
	preName := "pre-restore-" + time.Now().UTC().Format("20060102-150405")
	preDir := filepath.Join(s.snapshotsDir(projectDir), preName)
	if _, _, err := copyTree(projectDir, preDir, true); err != nil {
		os.RemoveAll(preDir)
		slog.Error("pre-restore snapshot failed", "project", req.ProjectID, "error", err)
		http.Error(w, `{"error":"failed to create safety snapshot"}`, http.StatusInternalServerError)
		return
	}

	// Replace tree contents (excluding internal dirs) with snapshot contents.
	if err := replaceTree(projectDir, src); err != nil {
		slog.Error("snapshot restore failed", "project", req.ProjectID, "snapshot", req.Name, "error", err)
		http.Error(w, `{"error":"restore failed; copy de seguridad: `+preName+`"}`, http.StatusInternalServerError)
		return
	}
	s.database.DeleteProjectManifestCache(req.ProjectID)

	slog.Info("snapshot restored", "project", req.ProjectID, "snapshot", req.Name, "safety", preName)
	s.database.LogActivity(GetUserID(r), "snapshot", projectDir,
		fmt.Sprintf("Snapshot %s restaurado (copia de seguridad: %s)", req.Name, preName))
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"restored": req.Name, "safety_snapshot": preName,
		"message": "snapshot restaurado",
	})
}

// snapshotDelete removes a snapshot directory.
// POST /api/projects/snapshot/delete {project_id, name}
func (s *Server) snapshotDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProjectID int64  `json:"project_id"`
		Name      string `json:"name"`
	}
	if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&req) != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if !snapshotNameRe.MatchString(req.Name) {
		http.Error(w, `{"error":"invalid snapshot name"}`, http.StatusBadRequest)
		return
	}
	projectDir, ok := s.requireProjectOwner(w, r, req.ProjectID)
	if !ok {
		return
	}
	dst := filepath.Join(s.snapshotsDir(projectDir), req.Name)
	if err := os.RemoveAll(dst); err != nil {
		http.Error(w, `{"error":"failed to delete snapshot"}`, http.StatusInternalServerError)
		return
	}
	slog.Info("snapshot deleted", "project", req.ProjectID, "name", req.Name)
	writeJSON(w, http.StatusOK, map[string]interface{}{"message": "snapshot eliminado"})
}

// copyTree recursively copies every file under src into dst (which is
// created), skipping internal directories when skipInternal is true.
// Uses pathguard for canonical root boundaries and no-follow semantics.
// Returns file count and total bytes copied.
func copyTree(src, dst string, skipInternal bool) (int, int64, error) {
	srcRoot, err := OpenRoot(src)
	if err != nil {
		return 0, 0, fmt.Errorf("open src root: %w", err)
	}
	defer srcRoot.Close()

	// Create destination directory if it doesn't exist
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return 0, 0, fmt.Errorf("create dst dir: %w", err)
	}

	dstRoot, err := OpenRoot(dst)
	if err != nil {
		return 0, 0, fmt.Errorf("open dst root: %w", err)
	}
	defer dstRoot.Close()

	files, bytes := 0, int64(0)
	walkErr := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if skipInternal {
			head := strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
			for _, skipped := range skippedSnapshotDirs {
				if head == skipped {
					if info.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
			}
		}

		// Validate source path is within src root
		relSlash := filepath.ToSlash(rel)
		_, srcRelPath, err := ResolvePath(src, relSlash)
		if err != nil {
			return fmt.Errorf("source path escapes root: %w", err)
		}

		// Validate destination path is within dst root
		_, dstRelPath, err := ResolvePath(dst, relSlash)
		if err != nil {
			return fmt.Errorf("destination path escapes root: %w", err)
		}

		if info.IsDir() {
			return dstRoot.MkdirAll(dstRelPath, 0o755)
		}
		if !info.Mode().IsRegular() {
			return nil // symlinks, fifos, … no copiados
		}

		// Open source through src root (no-follow)
		in, err := srcRoot.OpenFile(srcRelPath, os.O_RDONLY, 0)
		if err != nil {
			return err
		}

		// Create parent directories in destination
		if err := dstRoot.MkdirAll(filepath.Dir(dstRelPath), 0o755); err != nil {
			in.Close()
			return err
		}

		// Open destination through dst root
		out, err := dstRoot.OpenFile(dstRelPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			in.Close()
			return err
		}

		// Post-open identity verification for critical write
		if !VerifyHandleIdentity(dstRoot, out, dst, dstRelPath) {
			in.Close()
			out.Close()
			return fmt.Errorf("post-open identity mismatch for %s", relSlash)
		}

		n, copyErr := copyBuffered(io.Writer(out), in)
		in.Close()
		if cerr := out.Close(); copyErr == nil {
			copyErr = cerr
		}
		if copyErr != nil {
			return copyErr
		}
		files++
		bytes += n
		return nil
	})
	return files, bytes, walkErr
}

// replaceTree makes project's tree contents equal src's: files not present in
// src are deleted, present ones overwritten; internal dirs are never touched.
// Uses pathguard for canonical root boundaries and no-follow semantics.
func replaceTree(projectDir, src string) error {
	projectRoot, err := OpenRoot(projectDir)
	if err != nil {
		return fmt.Errorf("open project root: %w", err)
	}
	defer projectRoot.Close()

	srcRoot, err := OpenRoot(src)
	if err != nil {
		return fmt.Errorf("open src root: %w", err)
	}
	defer srcRoot.Close()

	// 1. Delete project files not in the snapshot (skip internal dirs).
	deleteErr := filepath.Walk(projectDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(projectDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		head := strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
		for _, skipped := range skippedSnapshotDirs {
			if info.IsDir() && head == skipped {
				return filepath.SkipDir
			}
			if head == skipped {
				return nil
			}
		}
		want := filepath.Join(src, rel)
		if info.IsDir() {
			return nil
		}
		if _, err := os.Stat(want); os.IsNotExist(err) {
			// Validate path is within project root before deleting
			relSlash := filepath.ToSlash(rel)
			_, projectRelPath, err := ResolvePath(projectDir, relSlash)
			if err != nil {
				return fmt.Errorf("path escapes project root: %w", err)
			}
			return projectRoot.Remove(projectRelPath)
		}
		return nil
	})
	if deleteErr != nil {
		return deleteErr
	}

	// 2. Copy snapshot contents over the project tree (overwrite).
	_, _, copyErr := copyTree(src, projectDir, false)
	return copyErr
}

// treeStats counts files and total bytes under root.
func treeStats(root string) (int, int64) {
	files, bytes := 0, int64(0)
	filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			files++
			bytes += info.Size()
		}
		return nil
	})
	return files, bytes
}

// copyBuffered moves n bytes with the 8 MiB pooled buffer from internal/sync.
func copyBuffered(w io.Writer, r io.Reader) (int64, error) {
	return sync.CopyLarge(w, r)
}
