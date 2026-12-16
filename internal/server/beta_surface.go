package server

import "net/http"

// writeBetaGone answers 410 for a retired surface. It is deliberately a JSON
// body with a hint: the UI hides these controls, but an old client or a
// bookmark must get an honest answer instead of a silent no-op.
func writeBetaGone(w http.ResponseWriter, feature, hint string) {
	writeNetworkJSON(w, http.StatusGone, map[string]interface{}{
		"error": feature + " no está disponible en la beta",
		"hint":  hint,
	})
}

// handleProjectQuotaRetired closes the project quota/mode surface for the beta.
// The handler and its tests stay for post-beta.
func handleProjectQuotaRetired(w http.ResponseWriter, r *http.Request) {
	writeBetaGone(w, "Las cuotas", "Se aparcan para después de la beta. Ver DELETE.md.")
}
