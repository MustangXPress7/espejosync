package server

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestRoutesFrontendContract verifica que las rutas HTTP que el frontend
// llama (definidas en web/static/core/api.ts) estén registradas en
// internal/server/routes.go. Esto evita caminos rotos (404) en runtime
// cuando el frontend llama a un endpoint que el mux no expone.
//
// Las rutas esperadas se extraen de api.ts y se validan contra routes.go.
// Si se añade una ruta al frontend, debe añadirse aquí y registrarse en
// routes.go (o viceversa, removerse de ambos).
func TestRoutesFrontendContract(t *testing.T) {
	data, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatalf("no se puede leer routes.go: %v", err)
	}
	routes := string(data)

	expected := []string{
		// Projects (gate-protected)
		`/api/projects`,
		`/api/projects/members`,
		`/api/projects/known-members`,
		`/api/projects/connections`,
		`/api/projects/invites`,
		`/api/projects/pending`,
		`/api/projects/persistent`,
		`/api/projects/exclusions`,
		`/api/projects/ping-status`,
		`/api/projects/location`,
		`/api/projects/open-folder`,
		`/api/projects/lock`,
		`/api/projects/unlock`,
		`/api/projects/force-sync`,
		`/api/projects/transfer-ownership`,
		`/api/projects/snapshot`,
		`/api/projects/snapshots`,
		`/api/projects/snapshot/restore`,
		`/api/projects/snapshot/delete`,
		`/api/projects/quota`,
		// Files
		`/api/files`,
		`/api/files/`,
		// Users
		`/api/users`,
		`/api/users/create`,
		`/api/users/update`,
		`/api/users/delete`,
		`/api/users/server-admin/grant`,
		`/api/users/server-admin/revoke`,
		// Contacts
		`/api/contacts/`,
		// Trash
		`/api/trash`,
		`/api/trash/restore`,
		`/api/trash/purge`,
		// Activity
		`/api/activity`,
		// Parking
		`/api/parking`,
		`/api/parking/cancel`,
		`/api/parking/ack-fulfilled`,
		// DB integrity
		`/api/db/integrity`,
		// Join (public, token-authenticated)
		`/api/project/join`,
		`/api/project/join/accept`,
		// Remote projects
		`/api/remote-projects`,
		`/api/remote-projects/pending-changes`,
		`/api/remote-projects/incoming`,
		`/api/remote-projects/incoming/decide`,
		`/api/remote-projects/incoming/decide-all`,
		`/api/remote-projects/incoming/diff`,
		`/api/remote-projects/incoming/download`,
		`/api/remote-projects/push`,
		`/api/remote-projects/pull`,
		`/api/remote-projects/push/status`,
		`/api/remote-projects/pull/status`,
		`/api/remote-projects/revoke`,
		`/api/remote-projects/revoke-local`,
		`/api/remote-projects/own-register`,
		`/api/remote-projects/bridge-register`,
		`/api/remote-projects/lock`,
		`/api/remote-projects/force-sync`,
		`/api/remote-projects/open-folder`,
		`/api/remote-projects/preview-join`,
		`/api/remote-projects/backups`,
		`/api/remote-projects/backups/restore`,
		`/api/remote-projects/backups/download`,
		`/api/remote-projects/backups/delete`,
		// Sync (Basic Auth / read token)
		`/api/sync/push`,
		`/api/sync/pull`,
		`/api/sync/file`,
		`/api/sync/manifest`,
		`/api/sync/decide`,
		`/api/sync/force-push`,
		`/api/sync/push-to-server`,
		`/api/sync/inbox`,
		`/api/sync/exclusions`,
		`/api/sync/ping-status`,
		`/api/sync/upload/init`,
		`/api/sync/upload/chunk`,
		`/api/sync/upload/status`,
		`/api/sync/upload/complete`,
		`/api/sync/decision-matrix`,
		`/api/sync/resolve`,
		`/api/sync/pending-diff`,
		`/api/sync/open-external`,
		`/api/sync/preview`,
		// Network (gate-protected unless noted)
		`/api/network/`,
		`/api/network/firewall-status`,
		`/api/network/readiness`,
		`/api/network/status`,
		`/api/network/preferred-mode`,
		`/api/network/peers`,
		`/api/network/discovery`,
		`/api/network/share`,
		`/api/network/share-request`,
		`/api/network/share-incoming`,
		`/api/network/shares`,
		`/api/network/shares/accept`,
		`/api/network/shares/reject`,
		`/api/network/pair`,
		`/api/cert/ca`,
		`/api/network/tls/regenerate`,
		`/api/network/tls/custom`,
		// Gate
		`/gate`,
		`/api/gate`,
		`/api/gate/status`,
		`/api/gate/setup`,
		`/api/gate/validate`,
		`/api/gate/lock`,
		// User profile
		`/api/user/profile`,
		`/api/user/profile/update`,
		// Identity
		`/api/identity`,
		`/api/identity/public-key`,
		// Health / version (public)
		`/api/health`,
		`/api/version`,
		// App / server
		`/api/app/close`,
		`/api/server/data-folder`,
		`/api/server/data-folder/move`,
		`/api/server/pick-folder`,
		`/api/server/capacity`,
		`/api/server/reset`,
		// Settings
		`/api/settings/sync-toast-silenced`,
		`/api/settings/parking-ttl`,
		`/api/settings/autosync-interval`,
		`/api/settings/extension-rules`,
		`/api/settings/autostart`,
		// WebDAV
		`/webdav/`,
		// Browse
		`/api/browse`,
	}

	missing := []string{}
	for _, route := range expected {
		if !strings.Contains(routes, route) {
			missing = append(missing, route)
		}
	}

	if len(missing) > 0 {
		t.Errorf("las siguientes rutas del frontend NO están registradas en routes.go:\n  %s", strings.Join(missing, "\n  "))
	}

	// Verificar que rutas retiradas NO estén registradas (INV-18: sin superficie retirada viva)
	retired := []string{
		`/sync/review`,
		`/invites/pending`,
		`/invites/accept`,
		`/invites/reject`,
		`/users/sync`,
		`/network/transport`,
		`/gate/toggle-internet`,
		`/network/save-named-tunnel`,
		`/network/clear-named-tunnel`,
		`/network/cf-assist`,
		`/network/save-tunnel-config`,
		`/network/relay/start`,
		`/network/relay/stop`,
		`/network/relay/status`,
		`/network/validate_hostname`,
		`/network/clear_hostname`,
		`/network/apply_hostname`,
	}

	leaked := []string{}
	for _, route := range retired {
		if strings.Contains(routes, route) {
			leaked = append(leaked, route)
		}
	}

	if len(leaked) > 0 {
		t.Errorf("las siguientes rutas retiradas aún están registradas en routes.go (deben removerse):\n  %s", strings.Join(leaked, "\n  "))
	}
}

// TestRoutesNoPathParamMembers verifica que no existan rutas con path param
// para miembros (el backend usa query string project_id).
func TestRoutesNoPathParamMembers(t *testing.T) {
	data, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatalf("no se puede leer routes.go: %v", err)
	}
	routes := string(data)

	// No debe haber /api/projects/{id}/members ni similares con path param
	re := regexp.MustCompile(`/api/projects/\{[^}]+\}/members`)
	if re.MatchString(routes) {
		t.Error("routes.go registra rutas con path param para miembros; el backend espera query string project_id")
	}
}
