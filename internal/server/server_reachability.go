package server

import (
	"net/http"
	"strings"
	"time"
)

// ownerReachabilityWarning is the warn-only message surfaced when the owner
// cannot be reached (D-15). It is never fatal: the collaborator is still
// registered and the check is retried in the background.
const ownerReachabilityWarning = "No se pudo verificar la conexion con el propietario. Se reintentara en segundo plano."

// CheckOwnerReachable performs a short-timeout HTTP GET against ownerURL.
// It is warn-only: a failure returns (false, warning) and never blocks the
// caller. An empty URL is treated as "nothing to check" (true, "") so callers
// without a reachable address do not gain a spurious warning.
func CheckOwnerReachable(ownerURL string) (bool, string) {
	ownerURL = strings.TrimSpace(ownerURL)
	if ownerURL == "" {
		return true, ""
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(ownerURL)
	if err != nil {
		return false, ownerReachabilityWarning
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return false, ownerReachabilityWarning
	}
	return true, ""
}
