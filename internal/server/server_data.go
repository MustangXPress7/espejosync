package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// handleServerDataFolder returns the current data folder and disk usage for the
// operator. Operator-only.
func (s *Server) handleServerDataFolder(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador puede consultar la carpeta de datos"}`, http.StatusForbidden)
		return
	}

	path := ""
	if v, err := s.database.GetSetting("server_data_dir"); err == nil {
		path = strings.TrimSpace(v)
	}
	if path == "" {
		path = s.config.Storage.RootPath
	}
	if path == "" {
		path = "./data"
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}

	free, total, _ := diskUsage(abs)
	writable := probeWritable(abs)
	isUNC := strings.HasPrefix(abs, `\\`)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"path":        abs,
		"free_bytes":  free,
		"total_bytes": total,
		"writable":    writable,
		"is_unc":      isUNC,
	})
}

// serverCapacityProjectsKey is the global operator-owned quota in the existing
// settings KV. Zero means unlimited. There is no per-feature settings screen
// (INV-15): the value is written through /api/server/capacity by the operator.
const serverCapacityProjectsKey = "server_capacity_projects"

// serverCapacityInfo is the capability object the existing "add to server"
// panel reads. Capacity is advisory: an exhausted quota yields a persistent
// warning and can_host=false — never an automatic 4xx rejection or a queue
// (D-17/D-18, INV-02).
type serverCapacityInfo struct {
	Configured      int    `json:"configured_projects"`
	Used            int    `json:"used_projects"`
	CanHost         bool   `json:"can_host"`
	CapacityWarning bool   `json:"capacity_warning"`
	Message         string `json:"message,omitempty"`
}

// resolveServerDataRoot applies the hub's data-root selection without needing a
// Server instance. The decision-matrix handler uses it to read the same capacity
// object in process (T-23.17.1-05): /api/server/capacity is operator-only and
// must never be called with a collaborator's session.
func resolveServerDataRoot(database *db.Database, storageRoot string) string {
	root, err := ResolveDataRoot("", database, "")
	if err != nil || strings.TrimSpace(root) == "" {
		root = ""
	}
	if (root == "" || root == "./data") && storageRoot != "" {
		root = filepath.Dir(filepath.Clean(storageRoot))
	}
	if root == "" || root == "." {
		root = "./data"
	}
	return root
}

// serverDataRoot resolves the data root the same way the rest of the hub does:
// the server_data_dir setting wins, falling back to the parent of Storage.RootPath
// (which is <data-root>/storage) and finally ./data.
func (s *Server) serverDataRoot() string {
	return resolveServerDataRoot(s.database, s.config.Storage.RootPath)
}

// stagingProjectCount counts project staging directories under the data root's
// temp staging area. Only directory names are inspected: DB and log sizes never
// enter the capacity computation (D-17).
func stagingProjectCount(dataRoot string) int {
	base := filepath.Join(dataRoot, "temp", "espejosync-staging")
	entries, err := os.ReadDir(base)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() {
			n++
		}
	}
	return n
}

// computeServerCapacityInfo is the single source of the hub capacity rule.
// Both the operator endpoint and the decision matrix call it in process, so
// can_host never depends on an HTTP call from the client (D-22/Pitfall 4).
func computeServerCapacityInfo(database *db.Database, dataRoot string) serverCapacityInfo {
	limit := 0
	if v, err := database.GetSetting(serverCapacityProjectsKey); err == nil {
		if n, e := strconv.Atoi(strings.TrimSpace(v)); e == nil && n >= 0 {
			limit = n
		}
	}
	used := 0
	if opID, err := database.GetOperatorUserID(); err == nil && opID > 0 {
		if projects, err := database.ListProjects(opID); err == nil {
			used += len(projects)
		}
	}
	used += stagingProjectCount(dataRoot)

	info := serverCapacityInfo{Configured: limit, Used: used, CanHost: true}
	if limit > 0 && used >= limit {
		info.CanHost = false
		info.CapacityWarning = true
		info.Message = "Sin capacidad: la autoridad elige destino."
	}
	return info
}

func (s *Server) getServerCapacityInfo() serverCapacityInfo {
	return computeServerCapacityInfo(s.database, s.serverDataRoot())
}

// handleServerCapacity reads/writes the global capacity setting. Operator-only:
// a collaborator cannot inspect global counts nor change the quota (T-23.15-10).
// GET always answers 200 — an exhausted quota is a warning, not a rejection.
func (s *Server) handleServerCapacity(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador"}`, http.StatusForbidden)
		return
	}

	switch r.Method {
	case "GET":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s.getServerCapacityInfo())
	case "POST":
		var req struct {
			Projects *int `json:"projects"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Projects == nil {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}
		if *req.Projects < 0 || *req.Projects > 100000 {
			http.Error(w, `{"error":"projects fuera de rango"}`, http.StatusBadRequest)
			return
		}
		if err := s.database.SetSetting(serverCapacityProjectsKey, strconv.Itoa(*req.Projects)); err != nil {
			http.Error(w, `{"error":"failed to save"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s.getServerCapacityInfo())
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// Test seams
var (
	renameDir           = os.Rename
	copyTreeFn          = copyTreeData
	removeDirContentsFn = removeDirContentsStrict
)

func rejectNestedMove(oldAbs, abs string) error {
	// Normaliza ambos lados con EvalSymlinks para que, en Windows,
	// los nombres cortos 8.3 (JOANRA~1) y los largos (JoanRamon)
	// se comparen de forma equivalente.
	oldEval, err1 := filepath.EvalSymlinks(oldAbs)
	absEval, err2 := filepath.EvalSymlinks(abs)
	if err1 != nil {
		oldEval = oldAbs
	}
	if err2 != nil {
		absEval = abs
	}
	oldClean := filepath.Clean(oldEval)
	newClean := filepath.Clean(absEval)
	if strings.EqualFold(oldClean, newClean) {
		return nil
	}
	// abs inside oldAbs?
	if strings.EqualFold(newClean, oldClean) {
		return nil
	}
	if strings.HasPrefix(strings.ToLower(newClean)+string(filepath.Separator), strings.ToLower(oldClean)+string(filepath.Separator)) {
		return fmt.Errorf("destino anidado")
	}
	// oldAbs inside abs?
	if strings.HasPrefix(strings.ToLower(oldClean)+string(filepath.Separator), strings.ToLower(newClean)+string(filepath.Separator)) {
		return fmt.Errorf("destino contiene origen")
	}
	// also try rel
	rel1, err := filepath.Rel(oldClean, newClean)
	if err == nil && rel1 != "." && !strings.HasPrefix(rel1, "..") && rel1 != ".." {
		// if it's not going up from old to get to new, it's inside
		return fmt.Errorf("destino anidado")
	}
	rel2, err := filepath.Rel(newClean, oldClean)
	if err == nil && rel2 != "." && !strings.HasPrefix(rel2, "..") && rel2 != ".." {
		return fmt.Errorf("destino contiene origen")
	}
	return nil
}

func isEmptyDir(path string) bool {
	entries, err := os.ReadDir(path)
	if err != nil {
		return false
	}
	return len(entries) == 0
}

func dirSize(path string) (int64, error) {
	var size int64
	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return nil
	})
	return size, err
}

func copyTreeData(src, dst string) error {
	return copyTreeDataDepth(src, dst, 0)
}

const maxCopyTreeDepth = 1000

func copyTreeDataDepth(src, dst string, depth int) error {
	if depth > maxCopyTreeDepth {
		return fmt.Errorf("profundidad máxima de copia excedida (%d); posible bucle de rutas anidadas", maxCopyTreeDepth)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := os.MkdirAll(d, 0755); err != nil {
				return err
			}
			if err := copyTreeDataDepth(s, d, depth+1); err != nil {
				return err
			}
		} else {
			if err := copyFileWithSync(s, d); err != nil {
				return err
			}
		}
	}
	return nil
}

func copyFileWithSync(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	buf := make([]byte, 64*1024)
	if _, err := io.CopyBuffer(out, in, buf); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	// try to preserve permissions reasonably
	if st, err := os.Stat(src); err == nil {
		_ = os.Chmod(dst, st.Mode())
	}
	return nil
}

func verifyTree(src, dst string) error {
	// compute hashes properly
	srcHashes := map[string]string{}
	if err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		h := sha256.New()
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		if _, err := io.Copy(h, f); err != nil {
			f.Close()
			return err
		}
		f.Close()
		srcHashes[filepath.ToSlash(rel)] = hex.EncodeToString(h.Sum(nil))
		return nil
	}); err != nil {
		return err
	}
	dstHashes := map[string]string{}
	if err := filepath.Walk(dst, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dst, p)
		if err != nil {
			return err
		}
		h := sha256.New()
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		if _, err := io.Copy(h, f); err != nil {
			f.Close()
			return err
		}
		f.Close()
		dstHashes[filepath.ToSlash(rel)] = hex.EncodeToString(h.Sum(nil))
		return nil
	}); err != nil {
		return err
	}
	if len(srcHashes) != len(dstHashes) {
		return fmt.Errorf("verificación fallida: número de archivos distinto")
	}
	for k, v := range srcHashes {
		if dv, ok := dstHashes[k]; !ok || dv != v {
			return fmt.Errorf("verificación fallida")
		}
	}
	return nil
}

func removeDirContentsStrict(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var firstErr error
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if err := os.RemoveAll(p); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// handleServerDataFolderMove moves the server data folder to a new location.
// Operator-only. Requires restart to apply.
func (s *Server) handleServerDataFolderMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		writeJSONError(w, http.StatusForbidden, "solo el operador puede mover la carpeta de datos")
		return
	}

	var req struct {
		NewPath          string `json:"new_path"`
		ConfirmOverwrite bool   `json:"confirm_overwrite"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if strings.TrimSpace(req.NewPath) == "" {
		writeJSONError(w, http.StatusBadRequest, "new_path required")
		return
	}

	abs, errJSON, ok := checkSavePath(req.NewPath, true)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, errJSON)
		return
	}
	// Normaliza a filepath.Abs de la entrada cruda. En Windows, checkSavePath/
	// ResolvePath devuelve el nombre largo (JoanRamon) mientras que filepath.Abs
	// y mustAbs devuelven el nombre corto 8.3 (JOANRA~1). Usar filepath.Abs de la
	// entrada cruda mantiene la consistencia con oldAbs (filepath.Abs del setting
	// actual), con mustAbs en los tests y con las rutas almacenadas en la BD.
	absAbs, err := filepath.Abs(req.NewPath)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "no se pudo resolver la ruta de destino")
		return
	}
	abs = absAbs

	// Ensure destination exists and is writable.
	if err := os.MkdirAll(abs, 0755); err != nil {
		writeJSONError(w, http.StatusBadRequest, "no se pudo crear la carpeta destino")
		return
	}
	if !probeWritable(abs) {
		writeJSONError(w, http.StatusBadRequest, "la ruta no es escribible")
		return
	}

	isUNC := strings.HasPrefix(abs, `\\`)

	// Current data dir.
	oldPath := ""
	if v, err := s.database.GetSetting("server_data_dir"); err == nil {
		oldPath = strings.TrimSpace(v)
	}
	if oldPath == "" {
		oldPath = s.config.Storage.RootPath
	}
	if oldPath == "" {
		oldPath = "./data"
	}
	oldAbs, err := filepath.Abs(oldPath)
	if err != nil {
		oldAbs = oldPath
	}

	// Si el origen no existe o está vacío (primer setup), no hay datos que mover:
	// simplemente se persiste la nueva ubicación y se pide reinicio.
	if info, statErr := os.Stat(oldAbs); statErr != nil || (info.IsDir() && isEmptyDir(oldAbs)) {
		if err := s.database.SetSetting("server_data_dir", abs); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to save setting")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message": "reinicia la app para aplicar",
		})
		return
	}

	if err := rejectNestedMove(oldAbs, abs); err != nil {
		writeJSONError(w, http.StatusBadRequest, "el destino no puede estar dentro ni contener la carpeta de datos actual")
		return
	}

	if oldAbs == abs { // Nothing to do; still persist.
		if err := s.database.SetSetting("server_data_dir", abs); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to save setting")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message": "reinicia la app para aplicar",
		})
		return
	}

	// Destination non-empty handling.
	entries, _ := os.ReadDir(abs)
	nonEmpty := len(entries) > 0
	if nonEmpty && !req.ConfirmOverwrite {
		writeJSONError(w, http.StatusConflict, "el destino no está vacío; confirma la sobrescritura")
		return
	}

	var backupDest string
	if nonEmpty && req.ConfirmOverwrite {
		backupDest = abs + ".bak-" + time.Now().UTC().Format("20060102-150405.000000000")
		if err := renameDir(abs, backupDest); err != nil {
			writeJSONError(w, http.StatusConflict, "el destino está en uso; ciérralo y vuelve a intentarlo")
			return
		}
		// do NOT remove - keep backup as required
	} else if !nonEmpty {
		_ = os.Remove(abs)
	}

	// Preflight space if copying across volumes possible - try rename first
	if err := renameDir(oldAbs, abs); err != nil {
		// Fallback to copy
		// check space
		if sz, err := dirSize(oldAbs); err == nil {
			if free, _, derr := diskUsage(abs); derr == nil && free > 0 {
				if free < uint64(float64(sz)*1.1) {
					if backupDest != "" {
						_ = os.RemoveAll(abs)
						_ = renameDir(backupDest, abs)
					}
					writeJSONError(w, http.StatusInsufficientStorage, "no hay espacio suficiente en el destino para mover la carpeta de datos")
					return
				}
			}
		}
		if mkErr := os.MkdirAll(abs, 0755); mkErr != nil {
			if backupDest != "" {
				_ = os.RemoveAll(abs)
				_ = renameDir(backupDest, abs)
			}
			writeJSONError(w, http.StatusBadRequest, "no se pudo crear la carpeta destino")
			return
		}
		if err := copyTreeFn(oldAbs, abs); err != nil {
			if backupDest != "" {
				_ = os.RemoveAll(abs)
				_ = renameDir(backupDest, abs)
			}
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("fallo al mover datos: %s", err.Error()))
			return
		}
		if err := verifyTree(oldAbs, abs); err != nil {
			if backupDest != "" {
				_ = os.RemoveAll(abs)
				_ = renameDir(backupDest, abs)
			} else {
				_ = removeDirContentsFn(abs)
			}
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := removeDirContentsFn(oldAbs); err != nil {
			// locked source: data copied but origin locked; persist new location anyway
			slog.Warn("data-folder move: origin locked", "old", oldAbs, "new", abs, "error", err)
			if _, uerr := s.database.UpdateProjectStoragePaths(opID, oldAbs, abs); uerr != nil {
				slog.Warn("data-folder move: storage_path update failed", "error", uerr)
			}
			if serr := s.database.SetSetting("server_data_dir", abs); serr != nil {
				writeJSONError(w, http.StatusInternalServerError, "failed to save setting")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"message":  "reinicia la app para aplicar (la carpeta origen no pudo vaciarse; limpiar manualmente)",
				"warnings": []string{"El origen quedo bloqueado: cierra la app y borra la carpeta antigua manualmente."},
			})
			return
		}
	} else {
		// rename succeeded
	}

	// Update storage_path for hosted projects owned by operator.
	if _, err := s.database.UpdateProjectStoragePaths(opID, oldAbs, abs); err != nil {
		// try to be safe? but plan says update paths; just continue
	}

	// Persist new data dir.
	if err := s.database.SetSetting("server_data_dir", abs); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to save setting")
		return
	}

	warnings := []string{}
	if isUNC {
		warnings = append(warnings, "ruta de red detectada (UNC)")
	}
	free, _, _ := diskUsage(abs)
	const threshold = 1 * 1024 * 1024 * 1024 // 1 GB
	if free > 0 && free < threshold {
		warnings = append(warnings, "espacio libre bajo")
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    "reinicia la app para aplicar",
		"warnings":   warnings,
		"free_bytes": free,
	})
}

// handleServerPickFolder opens the native OS folder picker and returns the
// selected path. Operator-only. Returns 204 when the user cancels, 501 when no
// native picker is available (frontend falls back to the web picker).
func (s *Server) handleServerPickFolder(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador puede seleccionar carpeta"}`, http.StatusForbidden)
		return
	}

	path, err := pickFolderNative()
	if err != nil {
		http.Error(w, `{"error":"selector nativo no disponible"}`, http.StatusNotImplemented)
		return
	}
	path = strings.TrimSpace(path)
	if path == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"path": path})
}

// pickFolderNative shells out to the OS-native folder dialog.
func pickFolderNative() (string, error) {
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("powershell", "-NoProfile", "-STA", "-WindowStyle", "Normal", "-Command",
			`Add-Type -AssemblyName System.Windows.Forms; $f=New-Object System.Windows.Forms.FolderBrowserDialog; $f.Description='Selecciona la carpeta de datos'; if($f.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK){ $f.SelectedPath } else { '' }`)
		out, err := cmd.Output()
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(out)), nil
	case "darwin":
		cmd := exec.Command("osascript", "-e", `POSIX path of (choose folder)`)
		out, err := cmd.Output()
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(out)), nil
	default:
		for _, bin := range []string{"zenity", "kdialog"} {
			if _, err := exec.LookPath(bin); err == nil {
				var cmd *exec.Cmd
				if bin == "zenity" {
					cmd = exec.Command("zenity", "--file-selection", "--directory")
				} else {
					cmd = exec.Command("kdialog", "--getexistingdirectory")
				}
				out, err := cmd.Output()
				if err != nil {
					return "", err
				}
				return strings.TrimSpace(string(out)), nil
			}
		}
		return "", fmt.Errorf("no native picker available")
	}
}

// safeExternalOpenPath validates a DB-derived project-relative path against a
// trusted root before any external app is launched. The returned absolute path
// is canonicalised by pathguard; it is never taken from client input. The
// post-open identity check (T-23.19-10) closes the symlink-swap window between
// resolution and exec.Command (T-23.19-11).
func safeExternalOpenPath(root, rel string) (string, error) {
	if !safeRelPath(rel) {
		return "", fmt.Errorf("unsafe relative path %q", rel)
	}
	abs, _, err := ResolvePath(root, rel)
	if err != nil {
		return "", err
	}
	osRoot, err := OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer osRoot.Close()
	f, err := osRoot.Open(filepath.FromSlash(rel))
	if err != nil {
		return "", err
	}
	defer f.Close()
	if !VerifyHandleIdentity(osRoot, f, root, filepath.FromSlash(rel)) {
		return "", fmt.Errorf("opened file identity mismatch for %q", rel)
	}
	return abs, nil
}

// externalOpenCommand builds the OS-default-app launcher for a validated target.
// Only the already-canonical path is passed as an argument; no request data is
// ever interpolated into a command string.
func externalOpenCommand(target string) (*exec.Cmd, error) {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("cmd", "/c", "start", "", target), nil
	case "darwin":
		return exec.Command("open", target), nil
	case "linux":
		return exec.Command("xdg-open", target), nil
	default:
		return nil, fmt.Errorf("unsupported platform %s", runtime.GOOS)
	}
}

// startExternalCommand is the single launch seam; tests replace it to capture
// arguments instead of spawning a real GUI application.
var startExternalCommand = func(cmd *exec.Cmd) error { return cmd.Start() }

// reviewTarget is a pathguard-validated file under review. abs is the canonical
// path handed to the OS launcher; root/rel let the preview re-open the same
// bytes through os.Root with a post-open identity check (T-23.19-10/11).
type reviewTarget struct {
	root string
	rel  string
	abs  string
}

// stagedReviewTarget returns the staged (incoming) bytes for a pending change,
// or false when nothing is staged. Resolution reuses stagedFile, the same
// pathguard-checked locator apply/diff use, so a change is opened from the
// PARKED artifact, never from the canonical unmodified tree: keyed staging
// (24.3-05 staged_key -> by-key/<key>), case-safe sidecar pointers, legacy
// user+rel layout and the backward-compat .pending root are all honoured, in
// stagingRoots order. A change whose staged path escapes its root is rejected
// by safeExternalOpenPath (fail closed). A staged path that no longer names a
// regular file yields false; a NEW file (nothing canonical yet) still resolves
// because its bytes live in staging.
func (s *Server) stagedReviewTarget(change *db.PendingChange, projectDir string) (reviewTarget, bool) {
	staged, err := stagedFile(change.ProjectID, projectDir, s.sync.StorageRoot, s.sync.TempDir, change.UserID, change.TargetPath, change.StagedKey)
	if err != nil {
		return reviewTarget{}, false
	}
	info, err := os.Stat(staged)
	if err != nil || info.IsDir() {
		return reviewTarget{}, false
	}
	// Re-anchor under a known trusted root and re-validate with pathguard; the
	// absolute path from stagedFile is never returned to the browser (INV-16).
	roots := stagingRoots(change.ProjectID, projectDir, s.sync.StorageRoot, s.sync.TempDir)
	if projectDir != "" {
		roots = append(roots, filepath.Join(projectDir, ".pending"))
	}
	for _, root := range roots {
		rel, err := filepath.Rel(root, staged)
		if err != nil {
			continue
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		slashRel := filepath.ToSlash(rel)
		if abs, err := safeExternalOpenPath(root, slashRel); err == nil {
			return reviewTarget{root: root, rel: slashRel, abs: abs}, true
		}
	}
	return reviewTarget{}, false
}

// stagedExternalTarget keeps the open-external seam unchanged: it only needs
// the canonical absolute path and must never return it to the browser.
func (s *Server) stagedExternalTarget(change *db.PendingChange, projectDir string) string {
	target, _ := s.stagedReviewTarget(change, projectDir)
	return target.abs
}

// handleOpenChangeExternal opens a pending change's file with the OS default
// application so the authority can inspect content the app cannot honestly
// render (binaries such as .prproj, and large video — D-05/D-06). It is an
// owner-only gate route: change_id is the only client input, resolved through
// the DB and pathguard before the launcher ever sees a path. The absolute path
// is never returned to the browser (INV-16).
func (s *Server) handleOpenChangeExternal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("change_id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, `{"error":"invalid change_id"}`, http.StatusBadRequest)
		return
	}
	// 24.3 bug 4: the id spaces are disjunct — pending_changes (authority
	// queue) and incoming_changes (collaborator parking) are separate rows
	// under `parking`. Route by the `source` marker exactly like the decision
	// actions; an incoming id sent without source would resolve against the
	// wrong table or 404. Default stays "pending" for existing callers.
	if r.URL.Query().Get("source") == "incoming" {
		s.openIncomingChangeExternal(w, r, id)
		return
	}
	change, err := s.database.GetPendingChange(id)
	if err != nil {
		http.Error(w, `{"error":"change not found"}`, http.StatusNotFound)
		return
	}
	if !safeRelPath(change.TargetPath) {
		http.Error(w, `{"error":"invalid change path"}`, http.StatusBadRequest)
		return
	}
	project, err := s.database.GetProjectByID(change.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	// 23.19-10 (Task 3): inspection is a read, not a decision. Any member with
	// read access to the project may open the file; the old owner-only check
	// hid "Abrir" from collaborators even though the pathguard and the DB
	// already enforce the real boundary.
	if !s.database.CheckProjectAccess(GetUserID(r), change.ProjectID, change.TargetPath, false) {
		// Allow collaborators who joined via invite token and access the
		// project through this custodian's remote_projects row (hosted
		// project), even without a local project_members row (INV-10/16).
		hosted, err := s.database.HasActiveRemoteProject(change.ProjectID)
		if err != nil || !hosted {
			http.Error(w, `{"error":"sin acceso de lectura a este proyecto"}`, http.StatusForbidden)
			return
		}
	}

	projectDir := projectDirFor(project, s.sync.StorageRoot)
	target := s.stagedExternalTarget(change, projectDir)
	if target == "" {
		// No staged bytes (e.g. a delete): the owner's local file is the only
		// honest subject left, validated against the project root all the same.
		if abs, err := safeExternalOpenPath(projectDir, change.TargetPath); err == nil {
			target = abs
		}
	}
	if target == "" {
		http.Error(w, `{"error":"archivo no disponible para abrir"}`, http.StatusNotFound)
		return
	}

	launchExternalTarget(w, target)
}

// launchExternalTarget hands an already pathguard-validated absolute target to
// the OS default app. The absolute path is never returned to the browser
// (INV-16); only a plain acknowledgement is.
func launchExternalTarget(w http.ResponseWriter, target string) {
	cmd, err := externalOpenCommand(target)
	if err != nil {
		http.Error(w, `{"error":"plataforma no soportada"}`, http.StatusNotImplemented)
		return
	}
	if err := startExternalCommand(cmd); err != nil {
		http.Error(w, `{"error":"no se pudo abrir la aplicación del sistema"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":      true,
		"message": "archivo abierto con la aplicación del sistema",
	})
}

// openIncomingChangeExternal opens a collaborator incoming (parked) change's
// PARKED artifact, not the unmodified canonical file (24.3 bug 4). The bytes a
// pull downloaded live in <localPath>/.espejosync/inbox/<path>; opening that
// artifact lets the collaborator compare before deciding apply/save_copy. A
// new incoming file has no canonical counterpart and must not 404 because it
// is "not yet included"; a delete incoming has no parked bytes and falls back
// to the canonical local file. Same read-not-decision posture as the pending
// leg: no state is mutated, no absolute path leaks, pathguard confines the
// target to the inbox or the project root.
func (s *Server) openIncomingChangeExternal(w http.ResponseWriter, r *http.Request, id int64) {
	change, err := s.database.GetIncomingChange(id)
	if err != nil {
		http.Error(w, `{"error":"change not found"}`, http.StatusNotFound)
		return
	}
	if !safeRelPath(change.Path) {
		http.Error(w, `{"error":"invalid change path"}`, http.StatusBadRequest)
		return
	}
	rp, err := s.database.GetRemoteProjectByID(change.RemoteProjectID)
	if err != nil {
		http.Error(w, `{"error":"remote project not found"}`, http.StatusNotFound)
		return
	}
	if rp.RevokedAt != nil {
		http.Error(w, `{"error":"sin acceso de lectura a este proyecto"}`, http.StatusForbidden)
		return
	}
	// Inspection is a read, not a decision (INV-01/04/12): any read access to
	// the share may open it. The incoming row lives on THIS node's parking; the
	// active remote share is the entitlement (INV-10/16).
	if !s.database.CheckProjectAccess(GetUserID(r), rp.ProjectID, change.Path, false) {
		hosted, err := s.database.HasActiveRemoteProject(rp.ProjectID)
		if err != nil || !hosted {
			http.Error(w, `{"error":"sin acceso de lectura a este proyecto"}`, http.StatusForbidden)
			return
		}
	}
	if rp.LocalPath == "" {
		http.Error(w, `{"error":"no local folder configured for this project"}`, http.StatusBadRequest)
		return
	}

	projectDir := rp.LocalPath
	rel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(change.Path)))
	target := ""
	// Parked artifact first: the inbox copy is what apply would consume.
	inboxRoot := filepath.Join(projectDir, ".espejosync", "inbox")
	if abs, err := safeExternalOpenPath(inboxRoot, rel); err == nil {
		target = abs
	}
	if target == "" {
		// No parked bytes (e.g. a delete incoming): fall back to the canonical
		// local file, validated against the project root all the same.
		canonRel := rel
		if change.TargetPath != "" && safeRelPath(change.TargetPath) {
			canonRel = filepath.ToSlash(filepath.Clean(filepath.FromSlash(change.TargetPath)))
		}
		if abs, err := safeExternalOpenPath(projectDir, canonRel); err == nil {
			target = abs
		}
	}
	if target == "" {
		http.Error(w, `{"error":"archivo no disponible para abrir"}`, http.StatusNotFound)
		return
	}

	launchExternalTarget(w, target)
}

// previewMIMETypes is the explicit renderable-type whitelist for the in-app
// preview (23.19-07). A whitelist instead of mime.TypeByExtension keeps the
// verdict deterministic across OS MIME databases and guarantees the browser
// can render the bytes honestly: text in <pre>, images in <img>, PDF in
// <iframe>. HTML/CSS/JS are deliberately served as text/plain — a preview must
// never execute the staged file's scripts. Everything else (video, audio,
// archives, .prproj) is 415 so the client falls back to "Abrir" (D-05/D-06).
var previewMIMETypes = map[string]string{
	".txt":  "text/plain; charset=utf-8",
	".md":   "text/plain; charset=utf-8",
	".log":  "text/plain; charset=utf-8",
	".csv":  "text/plain; charset=utf-8",
	".json": "text/plain; charset=utf-8",
	".xml":  "text/plain; charset=utf-8",
	".yaml": "text/plain; charset=utf-8",
	".yml":  "text/plain; charset=utf-8",
	".toml": "text/plain; charset=utf-8",
	".ini":  "text/plain; charset=utf-8",
	".conf": "text/plain; charset=utf-8",
	".html": "text/plain; charset=utf-8",
	".htm":  "text/plain; charset=utf-8",
	".css":  "text/plain; charset=utf-8",
	".js":   "text/plain; charset=utf-8",
	".ts":   "text/plain; charset=utf-8",
	".go":   "text/plain; charset=utf-8",
	".py":   "text/plain; charset=utf-8",
	".sh":   "text/plain; charset=utf-8",
	".sql":  "text/plain; charset=utf-8",
	".svg":  "text/plain; charset=utf-8",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".bmp":  "image/bmp",
	".ico":  "image/x-icon",
	".avif": "image/avif",
	".pdf":  "application/pdf",
}

// maxPreviewBytes bounds an in-app preview. Larger files keep the honest
// external-open backstop instead of loading tens of GB into memory.
const maxPreviewBytes = 32 << 20

// handlePreviewChange serves the canonical bytes of a pending change's file
// for in-app inspection before deciding. It is the read-only sibling of
// handleOpenChangeExternal and applies the identical ownership + pathguard
// chain: the gate cookie supplies the user, only the project owner may read,
// change_id is resolved through the DB, and the file is re-opened through
// os.Root with VerifyHandleIdentity so a symlink swap between resolution and
// read cannot leak a foreign file. The absolute path is never returned (INV-16),
// and nothing about the change's state is mutated (INV-04/12).
func (s *Server) handlePreviewChange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("change_id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, `{"error":"invalid change_id"}`, http.StatusBadRequest)
		return
	}
	change, err := s.database.GetPendingChange(id)
	if err != nil {
		http.Error(w, `{"error":"change not found"}`, http.StatusNotFound)
		return
	}
	if !safeRelPath(change.TargetPath) {
		http.Error(w, `{"error":"invalid change path"}`, http.StatusBadRequest)
		return
	}
	project, err := s.database.GetProjectByID(change.ProjectID)
	if err != nil {
		http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
		return
	}
	if project.OwnerID != GetUserID(r) {
		http.Error(w, `{"error":"solo la autoridad puede previsualizar el cambio"}`, http.StatusForbidden)
		return
	}

	contentType, renderable := previewMIMETypes[strings.ToLower(filepath.Ext(change.TargetPath))]
	if !renderable {
		http.Error(w, `{"error":"Este tipo de archivo no se puede previsualizar aquí; ábrelo con la aplicación del sistema"}`, http.StatusUnsupportedMediaType)
		return
	}

	projectDir := projectDirFor(project, s.sync.StorageRoot)
	target, ok := s.stagedReviewTarget(change, projectDir)
	if !ok {
		// No staged bytes (e.g. a delete): the owner's local file is the only
		// honest subject left, validated against the project root all the same.
		rel := filepath.ToSlash(filepath.Clean(filepath.FromSlash(change.TargetPath)))
		if abs, err := safeExternalOpenPath(projectDir, rel); err == nil {
			target = reviewTarget{root: projectDir, rel: rel, abs: abs}
		}
	}
	if target.abs == "" {
		http.Error(w, `{"error":"archivo no disponible para previsualizar"}`, http.StatusNotFound)
		return
	}

	root, err := OpenRoot(target.root)
	if err != nil {
		http.Error(w, `{"error":"no se pudo acceder a la raíz del proyecto"}`, http.StatusInternalServerError)
		return
	}
	defer root.Close()
	f, err := root.Open(filepath.FromSlash(target.rel))
	if err != nil {
		http.Error(w, `{"error":"archivo no disponible para previsualizar"}`, http.StatusNotFound)
		return
	}
	defer f.Close()
	if !VerifyHandleIdentity(root, f, target.root, filepath.FromSlash(target.rel)) {
		http.Error(w, `{"error":"el archivo cambió durante la lectura"}`, http.StatusBadRequest)
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(maxPreviewBytes)+1))
	if err != nil {
		http.Error(w, `{"error":"no se pudo leer el archivo"}`, http.StatusInternalServerError)
		return
	}
	if len(data) > maxPreviewBytes {
		http.Error(w, `{"error":"el archivo es demasiado grande para previsualizar; ábrelo con la aplicación del sistema"}`, http.StatusRequestEntityTooLarge)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// 23.19-10 (owner): node-wide per-extension policy configured from the Nodo
// settings menu. Stored as JSON in the existing settings table. The former
// filter_scope setting is retired: rules are global and a project overrides
// them file by file, so there is no scope to choose.
const extensionRulesSettingKey = "extension_rules"

// handleExtensionRulesSettingsEndpoint reads/writes the application-wide
// per-extension rules {".prproj":"persistent",".tmp":"exclude"}. Operator-only,
// validated with the same helpers used by project_extension_rules, and answered
// only after the durable write (INV-12).
func (s *Server) handleExtensionRulesSettingsEndpoint(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador"}`, http.StatusForbidden)
		return
	}

	switch r.Method {
	case http.MethodGet:
		rules, err := loadExtensionRulesSettings(s.database)
		if err != nil {
			http.Error(w, `{"error":"no se pudieron cargar las reglas"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"rules": rules})
	case http.MethodPost:
		var req struct {
			Rules map[string]string `json:"rules"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"peticion invalida"}`, http.StatusBadRequest)
			return
		}
		clean := make(map[string]string, len(req.Rules))
		for ext, rule := range req.Rules {
			normalized, err := db.NormalizeExtensionRuleExt(ext)
			if err != nil || !db.ValidExtensionRule(rule) {
				http.Error(w, `{"error":"extension o regla no valida"}`, http.StatusBadRequest)
				return
			}
			clean[normalized] = rule
		}
		encoded, err := json.Marshal(clean)
		if err != nil {
			http.Error(w, `{"error":"no se pudieron serializar las reglas"}`, http.StatusInternalServerError)
			return
		}
		if err := s.database.SetSetting(extensionRulesSettingKey, string(encoded)); err != nil {
			http.Error(w, `{"error":"no se pudieron guardar las reglas"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"rules": clean})
	default:
		http.Error(w, `{"error":"metodo no permitido"}`, http.StatusMethodNotAllowed)
	}
}

// handleExtensionRulesScanEndpoint escanea todos los proyectos del nodo y
// devuelve las extensiones encontradas con su conteo y los proyectos donde
// aparecen. Solo operador. Recicla ScanProjectExtensions (infraestructura ya
// existente de la version por proyecto retirada en 24.21) y ListAllProjects.
func (s *Server) handleExtensionRulesScanEndpoint(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"metodo no permitido"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador"}`, http.StatusForbidden)
		return
	}

	projects, err := s.database.ListAllProjects()
	if err != nil {
		http.Error(w, `{"error":"no se pudieron listar los proyectos"}`, http.StatusInternalServerError)
		return
	}

	type scanResult struct {
		Ext      string   `json:"ext"`
		Count    int      `json:"count"`
		Projects []string `json:"projects"`
	}
	agg := map[string]*scanResult{}

	for _, p := range projects {
		if p.StoragePath == "" {
			continue
		}
		counts, err := sync.ScanProjectExtensions(p.StoragePath)
		if err != nil {
			// Árbol no disponible: se salta ese proyecto, no falla todo el escaneo.
			continue
		}
		for ext, cnt := range counts {
			ext = strings.ToLower(ext)
			if ext == "" {
				continue
			}
			if agg[ext] == nil {
				agg[ext] = &scanResult{Ext: ext}
			}
			agg[ext].Count += cnt
			agg[ext].Projects = append(agg[ext].Projects, p.Name)
		}
	}

	out := make([]scanResult, 0, len(agg))
	for _, r := range agg {
		sort.Strings(r.Projects)
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ext < out[j].Ext })

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"extensions": out})
}

// handleSyncToastSilenced reads/writes the sync_toast_silenced setting.
// Operator-only. GET returns current value; POST sets it.
func (s *Server) handleSyncToastSilenced(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador"}`, http.StatusForbidden)
		return
	}

	switch r.Method {
	case "GET":
		v, _ := s.database.GetSetting("sync_toast_silenced")
		silenced := v == "1"
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"silenced": silenced,
			"value":    v,
		})
	case "POST":
		var req struct {
			Silenced *bool  `json:"silenced"`
			Value    string `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}
		val := "0"
		if req.Silenced != nil && *req.Silenced {
			val = "1"
		} else if req.Value != "" {
			if req.Value == "1" || strings.EqualFold(req.Value, "true") {
				val = "1"
			}
		}
		if err := s.database.SetSetting("sync_toast_silenced", val); err != nil {
			http.Error(w, `{"error":"failed to save"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message":  "ok",
			"silenced": val == "1",
		})
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// handleAutoSyncIntervalEndpoint lee/escribe el intervalo de auto-sync del
// servidor (segundos). Solo operador. GET devuelve el valor actual; POST lo
// persiste en settings y lo aplica en caliente a AutoSyncInterval.
func (s *Server) handleAutoSyncIntervalEndpoint(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador"}`, http.StatusForbidden)
		return
	}

	switch r.Method {
	case http.MethodGet:
		v, _ := s.database.GetSetting("autosync_interval_seconds")
		seconds := int(AutoSyncIntervalDefault / time.Second)
		if v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				seconds = n
			}
		}
		resp := map[string]interface{}{
			"autosync_interval_seconds": seconds,
		}
		if s.syncClient != nil {
			lastSweepAt, configured := s.syncClient.SweepSnapshot()
			if !lastSweepAt.IsZero() {
				ago := int(time.Since(lastSweepAt).Seconds())
				if ago < 0 {
					ago = 0
				}
				intervalSec := int(configured / time.Second)
				if intervalSec <= 0 {
					intervalSec = seconds
				}
				next := intervalSec - ago
				if next < 0 {
					next = 0
				}
				resp["last_sweep_ago_seconds"] = ago
				resp["next_sweep_in_seconds"] = next
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	case http.MethodPost:
		var req struct {
			Seconds int `json:"seconds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}
		if req.Seconds < 1 || req.Seconds > 3600 {
			http.Error(w, `{"error":"seconds must be between 1 and 3600"}`, http.StatusBadRequest)
			return
		}
		if err := s.database.SetSetting("autosync_interval_seconds", strconv.Itoa(req.Seconds)); err != nil {
			http.Error(w, `{"error":"failed to save"}`, http.StatusInternalServerError)
			return
		}
		// Aplicar en caliente al bucle de auto-sync
		AutoSyncInterval = time.Duration(req.Seconds) * time.Second
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"autosync_interval_seconds": req.Seconds,
		})
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}
func probeWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

// copyDirContents recursively copies all entries from src to dst.
func copyDirContents(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := os.MkdirAll(d, 0755); err != nil {
				return err
			}
			if err := copyDirContents(s, d); err != nil {
				return err
			}
		} else {
			data, err := os.ReadFile(s)
			if err != nil {
				return err
			}
			if err := os.WriteFile(d, data, 0644); err != nil {
				return err
			}
		}
	}
	return nil
}

// removeDirContents removes all entries inside dir but keeps dir itself.
func removeDirContents(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

// handleLanguageSetting reads/writes the UI language setting (es|en).
// Operator-only. GET returns current value; POST sets it.
func (s *Server) handleLanguageSetting(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador"}`, http.StatusForbidden)
		return
	}

	switch r.Method {
	case http.MethodGet:
		v, _ := s.database.GetSetting("ui_language")
		lang := normalizeUILanguage(v)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"language": lang,
		})
	case http.MethodPost:
		var req struct {
			Language string `json:"language"`
			Value    string `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}
		raw := strings.TrimSpace(req.Language)
		if raw == "" {
			raw = strings.TrimSpace(req.Value)
		}
		lang, ok := parseUILanguage(raw)
		if !ok {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}
		if err := s.database.SetSetting("ui_language", lang); err != nil {
			http.Error(w, `{"error":"failed to save"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"language": lang,
		})
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func normalizeUILanguage(v string) string {
	lang, ok := parseUILanguage(v)
	if ok {
		return lang
	}
	return "es"
}

func parseUILanguage(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "es":
		return "es", true
	case "en":
		return "en", true
	default:
		return "", false
	}
}
