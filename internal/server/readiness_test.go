package server

// Readiness endpoint tests (RD-01): the 12-field payload and the documented
// ready formula, exercised in deterministic states. The firewall clause is
// intentionally probed live (netsh show rule / net session) — on runners where
// those probes depend on real machine state, the tests only assert invariants
// that hold regardless of the probe outcome.

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"espejosync/internal/db"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// readinessWebFS is a test-only embedded FS carrying a web/static subtree so
// registerRoutes can serve the real route table in unit tests. The directive
// lives in a _test.go file, so it never ships in the production binary.
//
//go:embed web/static
var readinessWebFS embed.FS

// readinessPayload mirrors the 12 JSON fields of GET /api/network/readiness.
// Extended with tunnel fields for D-16-10 domain_configured check.
// Extended with expiry fields for 16-05 (OQ-13).
type readinessPayload struct {
	Ready                   bool   `json:"ready"`
	TLSActive               bool   `json:"tls_active"`
	TLSPendingRestart       bool   `json:"tls_pending_restart"`
	CAInstalled             bool   `json:"ca_installed"`
	CAStatus                string `json:"ca_status"`
	FirewallSetupResult     string `json:"firewall_setup_result"`
	FirewallRulesExist      bool   `json:"firewall_rules_exist"`
	IsElevated              bool   `json:"is_elevated"`
	LANIP                   string `json:"lan_ip"`
	Port                    int    `json:"port"`
	InviteURL               string `json:"invite_url"`
	InviteURLOK             bool   `json:"invite_url_ok"`
	// D-16-10: tunnel fields for domain_configured check
	TunnelHostname          string `json:"tunnel_hostname"`
	TunnelActive            bool   `json:"tunnel_active"`
	TunnelURL               string `json:"tunnel_url"`
	// 16-05: expiry fields for DigitalPlat renewal reminder (OQ-13)
	TunnelHostnameExpiresAt string `json:"tunnel_hostname_expires_at"`
	TunnelHostnameExpiring  bool   `json:"tunnel_hostname_expiring"`
	TunnelHostnameExpired   bool   `json:"tunnel_hostname_expired"`
	// 18-01: FRP port-check state for the readiness chip/gate (D-18-16)
	TunnelProvider       string `json:"tunnel_provider"`
	RequireFRPPortCheck  bool   `json:"require_frp_port_check"`
	FRPPortAccessible    bool   `json:"frp_port_accessible"`
	FRPPortError         string `json:"frp_port_error"`
	FRPPortCheckedAt     string `json:"frp_port_checked_at"`
	// 18-02: Cloudflare credentials state for the banner chip (D-18-14)
	CFCredentialsValid  bool   `json:"cf_credentials_valid"`
	CFCredentialsError  string `json:"cf_credentials_error"`
}

// readinessFormula is the documented ready formula (RESEARCH readiness formula):
// the TLS clause admits ca_status "skipped" (CA not applicable on
// non-Windows/Docker), and the firewall clause passes when rules exist or the
// process is not elevated (a non-elevated process could not have added rules —
// the panel surfaces the needs_admin hint instead of failing).
func readinessFormula(p *readinessPayload) bool {
	return (!p.TLSActive || p.CAInstalled || p.CAStatus == "skipped") &&
		(p.FirewallRulesExist || !p.IsElevated) &&
		p.InviteURLOK && p.LANIP != ""
}

// readyCanBeTrue reports whether the runner environment allows ready=true for
// the firewall/LAN clauses (the only ones that depend on real machine state).
func readyCanBeTrue(p *readinessPayload) bool {
	return (p.FirewallRulesExist || !p.IsElevated) && p.InviteURLOK && p.LANIP != ""
}

// readinessProbe invokes the handler directly (the endpoint is wired in
// routes.go; the route-level gate is covered by TestReadinessRouteGate).
func readinessProbe(t *testing.T, h *NetworkHandler, method string) (int, readinessPayload, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, "/api/network/readiness", nil)
	rec := httptest.NewRecorder()
	h.handleReadiness(rec, req)
	body := rec.Body.Bytes()
	var p readinessPayload
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(body, &p); err != nil {
			t.Fatalf("invalid readiness JSON: %v (body: %s)", err, body)
		}
	}
	return rec.Code, p, body
}

// writeTestCert writes a self-signed CA PEM and returns its path, so the
// thumbprint comparison has a real certificate to read.
func writeTestCert(t *testing.T) string {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "EspejoSync Test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadinessNoTLS(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.status.ExternalURL = "http://192.168.1.50:8080" // deterministic invite clause

	code, p, body := readinessProbe(t, h, http.MethodGet)
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %s)", code, body)
	}

	// Exactly the 25 documented fields (12 original + 3 tunnel fields for D-16-10 + 3 expiry fields for 16-05 + 5 FRP port-check fields for 18-01/D-18-16 + 2 Cloudflare credentials fields for 18-02/D-18-14).
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 25 {
		t.Errorf("expected 25 payload fields, got %d: %v", len(raw), raw)
	}

	if p.TLSActive {
		t.Errorf("expected tls_active=false with TLS disabled, got true")
	}
	if p.TLSPendingRestart {
		t.Errorf("expected tls_pending_restart=false (no tls_enabled intent), got true")
	}
	if p.CAInstalled {
		t.Errorf("expected ca_installed=false with no CA settings, got true")
	}
	if p.CAStatus != "" {
		t.Errorf("expected ca_status=\"\" with no CA settings, got %q", p.CAStatus)
	}
	if p.FirewallSetupResult != "" {
		t.Errorf("expected firewall_setup_result=\"\" with no setting, got %q", p.FirewallSetupResult)
	}
	if !p.InviteURLOK || p.InviteURL != "http://192.168.1.50:8080" {
		t.Errorf("expected invite_url_ok=true with the set URL, got ok=%v url=%q", p.InviteURLOK, p.InviteURL)
	}
	if p.Port != 8080 {
		t.Errorf("expected port=8080, got %d", p.Port)
	}
	// D-16-10: tunnel fields should be present (empty when not configured)
	if p.TunnelHostname != "" {
		t.Errorf("expected tunnel_hostname=\"\" with no tunnel configured, got %q", p.TunnelHostname)
	}
	if p.TunnelActive {
		t.Errorf("expected tunnel_active=false with no tunnel running, got true")
	}
	if p.TunnelURL != "" {
		t.Errorf("expected tunnel_url=\"\" with no tunnel running, got %q", p.TunnelURL)
	}
	// 16-05: expiry fields should be present (empty/false when not configured)
	if p.TunnelHostnameExpiresAt != "" {
		t.Errorf("expected tunnel_hostname_expires_at=\"\" with no expiry configured, got %q", p.TunnelHostnameExpiresAt)
	}
	if p.TunnelHostnameExpiring {
		t.Errorf("expected tunnel_hostname_expiring=false with no expiry configured, got true")
	}
	if p.TunnelHostnameExpired {
		t.Errorf("expected tunnel_hostname_expired=false with no expiry configured, got true")
	}
	// 18-01 (D-18-16): FRP fields present with defaults — no provider, check
	// required by default (seed-on-read), no probe, empty checked_at.
	if p.TunnelProvider != "" {
		t.Errorf("expected tunnel_provider=\"\" with no tunnel configured, got %q", p.TunnelProvider)
	}
	if !p.RequireFRPPortCheck {
		t.Errorf("expected require_frp_port_check=true (default when the key is absent), got false")
	}
	if p.FRPPortAccessible {
		t.Errorf("expected frp_port_accessible=false with no FRP provider, got true")
	}
	if p.FRPPortError != "" {
		t.Errorf("expected frp_port_error=\"\" with no FRP provider, got %q", p.FRPPortError)
	}
	if p.FRPPortCheckedAt != "" {
		t.Errorf("expected frp_port_checked_at=\"\" with no FRP provider, got %q", p.FRPPortCheckedAt)
	}

	if p.Ready != readinessFormula(&p) {
		t.Errorf("ready %v does not match the readiness formula %v", p.Ready, readinessFormula(&p))
	}
	if readyCanBeTrue(&p) && !p.Ready {
		t.Errorf("expected ready=true (TLS clause passes via !tls_active and the environment supports it), got false")
	}
}

func TestReadinessTLSActiveWithoutCA(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.ConfigureTLS("/tmp/cert.pem", "/tmp/key.pem", true) // fake paths — never read (no ca_thumbprint)
	if err := d.SetSetting("tls_enabled", "1"); err != nil {
		t.Fatal(err)
	}
	// ca_thumbprint absent → "" → the thumbprint branch is skipped entirely.

	code, p, body := readinessProbe(t, h, http.MethodGet)
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %s)", code, body)
	}
	if !p.TLSActive {
		t.Errorf("expected tls_active=true after ConfigureTLS(true), got false")
	}
	if p.TLSPendingRestart {
		t.Errorf("expected tls_pending_restart=false (intent \"1\" matches the listener), got true")
	}
	if p.CAInstalled {
		t.Errorf("expected ca_installed=false without a matching thumbprint, got true")
	}
	// D-16-10: tunnel fields should be present
	if p.TunnelHostname != "" {
		t.Errorf("expected tunnel_hostname=\"\" with no tunnel configured, got %q", p.TunnelHostname)
	}
	if p.TunnelActive {
		t.Errorf("expected tunnel_active=false with no tunnel running, got true")
	}
	if p.TunnelURL != "" {
		t.Errorf("expected tunnel_url=\"\" with no tunnel running, got %q", p.TunnelURL)
	}
	// 16-05: expiry fields should be present
	if p.TunnelHostnameExpiresAt != "" {
		t.Errorf("expected tunnel_hostname_expires_at=\"\" with no expiry configured, got %q", p.TunnelHostnameExpiresAt)
	}
	if p.TunnelHostnameExpiring {
		t.Errorf("expected tunnel_hostname_expiring=false with no expiry configured, got true")
	}
	if p.TunnelHostnameExpired {
		t.Errorf("expected tunnel_hostname_expired=false with no expiry configured, got true")
	}
	if p.Ready != readinessFormula(&p) {
		t.Errorf("ready %v does not match the readiness formula %v", p.Ready, readinessFormula(&p))
	}
	if p.Ready {
		t.Errorf("expected ready=false: TLS active without CA is not ready (TLS clause fails), got true")
	}
}

func TestReadinessCAPendingAndPendingRestart(t *testing.T) {
	// (a) TLS intent "1" with the listener still on plain HTTP → pending restart;
	//     ready is not blocked by the TLS clause because tls_active=false.
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.status.ExternalURL = "http://192.168.1.50:8080"
	h.ConfigureTLS("", "", false)
	if err := d.SetSetting("tls_enabled", "1"); err != nil {
		t.Fatal(err)
	}

	code, p, body := readinessProbe(t, h, http.MethodGet)
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %s)", code, body)
	}
	if !p.TLSPendingRestart {
		t.Errorf("expected tls_pending_restart=true (intent \"1\" != listener off), got false")
	}
	if tlsClause := !p.TLSActive || p.CAInstalled || p.CAStatus == "skipped"; !tlsClause {
		t.Errorf("expected the TLS clause to pass via !tls_active, got tls_active=%v ca_installed=%v ca_status=%q", p.TLSActive, p.CAInstalled, p.CAStatus)
	}
	// D-16-10: tunnel fields should be present
	if p.TunnelHostname != "" {
		t.Errorf("expected tunnel_hostname=\"\" with no tunnel configured, got %q", p.TunnelHostname)
	}
	if p.TunnelActive {
		t.Errorf("expected tunnel_active=false with no tunnel running, got true")
	}
	if p.TunnelURL != "" {
		t.Errorf("expected tunnel_url=\"\" with no tunnel running, got %q", p.TunnelURL)
	}
	if p.Ready != readinessFormula(&p) {
		t.Errorf("ready %v does not match the readiness formula %v", p.Ready, readinessFormula(&p))
	}
	if readyCanBeTrue(&p) && !p.Ready {
		t.Errorf("expected ready=true while TLS is pending but off, got false")
	}

	// (b) ca_status="failed" gates the thumbprint BEFORE any file read: even a
	//     real matching thumbprint must NOT report ca_installed.
	d2 := newTestDB(t)
	defer d2.Close()
	h2 := newTestNetworkHandler(t, d2)
	certPath := writeTestCert(t)
	h2.ConfigureTLS(certPath, "unused.pem", true)
	thumb, err := caThumbprint(certPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := d2.SetSetting("tls_enabled", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d2.SetSetting("ca_thumbprint", thumb); err != nil {
		t.Fatal(err)
	}
	if err := d2.SetSetting("ca_install_status", "failed"); err != nil {
		t.Fatal(err)
	}

	_, p2, _ := readinessProbe(t, h2, http.MethodGet)
	if p2.CAInstalled {
		t.Errorf("expected ca_installed=false: ca_status \"failed\" gates before the thumbprint match, got true")
	}
	if p2.CAStatus != "failed" {
		t.Errorf("expected ca_status=\"failed\", got %q", p2.CAStatus)
	}
	// D-16-10: tunnel fields should be present
	if p2.TunnelHostname != "" {
		t.Errorf("expected tunnel_hostname=\"\" with no tunnel configured, got %q", p2.TunnelHostname)
	}
	if p2.TunnelActive {
		t.Errorf("expected tunnel_active=false with no tunnel running, got true")
	}
	if p2.TunnelURL != "" {
		t.Errorf("expected tunnel_url=\"\" with no tunnel running, got %q", p2.TunnelURL)
	}
	// 16-05: expiry fields should be present
	if p2.TunnelHostnameExpiresAt != "" {
		t.Errorf("expected tunnel_hostname_expires_at=\"\" with no expiry configured, got %q", p2.TunnelHostnameExpiresAt)
	}
	if p2.TunnelHostnameExpiring {
		t.Errorf("expected tunnel_hostname_expiring=false with no expiry configured, got true")
	}
	if p2.TunnelHostnameExpired {
		t.Errorf("expected tunnel_hostname_expired=false with no expiry configured, got true")
	}
	if p2.Ready != readinessFormula(&p2) {
		t.Errorf("ready %v does not match the readiness formula %v", p2.Ready, readinessFormula(&p2))
	}
	if p2.Ready {
		t.Errorf("expected ready=false: ca_status \"failed\" has no TLS exemption, got true")
	}
}

func TestReadinessCASkippedExemptsTLS(t *testing.T) {
	// ca_status "skipped" (non-Windows/Docker): the CA is not applicable and
	// must not block ready — the TLS clause passes via the exemption.
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.status.ExternalURL = "http://192.168.1.50:8080"
	h.ConfigureTLS("/tmp/cert.pem", "/tmp/key.pem", true) // fake paths — never read (skipped gates first)
	if err := d.SetSetting("tls_enabled", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("ca_install_status", "skipped"); err != nil {
		t.Fatal(err)
	}

	code, p, body := readinessProbe(t, h, http.MethodGet)
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %s)", code, body)
	}
	if !p.TLSActive {
		t.Errorf("expected tls_active=true after ConfigureTLS(true), got false")
	}
	if p.CAInstalled {
		t.Errorf("expected ca_installed=false with ca_status \"skipped\", got true")
	}
	if p.CAStatus != "skipped" {
		t.Errorf("expected ca_status=\"skipped\", got %q", p.CAStatus)
	}
	// D-16-10: tunnel fields should be present
	if p.TunnelHostname != "" {
		t.Errorf("expected tunnel_hostname=\"\" with no tunnel configured, got %q", p.TunnelHostname)
	}
	if p.TunnelActive {
		t.Errorf("expected tunnel_active=false with no tunnel running, got true")
	}
	if p.TunnelURL != "" {
		t.Errorf("expected tunnel_url=\"\" with no tunnel running, got %q", p.TunnelURL)
	}
	// 16-05: expiry fields should be present
	if p.TunnelHostnameExpiresAt != "" {
		t.Errorf("expected tunnel_hostname_expires_at=\"\" with no expiry configured, got %q", p.TunnelHostnameExpiresAt)
	}
	if p.TunnelHostnameExpiring {
		t.Errorf("expected tunnel_hostname_expiring=false with no expiry configured, got true")
	}
	if p.TunnelHostnameExpired {
		t.Errorf("expected tunnel_hostname_expired=false with no expiry configured, got true")
	}
	if tlsClause := !p.TLSActive || p.CAInstalled || p.CAStatus == "skipped"; !tlsClause {
		t.Errorf("expected the TLS clause to pass via the skipped exemption, got tls_active=%v ca_installed=%v ca_status=%q", p.TLSActive, p.CAInstalled, p.CAStatus)
	}
	if p.Ready != readinessFormula(&p) {
		t.Errorf("ready %v does not match the readiness formula %v", p.Ready, readinessFormula(&p))
	}
	if readyCanBeTrue(&p) && !p.Ready {
		t.Errorf("expected ready=true: the skipped CA does not block the TLS clause and the environment supports it, got false")
	}
}

func TestReadinessCAFailedBlocksAndFwAttemptPassthrough(t *testing.T) {
	// ca_status "failed" blocks (no exemption) and firewall_setup_result
	// travels verbatim from the persisted setting (D-02).
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.ConfigureTLS("/tmp/cert.pem", "/tmp/key.pem", true)
	if err := d.SetSetting("tls_enabled", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("ca_thumbprint", "deadbeef"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("ca_install_status", "failed"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("firewall_setup_result", "error"); err != nil {
		t.Fatal(err)
	}

	code, p, body := readinessProbe(t, h, http.MethodGet)
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %s)", code, body)
	}
	if p.CAInstalled {
		t.Errorf("expected ca_installed=false with ca_status \"failed\", got true")
	}
	if p.CAStatus != "failed" {
		t.Errorf("expected ca_status=\"failed\", got %q", p.CAStatus)
	}
	if p.FirewallSetupResult != "error" {
		t.Errorf("expected firewall_setup_result=\"error\" verbatim, got %q", p.FirewallSetupResult)
	}
	// D-16-10: tunnel fields should be present
	if p.TunnelHostname != "" {
		t.Errorf("expected tunnel_hostname=\"\" with no tunnel configured, got %q", p.TunnelHostname)
	}
	if p.TunnelActive {
		t.Errorf("expected tunnel_active=false with no tunnel running, got true")
	}
	if p.TunnelURL != "" {
		t.Errorf("expected tunnel_url=\"\" with no tunnel running, got %q", p.TunnelURL)
	}
	if p.Ready != readinessFormula(&p) {
		t.Errorf("ready %v does not match the readiness formula %v", p.Ready, readinessFormula(&p))
	}
	if p.Ready {
		t.Errorf("expected ready=false: ca_status \"failed\" has no TLS exemption, got true")
	}

	// 16-05: expiry fields should be present
	if p.TunnelHostnameExpiresAt != "" {
		t.Errorf("expected tunnel_hostname_expires_at=\"\" with no expiry configured, got %q", p.TunnelHostnameExpiresAt)
	}
	if p.TunnelHostnameExpiring {
		t.Errorf("expected tunnel_hostname_expiring=false with no expiry configured, got true")
	}
	if p.TunnelHostnameExpired {
		t.Errorf("expected tunnel_hostname_expired=false with no expiry configured, got true")
	}

	// Passthrough repeats for the other vocabulary value.
	if err := d.SetSetting("firewall_setup_result", "needs_admin"); err != nil {
		t.Fatal(err)
	}
	if _, p2, _ := readinessProbe(t, h, http.MethodGet); p2.FirewallSetupResult != "needs_admin" {
		t.Errorf("expected firewall_setup_result=\"needs_admin\" verbatim, got %q", p2.FirewallSetupResult)
	}
}

func TestReadinessCAThumbprintCompare(t *testing.T) {
	// Positive branch of the thumbprint gate: ca_status "" or "installed" with
	// a real cert and a matching persisted thumbprint → ca_installed=true; a
	// non-matching thumbprint → false.
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.status.ExternalURL = "http://192.168.1.50:8080"
	certPath := writeTestCert(t)
	h.ConfigureTLS(certPath, "unused.pem", true)
	if err := d.SetSetting("tls_enabled", "1"); err != nil {
		t.Fatal(err)
	}
	thumb, err := caThumbprint(certPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("ca_thumbprint", thumb); err != nil {
		t.Fatal(err)
	}

	// ca_status absent (""): the thumbprint branch still applies.
	code, p, body := readinessProbe(t, h, http.MethodGet)
	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %s)", code, body)
	}
	if !p.CAInstalled {
		t.Errorf("expected ca_installed=true with a matching thumbprint (ca_status \"\"), got false")
	}
	// D-16-10: tunnel fields should be present
	if p.TunnelHostname != "" {
		t.Errorf("expected tunnel_hostname=\"\" with no tunnel configured, got %q", p.TunnelHostname)
	}
	if p.TunnelActive {
		t.Errorf("expected tunnel_active=false with no tunnel running, got true")
	}
	if p.TunnelURL != "" {
		t.Errorf("expected tunnel_url=\"\" with no tunnel running, got %q", p.TunnelURL)
	}
	if readyCanBeTrue(&p) && (!p.Ready || p.Ready != readinessFormula(&p)) {
		t.Errorf("expected ready=true with the CA installed and a supporting environment, got ready=%v formula=%v", p.Ready, readinessFormula(&p))
	}

	// 16-05: expiry fields should be present
	if p.TunnelHostnameExpiresAt != "" {
		t.Errorf("expected tunnel_hostname_expires_at=\"\" with no expiry configured, got %q", p.TunnelHostnameExpiresAt)
	}
	if p.TunnelHostnameExpiring {
		t.Errorf("expected tunnel_hostname_expiring=false with no expiry configured, got true")
	}
	if p.TunnelHostnameExpired {
		t.Errorf("expected tunnel_hostname_expired=false with no expiry configured, got true")
	}

	// ca_status "installed" also computes; a 40-hex garbage thumbprint must not match.
	if err := d.SetSetting("ca_install_status", "installed"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("ca_thumbprint", "0000000000000000000000000000000000000000"); err != nil {
		t.Fatal(err)
	}
	_, p2, _ := readinessProbe(t, h, http.MethodGet)
	if p2.CAInstalled {
		t.Errorf("expected ca_installed=false on thumbprint mismatch, got true")
	}
	if p2.CAStatus != "installed" {
		t.Errorf("expected ca_status=\"installed\", got %q", p2.CAStatus)
	}
	// D-16-10: tunnel fields should be present
	if p2.TunnelHostname != "" {
		t.Errorf("expected tunnel_hostname=\"\" with no tunnel configured, got %q", p2.TunnelHostname)
	}
	if p2.TunnelActive {
		t.Errorf("expected tunnel_active=false with no tunnel running, got true")
	}
	if p2.TunnelURL != "" {
		t.Errorf("expected tunnel_url=\"\" with no tunnel running, got %q", p2.TunnelURL)
	}
	// 16-05: expiry fields should be present
	if p2.TunnelHostnameExpiresAt != "" {
		t.Errorf("expected tunnel_hostname_expires_at=\"\" with no expiry configured, got %q", p2.TunnelHostnameExpiresAt)
	}
	if p2.TunnelHostnameExpiring {
		t.Errorf("expected tunnel_hostname_expiring=false with no expiry configured, got true")
	}
	if p2.TunnelHostnameExpired {
		t.Errorf("expected tunnel_hostname_expired=false with no expiry configured, got true")
	}
}

// bootReadinessServer builds a full Server via New() (real DB + persisted gate
// secret) whose embedded FS carries a web/static subtree so registerRoutes can
// wire the whole route table — the same pattern bootServerForTLS uses.
func bootReadinessServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	var cfg Config
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = 0
	cfg.Storage.RootPath = dir
	cfg.Database.Path = filepath.Join(dir, "test.db")
	cfg.TLS.Enabled = false

	srv, err := New(cfg, readinessWebFS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Stop() shuts down inboxWorker/retryServerPending/discovery + tailcat
		// and closes the DB (stopOnce, no double-close); tunnelLogFile is NOT
		// closed by stop(), so close it once here. No explicit database.Close
		// in addition to Stop (D-07, T-24.2-17).
		_ = srv.Stop()
		if srv.network.tunnelLogFile != nil {
			srv.network.tunnelLogFile.Close()
		}
	})
	return srv
}

func TestReadinessRouteGate(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	// No gate cookie → 401 with the real gateMW contract.
	req := httptest.NewRequest("GET", "/api/network/readiness", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without a gate cookie, got %d (body: %s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "gate locked") {
		t.Errorf("expected the gateMW error body, got %s", rec.Body.String())
	}

	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	// POST with a valid cookie → 405 (the handler's own method check; the route
	// is not method-scoped, matching the repo's mux style).
	req2 := httptest.NewRequest("POST", "/api/network/readiness", nil)
	req2.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405 on POST, got %d (body: %s)", rec2.Code, rec2.Body.String())
	}

	// GET with a valid cookie → 200 with the readiness payload end-to-end.
	req3 := httptest.NewRequest("GET", "/api/network/readiness", nil)
	req3.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec3 := httptest.NewRecorder()
	mux.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Errorf("expected 200 with a valid gate cookie, got %d (body: %s)", rec3.Code, rec3.Body.String())
	}
	var p readinessPayload
	if err := json.Unmarshal(rec3.Body.Bytes(), &p); err != nil {
		t.Fatalf("invalid readiness JSON: %v", err)
	}
	// D-16-10: verify tunnel fields are present in the payload
	if p.TunnelHostname != "" {
		t.Errorf("expected tunnel_hostname=\"\" with no tunnel configured, got %q", p.TunnelHostname)
	}
	if p.TunnelActive {
		t.Errorf("expected tunnel_active=false with no tunnel running, got true")
	}
	if p.TunnelURL != "" {
		t.Errorf("expected tunnel_url=\"\" with no tunnel running, got %q", p.TunnelURL)
	}
}

// TestReadinessFRPPortChecks locks K1-K3 (D-18-16): the FRP port-check state
// served by GET /api/network/readiness for the provider=frp gate, the
// persistence of require_frp_port_check=false, and the empty payload contract
// for non-frp providers.
func TestReadinessFRPPortChecks(t *testing.T) {
	setupFRP := func(t *testing.T, addr string) (*NetworkHandler, *db.Database) {
		t.Helper()
		d := newTestDB(t)
		h := newTestNetworkHandler(t, d)
		h.status.ExternalURL = "http://192.168.1.50:8080" // deterministic invite clause
		if err := d.SetSetting("tunnel_provider", "frp"); err != nil {
			t.Fatal(err)
		}
		if addr != "" {
			if err := d.SetSetting("frp_server_addr", addr); err != nil {
				t.Fatal(err)
			}
		}
		return h, d
	}

	t.Run("failing required check (K1)", func(t *testing.T) {
		// A closed local port: the probe fails fast (refused, 2 retries).
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		closedAddr := ln.Addr().String()
		ln.Close()

		h, d := setupFRP(t, closedAddr)
		defer d.Close()

		code, p, body := readinessProbe(t, h, http.MethodGet)
		if code != http.StatusOK {
			t.Fatalf("expected 200, got %d (body: %s)", code, body)
		}
		if p.TunnelProvider != "frp" {
			t.Errorf("tunnel_provider = %q, want %q", p.TunnelProvider, "frp")
		}
		// Seed-on-read: absent require_frp_port_check behaves as true.
		if !p.RequireFRPPortCheck {
			t.Errorf("require_frp_port_check = false, want true (seed-on-read default)")
		}
		if p.FRPPortAccessible {
			t.Errorf("frp_port_accessible = true for a closed port, want false")
		}
		if !strings.Contains(p.FRPPortError, "rechaza conexiones") {
			t.Errorf("frp_port_error = %q, want refused-class message", p.FRPPortError)
		}
		if p.FRPPortCheckedAt == "" {
			t.Errorf("frp_port_checked_at empty — a probe ran, a timestamp is expected")
		} else if _, err := time.Parse(time.RFC3339, p.FRPPortCheckedAt); err != nil {
			t.Errorf("frp_port_checked_at = %q is not RFC3339: %v", p.FRPPortCheckedAt, err)
		}
	})

	t.Run("require disabled by persisted value (K2)", func(t *testing.T) {
		h, d := setupFRP(t, "")
		defer d.Close()
		if err := d.SetSetting("require_frp_port_check", "false"); err != nil {
			t.Fatal(err)
		}

		code, p, _ := readinessProbe(t, h, http.MethodGet)
		if code != http.StatusOK {
			t.Fatalf("expected 200, got %d", code)
		}
		if p.RequireFRPPortCheck {
			t.Errorf("require_frp_port_check = true, want false (persisted 'false')")
		}
	})

	t.Run("non-frp provider reports no check (K3)", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		h.status.ExternalURL = "http://192.168.1.50:8080"
		if err := d.SetSetting("tunnel_provider", "cloudflared"); err != nil {
			t.Fatal(err)
		}

		code, p, _ := readinessProbe(t, h, http.MethodGet)
		if code != http.StatusOK {
			t.Fatalf("expected 200, got %d", code)
		}
		if p.TunnelProvider != "cloudflared" {
			t.Errorf("tunnel_provider = %q, want %q", p.TunnelProvider, "cloudflared")
		}
		if p.FRPPortAccessible {
			t.Errorf("frp_port_accessible = true for provider cloudflared, want false")
		}
		if p.FRPPortCheckedAt != "" {
			t.Errorf("frp_port_checked_at = %q for a non-frp provider, want empty", p.FRPPortCheckedAt)
		}
	})
}

// TestHandleReadinessForce locks the D-18-04 force contract: the 5s poll reads
// from the shared TTL cache, but GET /api/network/readiness?force=true bypasses
// it and re-dials; the forced result is then re-cached so the next poll does
// not re-dial.
func TestHandleReadinessForce(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.status.ExternalURL = "http://192.168.1.50:8080"
	if err := d.SetSetting("tunnel_provider", "frp"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("frp_server_addr", ln.Addr().String()); err != nil {
		t.Fatal(err)
	}

	dials := 0
	countingDial(t, &dials)

	probe := func(query string) readinessPayload {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/network/readiness"+query, nil)
		rec := httptest.NewRecorder()
		h.handleReadiness(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("readiness%s: expected 200, got %d (body: %s)", query, rec.Code, rec.Body.String())
		}
		var p readinessPayload
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatalf("invalid readiness JSON: %v", err)
		}
		return p
	}

	p1 := probe("")
	if dials != 1 {
		t.Errorf("dials after the first plain poll = %d, want 1", dials)
	}
	p2 := probe("")
	if dials != 1 {
		t.Errorf("dials after the second plain poll = %d, want 1 (cache hit)", dials)
	}
	if !p1.FRPPortAccessible || !p2.FRPPortAccessible {
		t.Errorf("expected Ok=true with the listener up, got p1=%v p2=%v", p1.FRPPortAccessible, p2.FRPPortAccessible)
	}

	// force=true re-dials even though the TTL has not elapsed.
	p3 := probe("?force=true")
	if dials != 2 {
		t.Errorf("dials after force=true = %d, want 2 (TTL bypassed)", dials)
	}
	if !p3.FRPPortAccessible {
		t.Errorf("expected frp_port_accessible=true on the forced probe (listener still up), got false")
	}

	// The forced result is re-cached: the next plain poll does not re-dial.
	p4 := probe("")
	if dials != 2 {
		t.Errorf("dials after the post-force plain poll = %d, want 2 (forced result cached)", dials)
	}
	if !p4.FRPPortAccessible {
		t.Errorf("expected cached frp_port_accessible=true, got false")
	}
}

// TestReadiness_CFCredentials (Test D, D-18-14 consumer contract for 18-03):
// GET /api/network/readiness exposes cf_credentials_valid / cf_credentials_error
// computed from the SAME validator that gates the save, so banner-time truth
// equals save-time truth.
func TestReadiness_CFCredentials(t *testing.T) {
	validSecret := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xAB}, 32))
	validJSON := fmt.Sprintf(`{
		"AccountTag": "699d98642c564d2e855e9661899b7252",
		"TunnelID": "c1744f8b-faa1-48a4-9e5c-02ac921467fa",
		"TunnelSecret": %q
	}`, validSecret)

	writeCreds := func(t *testing.T, content string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "credentials.json")
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	setupCF := func(t *testing.T, credsPath string) (*NetworkHandler, *db.Database) {
		t.Helper()
		d := newTestDB(t)
		h := newTestNetworkHandler(t, d)
		h.status.ExternalURL = "http://192.168.1.50:8080" // deterministic invite clause
		if err := d.SetSetting("tunnel_provider", "cloudflared"); err != nil {
			t.Fatal(err)
		}
		if err := d.SetSetting("tunnel_kind", "named"); err != nil {
			t.Fatal(err)
		}
		if credsPath != "" {
			if err := d.SetSetting("cf_credentials_file", credsPath); err != nil {
				t.Fatal(err)
			}
		}
		return h, d
	}

	t.Run("valid credentials file reports valid", func(t *testing.T) {
		h, d := setupCF(t, writeCreds(t, validJSON))
		defer d.Close()

		code, p, body := readinessProbe(t, h, http.MethodGet)
		if code != http.StatusOK {
			t.Fatalf("expected 200, got %d (body: %s)", code, body)
		}
		if !p.CFCredentialsValid {
			t.Errorf("cf_credentials_valid = false for a valid credentials.json, want true")
		}
		if p.CFCredentialsError != "" {
			t.Errorf("cf_credentials_error = %q for a valid file, want empty", p.CFCredentialsError)
		}
	})

	t.Run("invalid credentials file reports valid=false with Spanish error", func(t *testing.T) {
		h, d := setupCF(t, writeCreds(t, `{"AccountTag":"bad","TunnelID":"nope","TunnelSecret":"!!!"}`))
		defer d.Close()

		code, p, body := readinessProbe(t, h, http.MethodGet)
		if code != http.StatusOK {
			t.Fatalf("expected 200, got %d (body: %s)", code, body)
		}
		if p.CFCredentialsValid {
			t.Errorf("cf_credentials_valid = true for an invalid credentials.json, want false")
		}
		if !strings.Contains(p.CFCredentialsError, "credentials.json inválido") {
			t.Errorf("cf_credentials_error = %q, want a Spanish validator message", p.CFCredentialsError)
		}
	})

	t.Run("missing credentials file reports valid=false with read error", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "does-not-exist.json")
		h, d := setupCF(t, missing)
		defer d.Close()

		code, p, body := readinessProbe(t, h, http.MethodGet)
		if code != http.StatusOK {
			t.Fatalf("expected 200, got %d (body: %s)", code, body)
		}
		if p.CFCredentialsValid {
			t.Errorf("cf_credentials_valid = true for a missing credentials file, want false")
		}
		if !strings.Contains(p.CFCredentialsError, "no se puede leer") {
			t.Errorf("cf_credentials_error = %q, want the read-error message", p.CFCredentialsError)
		}
	})

	t.Run("quick tunnel configured reports valid=false with no error", func(t *testing.T) {
		// tunnel_kind=quick with no cf_credentials_file: nothing to validate.
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		h.status.ExternalURL = "http://192.168.1.50:8080"
		if err := d.SetSetting("tunnel_provider", "cloudflared"); err != nil {
			t.Fatal(err)
		}
		if err := d.SetSetting("tunnel_kind", "quick"); err != nil {
			t.Fatal(err)
		}

		code, p, body := readinessProbe(t, h, http.MethodGet)
		if code != http.StatusOK {
			t.Fatalf("expected 200, got %d (body: %s)", code, body)
		}
		if p.CFCredentialsValid {
			t.Errorf("cf_credentials_valid = true with no named tunnel, want false")
		}
		if p.CFCredentialsError != "" {
			t.Errorf("cf_credentials_error = %q with no named tunnel, want empty", p.CFCredentialsError)
		}
	})

	t.Run("non-cloudflared provider reports valid=false with no error", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)
		h.status.ExternalURL = "http://192.168.1.50:8080"
		if err := d.SetSetting("tunnel_provider", "frp"); err != nil {
			t.Fatal(err)
		}

		code, p, body := readinessProbe(t, h, http.MethodGet)
		if code != http.StatusOK {
			t.Fatalf("expected 200, got %d (body: %s)", code, body)
		}
		if p.CFCredentialsValid {
			t.Errorf("cf_credentials_valid = true for provider=frp, want false")
		}
		if p.CFCredentialsError != "" {
			t.Errorf("cf_credentials_error = %q for provider=frp, want empty", p.CFCredentialsError)
		}
	})
}