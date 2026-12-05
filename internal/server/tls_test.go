package server

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestEnsureSelfSignedCert(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "certs", "cert.pem")
	keyPath := filepath.Join(dir, "certs", "key.pem")

	generated, err := ensureSelfSignedCert(certPath, keyPath)
	if err != nil {
		t.Fatalf("ensureSelfSignedCert: %v", err)
	}
	if !generated {
		t.Fatal("expected generation on first call")
	}

	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatalf("cert file missing: %v", err)
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("key file missing: %v", err)
	}

	// Key must be readable only by owner (POSIX only; Windows ignores chmod bits).
	if fi, err := os.Stat(keyPath); err == nil && runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("key permissions: got %o, want 600", fi.Mode().Perm())
	}

	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatalf("generated pair does not load: %v", err)
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !cert.IsCA {
		t.Fatal("cert must be a CA (self-signed acts as its own root)")
	}
	if !containsString(cert.DNSNames, "localhost") {
		t.Fatalf("missing localhost SAN: %v", cert.DNSNames)
	}
	foundV4 := false
	for _, ip := range cert.IPAddresses {
		if ip.Equal(net.ParseIP("127.0.0.1")) {
			foundV4 = true
		}
	}
	if !foundV4 {
		t.Fatalf("missing 127.0.0.1 SAN: %v", cert.IPAddresses)
	}
	// No intermediate blocks in the PEM file.
	blocks := 0
	rest := certPEM
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		blocks++
	}
	if blocks != 1 {
		t.Fatalf("expected 1 PEM block, got %d", blocks)
	}
	validity := cert.NotAfter.Sub(cert.NotBefore)
	if validity < 360*24*time.Hour || validity > 380*24*time.Hour {
		t.Fatalf("validity off: %v", validity)
	}
}

func TestEnsureSelfSignedCertIdempotent(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")

	if _, err := ensureSelfSignedCert(certPath, keyPath); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(certPath)

	generated, err := ensureSelfSignedCert(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if generated {
		t.Fatal("existing cert must not be regenerated")
	}
	after, _ := os.ReadFile(certPath)
	if string(before) != string(after) {
		t.Fatal("cert bytes changed on idempotent call")
	}
}

func tlsTestHandler(t *testing.T, enabled bool) *NetworkHandler {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if enabled {
		if _, err := ensureSelfSignedCert(certPath, keyPath); err != nil {
			t.Fatal(err)
		}
	}
	h := &NetworkHandler{storage: dir}
	h.ConfigureTLS(certPath, keyPath, enabled)
	return h
}

func TestCertCAEndpoint(t *testing.T) {
	// Enabled: serves the PEM.
	h := tlsTestHandler(t, true)
	rec := httptest.NewRecorder()
	h.handleCertCA(rec, httptest.NewRequest("GET", "/api/cert/ca", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("enabled: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/x-pem-file" {
		t.Fatalf("content type: got %s", ct)
	}
	if !strings.Contains(rec.Body.String(), "-----BEGIN CERTIFICATE-----") {
		t.Fatal("body is not a PEM certificate")
	}

	// Disabled: 404 so the UI hides the badge.
	h2 := tlsTestHandler(t, false)
	rec2 := httptest.NewRecorder()
	h2.handleCertCA(rec2, httptest.NewRequest("GET", "/api/cert/ca", nil))
	if rec2.Code != http.StatusNotFound {
		t.Fatalf("disabled: expected 404, got %d", rec2.Code)
	}
}

func TestTLSRegenerateEndpoint(t *testing.T) {
	h := tlsTestHandler(t, true)
	before, _ := os.ReadFile(h.tlsCertPath)

	rec := httptest.NewRecorder()
	h.handleTLSRegenerate(rec, httptest.NewRequest("POST", "/api/network/tls/regenerate", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		RestartRequired bool `json:"restart_required"`
	}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if !resp.RestartRequired {
		t.Fatal("response must mark restart_required")
	}

	after, _ := os.ReadFile(h.tlsCertPath)
	if string(before) == string(after) {
		t.Fatal("cert bytes unchanged after regenerate")
	}

	// Disabled: 400.
	h2 := tlsTestHandler(t, false)
	rec2 := httptest.NewRecorder()
	h2.handleTLSRegenerate(rec2, httptest.NewRequest("POST", "/api/network/tls/regenerate", nil))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("disabled: expected 400, got %d", rec2.Code)
	}
}

func TestTLSCustomEndpoint(t *testing.T) {
	h := tlsTestHandler(t, true)

	// Generate a valid pair elsewhere and upload it through the API.
	otherDir := t.TempDir()
	newCert := filepath.Join(otherDir, "c.pem")
	newKey := filepath.Join(otherDir, "k.pem")
	if _, err := ensureSelfSignedCert(newCert, newKey); err != nil {
		t.Fatal(err)
	}
	certPEM, _ := os.ReadFile(newCert)
	keyPEM, _ := os.ReadFile(newKey)

	body := `{"cert_pem":` + mustJSON(t, string(certPEM)) + `,"key_pem":` + mustJSON(t, string(keyPEM)) + `}`
	rec := httptest.NewRecorder()
	h.handleTLSCustom(rec, httptest.NewRequest("PUT", "/api/network/tls/custom", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("valid pair: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	got, _ := os.ReadFile(h.tlsCertPath)
	if string(got) != string(certPEM) {
		t.Fatal("custom cert not written to configured path")
	}

	// Invalid pair: 400.
	bad := `{"cert_pem":"-----BEGIN CERTIFICATE-----\nbogus\n-----END CERTIFICATE-----","key_pem":"-----BEGIN RSA PRIVATE KEY-----\nbogus\n-----END RSA PRIVATE KEY-----"}`
	rec2 := httptest.NewRecorder()
	h.handleTLSCustom(rec2, httptest.NewRequest("PUT", "/api/network/tls/custom", strings.NewReader(bad)))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("invalid pair: expected 400, got %d", rec2.Code)
	}

	// Disabled TLS: 400.
	h2 := tlsTestHandler(t, false)
	rec3 := httptest.NewRecorder()
	h2.handleTLSCustom(rec3, httptest.NewRequest("PUT", "/api/network/tls/custom", strings.NewReader(body)))
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("disabled: expected 400, got %d", rec3.Code)
	}
}

func TestHTTPSRoundTrip(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if _, err := ensureSelfSignedCert(certPath, keyPath); err != nil {
		t.Fatal(err)
	}
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		t.Fatalf("generated pair must load for serving: %v", err)
	}

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok"))
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{pair}}
	srv.StartTLS()
	defer srv.Close()

	// The client trusts nothing by default — self-signed is private by design —
	// hence InsecureSkipVerify in the test (real clients install the CA PEM).
	client := srv.Client()
	client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("https GET failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "ok" {
		t.Fatalf("unexpected body: %s", body)
	}
}

func containsString(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

func mustJSON(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
