package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// handleResetInstance implements the D-03/D-04/D-05 instance reset: back up the
// DB alongside the data folder (streaming, 0600, collision-free name, verified
// before touching the DB), then run the atomic instance reset in a single
// transaction, quarantine hosted project directories to disk, and require a
// restart.
func (s *Server) handleResetInstance(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		writeJSONError(w, http.StatusForbidden, "solo el operador puede resetear la instancia")
		return
	}

	var req struct {
		Confirm string `json:"confirm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if req.Confirm != "RESET" {
		writeJSONError(w, http.StatusBadRequest, "confirmación inválida: escribe RESET")
		return
	}

	// 1. Backup DB before reset (fail if backup fails).
	// Directorio junto a los datos (no relativo al cwd del proceso).
	dataDir := s.config.Storage.RootPath
	if dataDir == "" {
		// Tests con &Server{database: d}: usar el directorio de la BD.
		dataDir = filepath.Dir(s.database.Path())
	}
	backupDir := filepath.Join(dataDir, ".espejosync", "backup")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "no se pudo crear el directorio de backup")
		return
	}

	// Nombre sin colisión: pre-reset-<ts>-<4 bytes hex>.db
	ts := time.Now().UTC().Format("20060102-150405")
	randBytes := make([]byte, 4)
	if _, err := rand.Read(randBytes); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "no se pudo generar el nombre de backup")
		return
	}
	backupName := "pre-reset-" + ts + "-" + hex.EncodeToString(randBytes) + ".db"
	backupPath := filepath.Join(backupDir, backupName)

	// Backup primario por VACUUM INTO (consistente, sin leer la BD completa en memoria).
	if err := s.database.BackupTo(backupPath); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "fallo al crear el backup")
		return
	}

	// Verificar el backup antes de borrar nada: no vacío.
	backupInfo, statErr := os.Stat(backupPath)
	if statErr != nil || backupInfo.Size() == 0 {
		writeJSONError(w, http.StatusInternalServerError, "el backup no pasó la verificación de integridad")
		return
	}

	// Copia secundaria junto al fichero de la BD (streaming, 0600, sin sobrescribir)
	// solo cuando el directorio de la BD difiere del directorio de datos.
	dbDir := filepath.Dir(s.database.Path())
	dbBackupDir := filepath.Join(dbDir, ".espejosync", "backup")
	if dbBackupDir != backupDir {
		if err := os.MkdirAll(dbBackupDir, 0755); err == nil {
			_ = copyFileStream(backupPath, filepath.Join(dbBackupDir, backupName))
		}
	}

	// 2. Antes del reset transaccional: identificar directorios de proyectos
	// alojados del operador que hay que cuarentenar (solo rutas dentro del data
	// dir, nunca rutas externas ni vacías).
	type hostedDir struct {
		id   int64
		base string
		path string
	}
	var toQuarantine []hostedDir
	if projects, lerr := s.database.ListProjects(opID); lerr == nil {
		for _, p := range projects {
			if p.OwnerID != opID || p.StoragePath == "" {
				continue
			}
			abs, err := filepath.Abs(p.StoragePath)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(dataDir, abs)
			if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
				continue // fuera del data dir o es el propio data dir
			}
			toQuarantine = append(toQuarantine, hostedDir{id: p.ID, base: filepath.Base(abs), path: abs})
		}
	}

	// 3. Reset completo en una sola transacción: remotos y sus dependientes,
	// bridge_state, proyectos alojados del operador, settings de servidor
	// (incluido log_retention_days) y server_mode=0. Un fallo intermedio revierte
	// todo el reset.
	if err := s.database.ResetInstanceData(opID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "fallo al resetear la instancia")
		return
	}

	// 4. Tras el commit del reset: mover los directorios alojados a la cuarentena.
	// Un fallo de renombrado se registra y conserva los datos; nunca se usa
	// os.RemoveAll sobre el proyecto.
	quarantined := true
	qRoot := filepath.Join(dataDir, ".reset-quarantine", ts)
	for _, qd := range toQuarantine {
		info, err := os.Stat(qd.path)
		if err != nil || !info.IsDir() {
			continue
		}
		dest := filepath.Join(qRoot, fmt.Sprintf("%d-%s", qd.id, qd.base))
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			slog.Warn("no se pudo crear carpeta de cuarentena", "destino", dest, "error", err)
			quarantined = false
			continue
		}
		if err := quarantineRename(qd.path, dest); err != nil {
			slog.Warn("no se pudo cuarentenar el directorio del proyecto", "proyecto", qd.id, "ruta", qd.path, "error", err)
			quarantined = false
			continue
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":      "reinicia la app para aplicar",
		"backup_path":  backupPath,
		"quarantined":  quarantined,
	})
}

// quarantineRename es un seam de test: permite forzar fallos de os.Rename en
// TestResetQuarantineFailureKeepsData.
var quarantineRename = os.Rename

// copyFileStream copia src en dst por streaming (buffer de 64 KiB), fsync del
// destino y permisos 0600. O_EXCL impide sobrescribir un backup previo ante
// una colisión de nombre.
func copyFileStream(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}
