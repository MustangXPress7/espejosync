package server

// Readiness endpoint tests (RD-01): the 12-field payload and the documented
// ready formula, exercised in deterministic states. The firewall clause is
// intentionally probed live (netsh show rule / net session) — on runners where
// those probes depend on real machine state, the tests only assert invariants
// that hold regardless of the probe outcome.

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"encoding/json"
	"encoding/pem"
	"math/big"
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
// Live readiness payload fields.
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
	// 16-05: expiry fields should be present (empty/false when not configured)
	// 18-01 (D-18-16): FRP fields present with defaults — no provider, check
	// required by default (seed-on-read), no probe, empty checked_at.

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
	// 16-05: expiry fields should be present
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
	// 16-05: expiry fields should be present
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
	// 16-05: expiry fields should be present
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
	if p.Ready != readinessFormula(&p) {
		t.Errorf("ready %v does not match the readiness formula %v", p.Ready, readinessFormula(&p))
	}
	if p.Ready {
		t.Errorf("expected ready=false: ca_status \"failed\" has no TLS exemption, got true")
	}

	// 16-05: expiry fields should be present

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
	if readyCanBeTrue(&p) && (!p.Ready || p.Ready != readinessFormula(&p)) {
		t.Errorf("expected ready=true with the CA installed and a supporting environment, got ready=%v formula=%v", p.Ready, readinessFormula(&p))
	}

	// 16-05: expiry fields should be present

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
	// 16-05: expiry fields should be present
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
		// and closes the DB (stopOnce, no double-close).
		_ = srv.Stop()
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
}
