package server

import (
	"espejosync/internal/db"
)

// Server-mode contract (REVISIÓN 2026-10-30, tras el repro de "el servidor
// pierde el rol al reiniciar"): el setting persistido `server_mode` ES la
// única fuente de verdad del rol. Los lectores (health, network status,
// accept auto-path, client_sync, webdav) consultan la BD en cada request via
// IsServerMode; el toggle (handleSetServerMode) escribe el setting y el cambio
// es inmediato; el boot reactiva el preset por composición (bridge + tailcat,
// D-23-01 / applyServerModePreset) leyendo el setting una vez.
//
// Historial: R1 (D-23.5-2', f867774) introdujo un flag runtime solo-de-sesión
// para combatir un server_mode='1' contaminado en la BD de pruebas. Ese
// acoplamiento rompió la persistencia del rol (el servidor reiniciado dejaba
// de ser servidor y no recibía shares) y contradecía TestServerModePublic,
// model sólo-lectura reset_instance_test y 23.1-02 D-04 ("server_mode manda
// en el arranque"). La contaminación de datos de prueba se combate con el
// reset (reasigna server_mode='0'), no ignorando la persistencia.

// IsServerMode returns true when the server_mode setting is "1".
func IsServerMode(database *db.Database) bool {
	if database == nil {
		return false
	}
	v, err := database.GetSetting("server_mode")
	if err != nil {
		return false
	}
	return v == "1"
}

// IsHeadlessMode returns true when the headless_mode setting is "1" OR the
// --headless CLI flag was passed. Server mode no longer forces headless.
func IsHeadlessMode(database *db.Database, cliFlag bool) bool {
	if cliFlag {
		return true
	}
	if database == nil {
		return false
	}
	v, err := database.GetSetting("headless_mode")
	if err != nil {
		return false
	}
	return v == "1"
}
