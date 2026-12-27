package server

import (
	"crypto/sha1"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// caThumbprint returns the SHA-1 hash of the certificate's DER bytes in
// uppercase hex — the same "Hash de cert(sha1)" format certutil prints.
// SHA-1 is an equality identifier here, not a security hash.
func caThumbprint(certPath string) (string, error) {
	pemBytes, err := os.ReadFile(certPath)
	if err != nil {
		return "", err
	}
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return "", fmt.Errorf("no PEM block in %s", certPath)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", err
	}
	return certFingerprintFromDER(cert.Raw), nil
}

// certFingerprintFromDER returns the SHA-1 thumbprint of a DER-encoded
// certificate in the same uppercase hex format as caThumbprint. Reusing the
// same algorithm keeps the signed claim format stable (D-24.3-06/A3).
func certFingerprintFromDER(der []byte) string {
	sum := sha1.Sum(der)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// installCACurrentUser installs the CA into the current user's root store
// (Cert:\CurrentUser\Root) via certutil — no admin required. A test hook
// short-circuits before any OS interaction; on non-Windows it is a no-op.
func (h *NetworkHandler) installCACurrentUser(certPath string) error {
	if h.testInstallCA != nil {
		return h.testInstallCA(certPath)
	}
	if runtime.GOOS != "windows" {
		return nil
	}
	cmd := exec.Command("certutil", "-user", "-addstore", "-f", "Root", certPath)
	hideCmdWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("certutil failed: %v: %s", err, truncate(string(out), 200))
	}
	return nil
}

// MaybeInstallCA installs the self-signed CA into the CurrentUser root store
// on the first boot with TLS active, keyed by the persisted SHA-1 thumbprint.
// It never blocks boot (certutil can wait on a Windows consent dialog), never
// retries within the run, and a failed install is retried on the next boot.
func (h *NetworkHandler) MaybeInstallCA(certPath string) {
	if h.database == nil || h.tlsCertPath == "" {
		return
	}
	thumb, err := caThumbprint(certPath)
	if err != nil {
		slog.Warn("ca: cannot read certificate, skipping install", "cert", certPath, "err", err)
		return
	}
	if runtime.GOOS != "windows" {
		// No certutil outside Windows; the checklist reads this as not applicable.
		h.database.SetSetting("ca_thumbprint", thumb)
		h.database.SetSetting("ca_install_status", "skipped")
		return
	}
	if val, err := h.database.GetSetting("ca_thumbprint"); err == nil && val == thumb {
		return // already installed for this certificate
	}
	h.database.SetSetting("ca_install_status", "installing")
	go func() {
		if err := h.installCACurrentUser(certPath); err != nil {
			slog.Error("ca: install failed", "err", err)
			h.database.SetSetting("ca_install_status", "failed")
			return
		}
		h.database.SetSetting("ca_thumbprint", thumb)
		h.database.SetSetting("ca_install_status", "installed")
		slog.Info("ca: installed in CurrentUser Root", "thumbprint", thumb)
	}()
}