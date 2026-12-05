package server

import (
	"crypto/tls"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Grupo tls de NetworkHandler: TLS (Configure/SetTLSActive, GetCertFiles, CA, regenerate/toggle/custom), extraido de network.go
// byte-identico (fase 22.9 plan 02, Q25-01). El struct NetworkHandler
// con tunnelEpoch y hooks de test, el dispatch ServeHTTP y routes.go
// quedan intactos: aqui solo viven movidos tal cual:
//   - ConfigureTLS
//   - SetTLSActive
//   - GetCertFiles
//   - handleCertCA
//   - handleTLSRegenerate
//   - handleTLSToggle
//   - handleTLSCustom

// ConfigureTLS stores the TLS certificate paths and whether TLS is enabled.
// Called once from Server.New with the resolved config paths.
func (h *NetworkHandler) ConfigureTLS(certPath, keyPath string, enabled bool) {
	h.tlsCertPath = certPath
	h.tlsKeyPath = keyPath
	h.tlsEnabled = enabled
}

// SetTLSActive reflects that the HTTP listener is actually serving TLS,
// updating the status badge and switching the external URL scheme to https.
func (h *NetworkHandler) SetTLSActive(active bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.status.TLS = active
	if active && strings.HasPrefix(h.status.ExternalURL, "http://") {
		h.status.ExternalURL = "https://" + strings.TrimPrefix(h.status.ExternalURL, "http://")
	}
}

func (h *NetworkHandler) GetCertFiles() (certFile, keyFile string) {
	return "", ""
}

// handleCertCA serves the self-signed certificate PEM so operators can install
// it as a trusted root CA on their devices. Self-signed, so the cert IS the CA.
func (h *NetworkHandler) handleCertCA(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.tlsEnabled || h.tlsCertPath == "" {
		jsonError(w, http.StatusNotFound, "TLS no está habilitado en este servidor")
		return
	}
	pemBytes, err := os.ReadFile(h.tlsCertPath)
	if err != nil {
		jsonError(w, http.StatusNotFound, "certificado TLS no encontrado en disco")
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Content-Disposition", `attachment; filename="espejosync-ca.pem"`)
	w.WriteHeader(http.StatusOK)
	w.Write(pemBytes)
}

// handleTLSRegenerate forces a fresh self-signed cert/key pair. The running
// listener keeps serving the old cert until restart.
func (h *NetworkHandler) handleTLSRegenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.tlsEnabled {
		jsonError(w, http.StatusBadRequest, "TLS no está habilitado en este servidor")
		return
	}
	if err := regenerateSelfSignedCert(h.tlsCertPath, h.tlsKeyPath); err != nil {
		slog.Error("tls: regenerate failed", "error", err)
		jsonError(w, http.StatusInternalServerError, "no se pudo regenerar el certificado")
		return
	}
	slog.Info("tls: certificate regenerated", "cert", h.tlsCertPath)
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message":          "Certificado regenerado. Reinicia EspejoSync para aplicarlo.",
		"restart_required": true,
	})
}

// handleTLSToggle persists the user's HTTPS preference (settings tls_enabled)
// so the next boot serves the new protocol. The running listener is never
// touched (no hot-swap — RESEARCH Pitfall 6): the change applies on restart.
func (h *NetworkHandler) handleTLSToggle(w http.ResponseWriter, r *http.Request, enable bool) {
	if r.Method != "POST" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	v := "0"
	if enable {
		v = "1"
	}
	if h.database == nil {
		jsonError(w, http.StatusInternalServerError, "no se pudo guardar la preferencia TLS")
		return
	}
	if err := h.database.SetSetting("tls_enabled", v); err != nil {
		slog.Error("tls: failed to persist toggle", "error", err)
		jsonError(w, http.StatusInternalServerError, "no se pudo guardar la preferencia TLS")
		return
	}
	message := "HTTPS se desactivará al reiniciar EspejoSync."
	if enable {
		message = "HTTPS se activará al reiniciar EspejoSync."
	}
	slog.Info("tls: toggle intent persisted", "enabled", enable)
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message":          message,
		"restart_required": true,
	})
}

// handleTLSCustom installs operator-provided PEM cert/key pairs after
// validating they parse as a TLS keypair.
func (h *NetworkHandler) handleTLSCustom(w http.ResponseWriter, r *http.Request) {
	if r.Method != "PUT" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.tlsEnabled {
		jsonError(w, http.StatusBadRequest, "TLS no está habilitado en este servidor")
		return
	}
	var body struct {
		CertPEM string `json:"cert_pem"`
		KeyPEM  string `json:"key_pem"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if body.CertPEM == "" || body.KeyPEM == "" {
		jsonError(w, http.StatusBadRequest, "cert_pem y key_pem son obligatorios")
		return
	}
	if _, err := tls.X509KeyPair([]byte(body.CertPEM), []byte(body.KeyPEM)); err != nil {
		jsonError(w, http.StatusBadRequest, "par certificado/clave inválido: "+err.Error())
		return
	}
	if err := os.MkdirAll(filepath.Dir(h.tlsCertPath), 0o755); err != nil {
		jsonError(w, http.StatusInternalServerError, "no se pudo crear el directorio de certificados")
		return
	}
	if err := os.WriteFile(h.tlsCertPath, []byte(body.CertPEM), 0o644); err != nil {
		jsonError(w, http.StatusInternalServerError, "no se pudo guardar el certificado")
		return
	}
	if err := os.WriteFile(h.tlsKeyPath, []byte(body.KeyPEM), 0o600); err != nil {
		jsonError(w, http.StatusInternalServerError, "no se pudo guardar la clave")
		return
	}
	slog.Info("tls: custom certificate installed", "cert", h.tlsCertPath)
	writeNetworkJSON(w, http.StatusOK, map[string]interface{}{
		"message":          "Certificados personalizados guardados. Reinicia EspejoSync para aplicarlos.",
		"restart_required": true,
	})
}
