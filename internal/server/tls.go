package server

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// resolveTLSPaths returns the cert/key paths from config, defaulting to
// <dir-of-database>/certs/cert.pem and key.pem when not set explicitly.
func resolveTLSPaths(cfg Config) (certPath, keyPath string) {
	certPath = cfg.TLS.CertPath
	keyPath = cfg.TLS.KeyPath
	base := filepath.Join(filepath.Dir(cfg.Database.Path), "certs")
	if certPath == "" {
		certPath = filepath.Join(base, "cert.pem")
	}
	if keyPath == "" {
		keyPath = filepath.Join(base, "key.pem")
	}
	return certPath, keyPath
}

// ensureSelfSignedCert creates a self-signed TLS cert/key pair when either file
// is missing. Returns true when it generated new files. The certificate is its
// own CA (IsCA) so operators can install it as a trusted root on client devices.
func ensureSelfSignedCert(certPath, keyPath string) (bool, error) {
	_, certErr := os.Stat(certPath)
	_, keyErr := os.Stat(keyPath)
	if certErr == nil && keyErr == nil {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(certPath), 0o755); err != nil {
		return false, err
	}
	if err := generateSelfSignedCert(certPath, keyPath); err != nil {
		return false, err
	}
	return true, nil
}

// regenerateSelfSignedCert forces a fresh cert/key pair (existing files are
// replaced). The running listener keeps the old cert until restart.
func regenerateSelfSignedCert(certPath, keyPath string) error {
	os.Remove(certPath)
	os.Remove(keyPath)
	if err := os.MkdirAll(filepath.Dir(certPath), 0o755); err != nil {
		return err
	}
	return generateSelfSignedCert(certPath, keyPath)
}

func generateSelfSignedCert(certPath, keyPath string) error {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("tls: key generation failed: %w", err)
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return fmt.Errorf("tls: serial generation failed: %w", err)
	}

	dnsNames := []string{"localhost"}
	ipSANs := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	// Include the machine's LAN address so HTTPS links opened from other LAN
	// devices validate by SAN (trust of the CA itself is handled separately by
	// MaybeInstallCA; without the LAN SAN every LAN IP fails name verification).
	if lanIP := getLANIP(); lanIP != "" {
		if parsed := net.ParseIP(lanIP); parsed != nil {
			ipSANs = append(ipSANs, parsed)
		}
	}

	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "EspejoSync Local CA",
			Organization: []string{"EspejoSync"},
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              dnsNames,
		IPAddresses:           ipSANs,
	}

	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return fmt.Errorf("tls: certificate creation failed: %w", err)
	}

	certOut, err := os.OpenFile(certPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("tls: writing cert failed: %w", err)
	}
	if err := pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		certOut.Close()
		return err
	}
	certOut.Close()

	keyOut, err := os.OpenFile(keyPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("tls: writing key failed: %w", err)
	}
	if err := pem.Encode(keyOut, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)}); err != nil {
		keyOut.Close()
		return err
	}
	keyOut.Close()

	return nil
}
