package server

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
)

// autostartCommand builds the platform-neutral autostart invocation: the
// executable followed by --minimized, with no quoting, redirection or shell
// metacharacters. Platform adapters (e.g. autostart_windows.go) are responsible
// for adding any OS-specific quoting before persisting it.
func autostartCommand(exe string) string {
	return exe + " --minimized"
}

// autostartCommandIsDeadMount reports whether a persisted autostart command
// points at an ephemeral AppImage mount (`/tmp/.mount…/…`) written by a
// pre-24.16 autostart unit. Such a path dies when the AppImage exits and
// can never fire again after logout/login, so the platform readers report
// autostart as disabled (with the stored command surfaced for diagnostics)
// instead of the historical false "enabled" (INV-12; WR-04, 24.16 review).
// Toggling autostart off/on rewrites the unit from autostartExecutable and
// heals it.
func autostartCommandIsDeadMount(command string) bool {
	return strings.Contains(command, "/.mount")
}

// autostartExecutable is the single seam for resolving the running binary's
// path. Tests override it to keep the written unit/plist under a temporary
// directory.
//
// Under an AppImage, os.Executable() is the ephemeral FUSE mount
// (/tmp/.mount…) which dies when the app closes: an autostart unit written
// with it would point at a dead path after logout/login (24.16-04). The
// $APPIMAGE env var names the real .AppImage file the runtime mounted, so it
// wins whenever present; otherwise behavior is os.Executable() as before
// (flat tar.gz, Windows beside-exe). This seam is the only home for that
// detection — linux systemd unit and darwin LaunchAgent both consume it.
var autostartExecutable = func() (string, error) {
	if appImage := os.Getenv("APPIMAGE"); appImage != "" {
		return appImage, nil
	}
	return os.Executable()
}

// Registry operations sit behind variables so tests can substitute an isolated
// stand-in and never mutate the host HKCU hive. The production defaults are the
// real platform implementations; AutostartEnabled (used by the tray) always
// delegates to the real reader below.
var (
	autostartRead    = autostartEnabled
	autostartEnable  = func() error { return autostartSet(true) }
	autostartDisable = autostartDelete
)

// AutostartEnabled is the in-process accessor for the tray indicator. It reads
// the same HKCU Run value as GET /api/settings/autostart without an HTTP call,
// a port, a cookie or a third authentication scheme.
func AutostartEnabled() (bool, string) {
	return autostartEnabled()
}

// handleAutostart is the authenticated facade over the HKCU Run persistence.
// Authentication comes from gateMW; this handler only adds the operator check.
func (s *Server) handleAutostart(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador"}`, http.StatusForbidden)
		return
	}
	if !autostartSupported() {
		http.Error(w, `{"error":"El arranque automático no está disponible en esta plataforma"}`, http.StatusNotImplemented)
		return
	}

	switch r.Method {
	case "GET":
		enabled, command := autostartRead()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"enabled": enabled,
			"command": command,
		})
	case "POST":
		var req struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
			http.Error(w, `{"error":"solicitud no válida"}`, http.StatusBadRequest)
			return
		}
		var actionErr error
		if *req.Enabled {
			actionErr = autostartEnable()
		} else {
			actionErr = autostartDisable()
		}
		if actionErr != nil {
			http.Error(w, `{"error":"No se pudo cambiar el arranque automático"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"message": "Arranque automático actualizado",
		})
	default:
		http.Error(w, `{"error":"metodo no permitido"}`, http.StatusMethodNotAllowed)
	}
}
