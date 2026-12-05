package server

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

func TestValidateHostname_CloudflaredIPRanges(t *testing.T) {
	// Test isCloudflareIP with known Cloudflare IPs
	testCases := []struct {
		ipStr string
		want  bool
	}{
		{"1.1.1.1", true},               // Cloudflare DNS
		{"173.245.48.1", true},          // In 173.245.48.0/20
		{"103.21.244.1", true},          // In 103.21.244.0/22
		{"104.16.0.1", true},            // In 104.16.0.0/13
		{"172.64.0.1", true},            // In 172.64.0.0/13
		{"198.41.128.1", true},          // In 198.41.128.0/17
		{"8.8.8.8", false},              // Google DNS
		{"192.168.1.1", false},          // Private
		{"10.0.0.1", false},             // Private
		{"2001:4860:4860::8888", false}, // Google IPv6
	}

	for _, tc := range testCases {
		ip := net.ParseIP(tc.ipStr)
		if ip == nil {
			t.Fatalf("failed to parse %s", tc.ipStr)
		}
		got := isCloudflareIP(ip)
		if got != tc.want {
			t.Errorf("isCloudflareIP(%s) = %v, want %v", tc.ipStr, got, tc.want)
		}
	}
}

func TestValidateHostname_isValidHostname(t *testing.T) {
	longLabel := strings.Repeat("a", 64)
	testCases := []struct {
		host string
		want bool
	}{
		{"example.com", true},
		{"sync.example.com", true},
		{"a.b.c.d.example.com", true},
		{"sub-domain.example.com", true},
		{"sub.domain-example.com", true},
		{"xn--example.com", true}, // IDN
		{"", false},
		{"invalid", false},                         // No TLD
		{"-example.com", false},                    // Starts with hyphen
		{"example-.com", false},                    // Ends with hyphen
		{".example.com", false},                    // Starts with dot
		{"example..com", false},                    // Double dot
		{strings.Repeat("a", 250) + ".com", false}, // Too long
		{"example.com.", true},                     // Trailing dot allowed
		{longLabel + ".com", false},                // Label too long (64 chars)
	}

	for _, tc := range testCases {
		got := isValidHostname(tc.host)
		if got != tc.want {
			t.Errorf("isValidHostname(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

func TestHandleValidateHostname_Endpoint(t *testing.T) {
	// Create a test database
	tmpDir := t.TempDir()
	database, err := db.New(tmpDir + "/test.db")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	h := NewNetworkHandler(tmpDir, 8080, database, []byte("test-secret"), nil, nil)
	defer h.Close()

	testCases := []struct {
		name                string
		query               string
		seed                map[string]string
		wantStatus          int
		wantValid           bool
		wantProviderMatch   bool
		checkDerived        bool
		wantDerivedHostname string
		wantDerivedResolves bool
		checkWarnings       bool
		checkFRPPort        bool
		wantFRPPort         bool
		wantWarningContains string
	}{
		{
			name:       "missing host param",
			query:      "?provider=cloudflared",
			wantStatus: http.StatusBadRequest,
			wantValid:  false,
		},
		{
			name:       "invalid provider",
			query:      "?host=example.com&provider=invalid",
			wantStatus: http.StatusBadRequest,
			wantValid:  false,
		},
		{
			name:                "invalid hostname format",
			query:               "?host=invalid&provider=cloudflared",
			wantStatus:          http.StatusOK,
			wantValid:           false,
			wantProviderMatch:   false,
			checkDerived:        true,
			wantDerivedHostname: "",
			wantDerivedResolves: false,
			checkWarnings:       true,
		},
		{
			name:                "cloudflared with assume_cloudflare=true",
			query:               "?host=sync.example.com&provider=cloudflared&assume_cloudflare=true",
			wantStatus:          http.StatusOK,
			wantValid:           false, // Will be false because DNS resolution fails in test env
			wantProviderMatch:   true,
			checkDerived:        true,
			wantDerivedHostname: "",
			wantDerivedResolves: false,
			checkWarnings:       true,
		},
		{
			name:              "frp with assume_frp=true",
			query:             "?host=sync.example.com&provider=frp&assume_frp=true",
			wantStatus:        http.StatusOK,
			wantValid:         false, // DNS resolution fails in test env
			wantProviderMatch: true,
			checkWarnings:     true,
		},
		{
			// D-18-01 (Test M): provider=frp with NO configured
			// frp_server_addr -> the save gate reports false explicitly (a
			// check that cannot run must not look fresh) plus the existing
			// "No hay frp_server_addr" warning.
			name:                "frp without frp_server_addr reports the check false",
			query:               "?host=sync.example.com&provider=frp",
			wantStatus:          http.StatusOK,
			wantValid:           false, // no addr -> no probe -> cannot validate
			wantProviderMatch:   false,
			checkWarnings:       true,
			checkFRPPort:        true,
			wantFRPPort:         false,
			wantWarningContains: "No hay frp_server_addr",
		},
		{
			name: "frp with derived subdomain check (GAP-2)",
			seed: map[string]string{
				"frp_server_addr": "frp.example.com:7000",
				"instance_id":     "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			},
			query:               "?host=sync.example.com&provider=frp",
			wantStatus:          http.StatusOK,
			wantValid:           false, // DNS resolution fails in test env
			wantProviderMatch:   false,
			checkDerived:        true,
			wantDerivedHostname: "usuario-espejosync-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.sync.example.com",
			wantDerivedResolves: false, // the derived name nowhere resolves in a test env
			checkWarnings:       true,  // includes the wildcard record action warning
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.seed {
				if err := database.SetSetting(k, v); err != nil {
					t.Fatalf("seed setting %s: %v", k, err)
				}
			}
			// 18-01 (D-18-02 / Pitfall 2): the endpoint now probes the
			// PERSISTED frp_server_addr control port. The GAP-2 case seeds an
			// external addr (frp.example.com:7000) purely for the
			// derived-hostname check — prime the cache so this test never
			// dials external hosts.
			if addr, ok := tc.seed["frp_server_addr"]; ok {
				host, port := splitFRPHostPort(addr)
				h.frpCheckCache[net.JoinHostPort(host, strconv.Itoa(port))] = frpCheckResult{
					Ok:        true,
					CheckedAt: time.Now(),
				}
			}
			req := httptest.NewRequest("GET", "/validate_hostname"+tc.query, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tc.wantStatus)
			}

			var resp ValidateHostnameResponse
			if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
				t.Fatalf("decode response: %v", err)
			}

			if resp.Valid != tc.wantValid {
				t.Errorf("valid = %v, want %v", resp.Valid, tc.wantValid)
			}
			if resp.ProviderMatch != tc.wantProviderMatch {
				t.Errorf("provider_match = %v, want %v", resp.ProviderMatch, tc.wantProviderMatch)
			}
			if tc.checkDerived {
				if resp.DerivedHostname != tc.wantDerivedHostname {
					t.Errorf("derived_hostname = %q, want %q", resp.DerivedHostname, tc.wantDerivedHostname)
				}
				if resp.DerivedResolves != tc.wantDerivedResolves {
					t.Errorf("derived_resolves = %v, want %v", resp.DerivedResolves, tc.wantDerivedResolves)
				}
			}
			if tc.checkWarnings && len(resp.Warnings) == 0 {
				t.Errorf("expected warnings, got none")
			}
			if tc.checkFRPPort {
				if resp.FRPPortAccessible == nil {
					t.Errorf("frp_port_accessible not set for provider=frp (want %v)", tc.wantFRPPort)
				} else if *resp.FRPPortAccessible != tc.wantFRPPort {
					t.Errorf("frp_port_accessible = %v, want %v (err: %q)", *resp.FRPPortAccessible, tc.wantFRPPort, resp.FRPPortError)
				}
			}
			if tc.wantWarningContains != "" {
				found := false
				for _, w := range resp.Warnings {
					if strings.Contains(w, tc.wantWarningContains) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected a warning containing %q, got %v", tc.wantWarningContains, resp.Warnings)
				}
			}
			expectAssumeCF := strings.Contains(tc.query, "assume_cloudflare=true")
			if resp.AssumeCloudflare != expectAssumeCF {
				t.Errorf("assume_cloudflare = %v, want %v", resp.AssumeCloudflare, expectAssumeCF)
			}
			expectAssumeFRP := strings.Contains(tc.query, "assume_frp=true")
			if resp.AssumeFRP != expectAssumeFRP {
				t.Errorf("assume_frp = %v, want %v", resp.AssumeFRP, expectAssumeFRP)
			}
		})
	}
}

func TestHandleUpdateTunnelConfig(t *testing.T) {
	testCases := []struct {
		name       string
		body       string
		wantStatus int
		checkKeys  []string          // keys that must be persisted non-empty
		wantEmpty  []string          // keys that must be empty/absent after the call
		wantValues map[string]string // exact persisted value
	}{
		{
			name:       "missing provider",
			body:       `{"hostname": "sync.example.com"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "cloudflared with hostname",
			body:       `{"provider": "cloudflared", "hostname": "sync.example.com"}`,
			wantStatus: http.StatusOK,
			checkKeys:  []string{"tunnel_provider", "tunnel_hostname"},
		},
		{
			name:       "frp with hostname maps to frp_subdomain_host",
			body:       `{"provider": "frp", "hostname": "sync.example.com", "frp_server_addr": "frp.example.com:7000", "frp_token": "secret"}`,
			wantStatus: http.StatusOK,
			checkKeys:  []string{"tunnel_provider", "tunnel_hostname", "frp_subdomain_host", "frp_server_addr", "frp_token"},
			wantEmpty:  []string{"frp_vhost"},
			wantValues: map[string]string{
				"tunnel_hostname":    "sync.example.com",
				"frp_subdomain_host": "sync.example.com",
			},
		},
		{
			// GAP-2 (16-03): legacy clients may still POST `vhost`; the handler
			// accepts it but must not regenerate frp_vhost nor derive anything
			// from it (frp routing uses frp_subdomain_host only).
			name:       "frp with legacy vhost only is ignored",
			body:       `{"provider": "frp", "frp_server_addr": "frp.example.com:7000", "frp_token": "secret", "vhost": "sync.example.com"}`,
			wantStatus: http.StatusOK,
			checkKeys:  []string{"tunnel_provider", "frp_server_addr", "frp_token"},
			wantEmpty:  []string{"frp_vhost", "frp_subdomain_host", "tunnel_hostname"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Fresh DB per subtest: each case asserts persistence starting from
			// a clean settings table (no cross-case contamination).
			tmpDir := t.TempDir()
			database, err := db.New(tmpDir + "/test.db")
			if err != nil {
				t.Fatalf("open db: %v", err)
			}
			defer database.Close()

			h := NewNetworkHandler(tmpDir, 8080, database, []byte("test-secret"), nil, nil)
			defer h.Close()

			req := httptest.NewRequest("POST", "/api/network?action=update_config", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d, body: %s", w.Code, tc.wantStatus, w.Body.String())
			}

			if tc.wantStatus == http.StatusOK {
				var resp map[string]interface{}
				if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if resp["message"] != "Configuración guardada" {
					t.Errorf("unexpected message: %v", resp["message"])
				}

				// Verify settings were persisted
				for _, key := range tc.checkKeys {
					val, err := database.GetSetting(key)
					if err != nil || val == "" {
						t.Errorf("setting %s not persisted: %v", key, err)
					}
				}
				for _, key := range tc.wantEmpty {
					val, _ := database.GetSetting(key)
					if val != "" {
						t.Errorf("setting %s = %q, want empty", key, val)
					}
				}
				for key, want := range tc.wantValues {
					val, err := database.GetSetting(key)
					if err != nil || val != want {
						t.Errorf("setting %s = %q (err %v), want %q", key, val, err, want)
					}
				}
			}
		})
	}
}

// TestHandleUpdateTunnelConfigCacheInvalidation locks D-18-04: changing the
// persisted frp_server_addr must empty the FRP port-check cache so stale
// results (computed for the old addr) never leak into the readiness poll or
// the next save gate.
func TestHandleUpdateTunnelConfigCacheInvalidation(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.New(tmpDir + "/test.db")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	h := NewNetworkHandler(tmpDir, 8080, database, []byte("test-secret"), nil, nil)
	defer h.Close()

	// Seed the cache as if probes already ran against the OLD addr.
	h.frpCheckCache["frp.example.com:7000"] = frpCheckResult{Ok: true, CheckedAt: time.Now()}
	h.frpCheckCache["old.example.com:7000"] = frpCheckResult{Ok: false, CheckedAt: time.Now()}

	body := `{"provider": "frp", "hostname": "sync.example.com", "frp_server_addr": "new.example.com:7000", "frp_token": "secret"}`
	req := httptest.NewRequest("POST", "/api/network?action=update_config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", w.Code, w.Body.String())
	}
	if len(h.frpCheckCache) != 0 {
		t.Errorf("frpCheckCache not invalidated after frp_server_addr change: %d entries remain", len(h.frpCheckCache))
	}
}

// TestHandleUpdateTunnelConfigPersistRequireCheck locks the require_frp_port_check
// persistence contract (D-18-16): explicit false -> "false", explicit true ->
// "true", absent -> the stored value is left untouched.
func TestHandleUpdateTunnelConfigPersistRequireCheck(t *testing.T) {
	post := func(t *testing.T, h *NetworkHandler, body string) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/network?action=update_config", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body: %s", w.Code, w.Body.String())
		}
	}
	get := func(t *testing.T, h *NetworkHandler) string {
		t.Helper()
		v, err := h.database.GetSetting("require_frp_port_check")
		if err != nil {
			t.Fatalf("GetSetting(require_frp_port_check): %v", err)
		}
		return v
	}

	tmpDir := t.TempDir()
	database, err := db.New(tmpDir + "/test.db")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()
	h := NewNetworkHandler(tmpDir, 8080, database, []byte("test-secret"), nil, nil)
	defer h.Close()

	post(t, h, `{"provider": "frp", "frp_server_addr": "frp.example.com:7000", "frp_token": "secret", "require_frp_port_check": false}`)
	if v := get(t, h); v != "false" {
		t.Errorf("require_frp_port_check = %q after explicit false, want %q", v, "false")
	}

	post(t, h, `{"provider": "frp", "frp_server_addr": "frp.example.com:7000", "frp_token": "secret", "require_frp_port_check": true}`)
	if v := get(t, h); v != "true" {
		t.Errorf("require_frp_port_check = %q after explicit true, want %q", v, "true")
	}

	// Absent field -> not rewritten (must stay "true").
	post(t, h, `{"provider": "frp", "frp_server_addr": "frp.example.com:7000", "frp_token": "secret"}`)
	if v := get(t, h); v != "true" {
		t.Errorf("require_frp_port_check = %q after absent field, want stored value untouched (%q)", v, "true")
	}
}

// TestHandleClearHostname locks the OQ-12 contract: POST /api/network?action=clear_hostname
// releases the configured hostname so the D-16-10 domain_configured readiness
// chip flips to false without the frontend re-deriving anything.
// - tunnel_hostname and frp_vhost are ALWAYS cleared (idempotent).
// - frp_subdomain_host is cleared ONLY when tunnel_provider == "frp" (the BYO-frp
//   residue of 16-03); for cloudflared it must stay untouched (its named-tunnel
//   config has its own clear_named_tunnel).
// - The response echoes the re-read tunnel_hostname ("" after clear) and the
//   readiness probe must expose the empty value (D-16-10 derivation source).
func TestHandleClearHostname(t *testing.T) {
	testCases := []struct {
		name             string
		seedProvider     string
		seedHostname     string
		seedVhost        string
		seedSubdomain    string
		wantSubdomainNow string // frp_subdomain_host after the call
	}{
		{
			name:             "frp clears subdomain_host residue",
			seedProvider:     "frp",
			seedHostname:     "movie.dpdns.org",
			seedVhost:        "movie.dpdns.org",
			seedSubdomain:    "movie.dpdns.org",
			wantSubdomainNow: "",
		},
		{
			name:             "cloudflared keeps named-tunnel territory",
			seedProvider:     "cloudflared",
			seedHostname:     "sync.example.com",
			seedVhost:        "sync.example.com",
			seedSubdomain:    "keep.dpdns.org",
			wantSubdomainNow: "keep.dpdns.org",
		},
		{
			name:             "idempotent when nothing set",
			seedProvider:     "",
			seedHostname:     "",
			seedVhost:        "",
			seedSubdomain:    "",
			wantSubdomainNow: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDB(t)
			defer d.Close()
			h := newTestNetworkHandler(t, d)

			if tc.seedProvider != "" {
				if err := d.SetSetting("tunnel_provider", tc.seedProvider); err != nil {
					t.Fatalf("seed provider: %v", err)
				}
			}
			if tc.seedHostname != "" {
				if err := d.SetSetting("tunnel_hostname", tc.seedHostname); err != nil {
					t.Fatalf("seed hostname: %v", err)
				}
			}
			if tc.seedVhost != "" {
				if err := d.SetSetting("frp_vhost", tc.seedVhost); err != nil {
					t.Fatalf("seed vhost: %v", err)
				}
			}
			if tc.seedSubdomain != "" {
				if err := d.SetSetting("frp_subdomain_host", tc.seedSubdomain); err != nil {
					t.Fatalf("seed subdomain: %v", err)
				}
			}

			req := httptest.NewRequest("POST", "/api/network?action=clear_hostname", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body.String())
			}

			var resp map[string]interface{}
			if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if resp["message"] != "Hostname liberado" {
				t.Errorf("unexpected message: %v", resp["message"])
			}
			if th, _ := resp["tunnel_hostname"].(string); th != "" {
				t.Errorf("response tunnel_hostname = %q, want empty", th)
			}

			// Persisted state: tunnel_hostname + frp_vhost always empty,
			// frp_subdomain_host per the provider contract.
			for _, key := range []string{"tunnel_hostname", "frp_vhost"} {
				val, err := d.GetSetting(key)
				if err != nil || val != "" {
					t.Errorf("setting %s = %q (err %v), want empty", key, val, err)
				}
			}
			sub, _ := d.GetSetting("frp_subdomain_host")
			if sub != tc.wantSubdomainNow {
				t.Errorf("frp_subdomain_host = %q, want %q", sub, tc.wantSubdomainNow)
			}

			// D-16-10 regression: the readiness payload must expose the empty
			// tunnel_hostname (domain_configured derivation source, UI-side).
			_, p, _ := readinessProbe(t, h, http.MethodGet)
			if p.TunnelHostname != "" {
				t.Errorf("readiness tunnel_hostname = %q, want empty", p.TunnelHostname)
			}
		})
	}
}

// TestSuggestedHostnamePattern locks the D-16-02 contract: the GET /api/network
// payload derives the suggested free subdomain on the backend as
// "usuario-espejosync-<instanceID>" (32 hex chars), reusing the FRP identity
// pattern (deriveFRPSubdomain) — the frontend must never re-derive it.
func TestSuggestedHostnamePattern(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	req := httptest.NewRequest("GET", "/api/network", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	// (a) suggested_hostname not empty
	suggested, ok := resp["suggested_hostname"].(string)
	if !ok || suggested == "" {
		t.Fatalf("suggested_hostname missing or empty in response: %v", resp)
	}

	// (b) prefix usuario-espejosync-
	if !strings.HasPrefix(suggested, "usuario-espejosync-") {
		t.Errorf("suggested_hostname = %q, want prefix %q", suggested, "usuario-espejosync-")
	}

	// (c) instance_id from payload is 32 hex and the suggested name ends with it
	instanceID, ok := resp["instance_id"].(string)
	if !ok || instanceID == "" {
		t.Fatalf("instance_id missing or empty in response: %v", resp)
	}
	hex32 := regexp.MustCompile(`^[0-9a-f]{32}$`)
	if !hex32.MatchString(instanceID) {
		t.Errorf("instance_id = %q, want 32 lowercase hex chars", instanceID)
	}
	if !strings.HasSuffix(suggested, instanceID) {
		t.Errorf("suggested_hostname = %q, want suffix %q", suggested, instanceID)
	}
	if want := "usuario-espejosync-" + instanceID; suggested != want {
		t.Errorf("suggested_hostname = %q, want exact %q", suggested, want)
	}
}

// TestValidateHostname_ReadOnlyDNSPolicy locks GAP-3 (anti-SSRF). RESEARCH
// §Key finding 3 and §Anti-Patterns ("Connecting to the resolved IPs from the
// server") are explicit: /api/network/validate_hostname is strictly read-only
// DNS (net.LookupIP / net.LookupCNAME) and must NEVER connect to the IPs it
// resolves — a connect would turn the endpoint into an SSRF/port-scan
// primitive behind the gate cookie. The test swaps net.DefaultResolver for a
// hermetic fake that (a) answers every query with 127.0.0.1 ("the validated
// host") and (b) records every dial destination. The ONLY connection the
// endpoint's DNS machinery is allowed to make is the fake resolver's own loop
// (the test responder). If someone later adds a net.Dial/http.Get/port probe
// toward the resolved IPs, the recorded dials hit 127.0.0.1 on a service port
// and this test turns red. Do NOT "optimize" the resolver swap away.
func TestValidateHostname_ReadOnlyDNSPolicy(t *testing.T) {
	// (a) hermetic fake DNS responder: answers every A query with 127.0.0.1,
	// no answers for other types. Fully loopback; works offline on any OS.
	responderAddr, stopResponder := newLoopbackDNSResponder(t)
	defer stopResponder()

	// (b) recorder resolver: routes every lookup to the test responder and
	// records the actual dialed destination.
	var mu sync.Mutex
	var dialed []string
	fakeResolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			mu.Lock()
			dialed = append(dialed, responderAddr)
			mu.Unlock()
			// Our responder is a UDP socket; the pure-Go resolver only asks
			// for TCP after a truncated response, which never happens here.
			return net.Dial("udp", responderAddr)
		},
	}
	prev := net.DefaultResolver
	net.DefaultResolver = fakeResolver
	defer func() { net.DefaultResolver = prev }()

	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	req := httptest.NewRequest("GET", "/validate_hostname?host=validado.por.prueba&provider=cloudflared", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	var resp ValidateHostnameResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	// The fake answers must have flowed through the whole pipeline: 127.0.0.1
	// is deliberately NOT a Cloudflare IP, so valid=false proves the resolved
	// set reached the provider-match logic (nothing was short-circuited).
	if len(resp.IPs) != 1 || resp.IPs[0] != "127.0.0.1" {
		t.Fatalf("ips = %v, want [127.0.0.1] (fake resolver answer must flow through)", resp.IPs)
	}
	if resp.Valid {
		t.Error("valid = true, want false: 127.0.0.1 must fail the Cloudflare IP check (proves the resolved IPs reached the match logic)")
	}

	// (c) assertion: no dial may target the validated host on a service port.
	// Only the fake resolver's own loop (the test responder's port) may
	// appear in the recorded dials.
	_, respPortStr, err := net.SplitHostPort(responderAddr)
	if err != nil {
		t.Fatalf("responder addr %q: %v", responderAddr, err)
	}
	respPort, err := strconv.Atoi(respPortStr)
	if err != nil {
		t.Fatalf("responder port %q: %v", respPortStr, err)
	}
	if len(dialed) == 0 {
		t.Fatal("no resolver dial recorded — the DNS path was not exercised; the anti-SSRF lock is vacuous")
	}
	for _, addr := range dialed {
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			t.Errorf("recorded dial %q is not host:port", addr)
			continue
		}
		port, err := strconv.Atoi(portStr)
		if err != nil {
			t.Errorf("recorded dial %q has non-numeric port", addr)
			continue
		}
		ip := net.ParseIP(host)
		if ip != nil && ip.IsLoopback() && port != respPort {
			t.Errorf("validate_hostname dialed loopback service address %s — connecting to the IPs it resolves is an SSRF primitive (GAP-3); only the fake resolver loop 127.0.0.1:%d may be dialed", addr, respPort)
		}
	}
}

// newLoopbackDNSResponder starts a minimal UDP DNS responder on 127.0.0.1 that
// answers every A query with 127.0.0.1 and returns NOERROR with zero answers
// for everything else (AAAA, CNAME, ...). It returns the responder address
// ("127.0.0.1:port") and a stop function. Used only as the fake resolver's own
// loop in the anti-SSRF test; never touches a real DNS server.
func newLoopbackDNSResponder(t *testing.T) (addr string, stop func()) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("fake DNS responder: %v", err)
	}
	addr = pc.LocalAddr().String()
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		buf := make([]byte, 512)
		for {
			select {
			case <-done:
				return
			default:
			}
			pc.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
			n, raddr, err := pc.ReadFrom(buf)
			if err != nil {
				continue // timeout or socket closed
			}
			if n < 12 {
				continue
			}
			qid := binary.BigEndian.Uint16(buf[0:2])
			qdcount := binary.BigEndian.Uint16(buf[4:6])
			if qdcount == 0 {
				continue
			}
			qtype, qEnd, ok := parseDNSQuestion(buf, n)
			if !ok {
				continue
			}
			var pkt []byte
			if qtype == 1 { // A
				pkt = buildDNSResponse(buf, qEnd, qid, net.ParseIP("127.0.0.1").To4())
			} else {
				pkt = buildDNSResponse(buf, qEnd, qid, nil)
			}
			pc.WriteTo(pkt, raddr)
		}
	}()
	stop = func() {
		close(done)
		pc.Close()
		wg.Wait()
	}
	return addr, stop
}

// parseDNSQuestion walks the question section of a DNS query and returns the
// first question's qtype and the offset just past the question section.
func parseDNSQuestion(buf []byte, n int) (qtype uint16, qEnd int, ok bool) {
	off := 12
	for off < n {
		l := int(buf[off])
		if l == 0 {
			off++
			break
		}
		off += 1 + l
	}
	if off+4 > n {
		return 0, off, false
	}
	qtype = binary.BigEndian.Uint16(buf[off : off+2])
	return qtype, off + 4, true
}

// buildDNSResponse renders a minimal DNS response: echoes the query's question
// and, when aIP is non-nil, answers with a single A record for aIP (AAAA and
// other types get NOERROR with zero answers).
func buildDNSResponse(query []byte, qEnd int, qid uint16, aIP net.IP) []byte {
	resp := make([]byte, 0, qEnd+16)
	resp = append(resp, byte(qid>>8), byte(qid))
	resp = append(resp, 0x81, 0x80) // flags: QR | RD | RA, NOERROR
	answers := 0
	if aIP != nil {
		answers = 1
	}
	resp = append(resp, 0x00, 0x01) // QDCOUNT = 1
	resp = append(resp, 0x00, byte(answers))
	resp = append(resp, 0x00, 0x00, 0x00, 0x00) // NSCOUNT = ARCOUNT = 0
	resp = append(resp, query[12:qEnd]...)      // echo the question verbatim
	if aIP != nil {
		resp = append(resp, 0xC0, 0x0C)             // NAME: pointer to offset 12 (question name)
		resp = append(resp, 0x00, 0x01)             // TYPE = A
		resp = append(resp, 0x00, 0x01)             // CLASS = IN
		resp = append(resp, 0x00, 0x00, 0x00, 0x00) // TTL = 0
		resp = append(resp, 0x00, 0x04)             // RDLENGTH = 4
		resp = append(resp, aIP...)
	}
	return resp
}

// TestHostnameExpiry tests the evaluateHostnameExpiry helper function (16-05).
// Cases: no date (false,false); expires in 121 days (false,false); in 120 days
// (true,false); in 1 day (true,false); yesterday (false,true).
func TestHostnameExpiry(t *testing.T) {
	baseTime := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	testCases := []struct {
		name          string
		expiresAtStr  string
		wantExpiring  bool
		wantExpired   bool
	}{
		{
			name:         "empty date",
			expiresAtStr: "",
			wantExpiring: false,
			wantExpired:  false,
		},
		{
			name:         "expires in 121 days (outside window)",
			expiresAtStr: baseTime.AddDate(0, 0, 121).Format(time.RFC3339),
			wantExpiring: false,
			wantExpired:  false,
		},
		{
			name:         "expires in exactly 120 days (boundary, expiring)",
			expiresAtStr: baseTime.AddDate(0, 0, 120).Format(time.RFC3339),
			wantExpiring: true,
			wantExpired:  false,
		},
		{
			name:         "expires in 1 day (expiring)",
			expiresAtStr: baseTime.AddDate(0, 0, 1).Format(time.RFC3339),
			wantExpiring: true,
			wantExpired:  false,
		},
		{
			name:         "expired yesterday",
			expiresAtStr: baseTime.AddDate(0, 0, -1).Format(time.RFC3339),
			wantExpiring: false,
			wantExpired:  true,
		},
		{
			name:         "expired today (same day, boundary)",
			expiresAtStr: baseTime.Format(time.RFC3339),
			wantExpiring: false,
			wantExpired:  true,
		},
		{
			name:         "invalid date format (fail-safe)",
			expiresAtStr: "not-a-date",
			wantExpiring: false,
			wantExpired:  false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			expiring, expired := evaluateHostnameExpiry(baseTime, tc.expiresAtStr)
			if expiring != tc.wantExpiring {
				t.Errorf("expiring = %v, want %v", expiring, tc.wantExpiring)
			}
			if expired != tc.wantExpired {
				t.Errorf("expired = %v, want %v", expired, tc.wantExpired)
			}
		})
	}
}

// TestHandleUpdateTunnelConfig_ExpiryDate tests the expires_at field handling
// in handleUpdateTunnelConfig (16-05).
func TestHandleUpdateTunnelConfig_ExpiryDate(t *testing.T) {
	testCases := []struct {
		name       string
		body       string
		wantStatus int
		wantExpiry string // expected persisted value (empty if should be cleared)
		wantError  bool
	}{
		{
			name:       "valid RFC3339 expiry date",
			body:       `{"provider": "cloudflared", "hostname": "sync.example.com", "expires_at": "2026-12-31T23:59:59Z"}`,
			wantStatus: http.StatusOK,
			wantExpiry: "2026-12-31T23:59:59Z",
			wantError:  false,
		},
		{
			name:       "valid YYYY-MM-DD expiry date",
			body:       `{"provider": "cloudflared", "hostname": "sync.example.com", "expires_at": "2026-12-31"}`,
			wantStatus: http.StatusOK,
			wantExpiry: "2026-12-31T23:59:59Z", // normalized to end of day UTC
			wantError:  false,
		},
		{
			name:       "empty expiry date clears the setting",
			body:       `{"provider": "cloudflared", "hostname": "sync.example.com", "expires_at": ""}`,
			wantStatus: http.StatusOK,
			wantExpiry: "",
			wantError:  false,
		},
		{
			name:       "invalid expiry date format returns 400",
			body:       `{"provider": "cloudflared", "hostname": "sync.example.com", "expires_at": "invalid-date"}`,
			wantStatus: http.StatusBadRequest,
			wantExpiry: "", // not persisted
			wantError:  true,
		},
		{
			name:       "missing expires_at field does not touch the setting",
			body:       `{"provider": "cloudflared", "hostname": "sync.example.com"}`,
			wantStatus: http.StatusOK,
			wantExpiry: "unchanged", // we seed a value first and expect it to remain
			wantError:  false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			database, err := db.New(tmpDir + "/test.db")
			if err != nil {
				t.Fatalf("open db: %v", err)
			}
			defer database.Close()

			// Seed an expiry date for the "missing field" case
			if tc.wantExpiry == "unchanged" {
				if err := database.SetSetting("tunnel_hostname_expires_at", "2026-01-01T00:00:00Z"); err != nil {
					t.Fatalf("seed expiry: %v", err)
				}
			}

			h := NewNetworkHandler(tmpDir, 8080, database, []byte("test-secret"), nil, nil)
			defer h.Close()

			req := httptest.NewRequest("POST", "/api/network?action=update_config", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d, body: %s", w.Code, tc.wantStatus, w.Body.String())
				return
			}

			if tc.wantStatus == http.StatusOK {
				var resp map[string]interface{}
				if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if resp["message"] != "Configuración guardada" {
					t.Errorf("unexpected message: %v", resp["message"])
				}

				// Verify expiry date was persisted correctly
				val, err := database.GetSetting("tunnel_hostname_expires_at")
				if tc.wantExpiry == "unchanged" {
					if err != nil || val != "2026-01-01T00:00:00Z" {
						t.Errorf("setting tunnel_hostname_expires_at = %q (err %v), want unchanged 2026-01-01T00:00:00Z", val, err)
					}
				} else if err != nil {
					if tc.wantExpiry != "" {
						t.Errorf("setting tunnel_hostname_expires_at not found: %v", err)
					}
				} else if val != tc.wantExpiry {
					t.Errorf("setting tunnel_hostname_expires_at = %q, want %q", val, tc.wantExpiry)
				}
			}
		})
	}
}

// TestCloudflaredBinEndpoint verifies GET /api/network/cloudflared_bin
// extracts (or reuses) the embedded cloudflared.exe and returns its real path.
// The wizard relies on this to give copy-paste commands — no manual binary
// download is ever needed (UAT finding: the Cloudflare-site installer hung).
func TestCloudflaredBinEndpoint(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	// Use the real mux path (Go 1.22+ ServeMux does not strip the
	// /api/network prefix for subtree patterns) to catch dispatch regressions:
	// the handler must recognize it with the prefix intact.
	req := httptest.NewRequest("GET", "/api/network/cloudflared_bin", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cloudflared_bin: want 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Path == "" {
		t.Error("cloudflared_bin returned an empty path")
	}
	if !strings.HasSuffix(resp.Path, "espejosync-cloudflared.exe") {
		t.Errorf("cloudflared_bin path = %q, want ...espejosync-cloudflared.exe", resp.Path)
	}
	fi, err := os.Stat(resp.Path)
	if err != nil {
		t.Fatalf("extracted binary not found on disk: %v", err)
	}
	if fi.Size() == 0 {
		t.Error("extracted binary has size 0")
	}
}

// TestNetworkPrefixDispatchThroughMux is the UAT regression for the Go 1.22+
// ServeMux behavior: mux.Handle("/api/network/", h) does NOT strip the prefix,
// so NetworkHandler.ServeHTTP must match its sub-GET paths with the prefix
// intact (e.g. "/api/network/validate_hostname" and "/api/network/cloudflared_bin").
// Before the fix both silently fell through to handleStatus (the wizard then
// showed "No se pudo resolver el binario integrado de cloudflared").
func TestNetworkPrefixDispatchThroughMux(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	mux := http.NewServeMux()
	mux.Handle("/api/network/", h)

	// cloudflared_bin must NOT fall to handleStatus (which returns no "path").
	req := httptest.NewRequest("GET", "/api/network/cloudflared_bin", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cloudflared_bin via real mux: want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"error"`) && !strings.Contains(rec.Body.String(), `"path"`) {
		t.Errorf("cloudflared_bin via real mux fell to handleStatus: %s", rec.Body.String())
	}

	// validate_hostname must reach the DNS-validation handler, not handleStatus
	// (which would not include the "provider"-specific outcome we assert on).
	req2 := httptest.NewRequest("GET", "/api/network/validate_hostname?host=valida.via.mux&provider=cloudflared", nil)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("validate_hostname via real mux: want 200, got %d: %s", rec2.Code, rec2.Body.String())
	}
	var resp2 struct {
		Valid         bool     `json:"valid"`
		ProviderMatch bool     `json:"provider_match"`
		IPs           []string `json:"ips"`
		Warnings      []string `json:"warnings"`
	}
	if err := json.NewDecoder(rec2.Body).Decode(&resp2); err != nil {
		t.Fatalf("validate_hostname via real mux did not return the validation JSON (fell to handleStatus?): %v / %s", err, rec2.Body.String())
	}
	if len(resp2.Warnings) == 0 && len(resp2.IPs) == 0 {
		t.Errorf("validate_hostname via real mux response has no validation fields: %s", rec2.Body.String())
	}
}

// TestCloudflaredStateEndpointDispatch ensures /api/network/cloudflared_state
// reaches the new handler (not handleStatus) and reports the environment the
// wizard needs: embedded binary path, credentials dir, cert existence.
func TestCloudflaredStateEndpointDispatch(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	mux := http.NewServeMux()
	mux.Handle("/api/network/", h)

	req := httptest.NewRequest("GET", "/api/network/cloudflared_state", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cloudflared_state: want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		BinPath        string `json:"bin_path"`
		CredentialsDir string `json:"credentials_dir"`
		CertExists     bool   `json:"cert_exists"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("cloudflared_state did not return the wizard JSON (fell to handleStatus?): %v / %s", err, rec.Body.String())
	}
	if !strings.HasSuffix(resp.BinPath, "espejosync-cloudflared.exe") {
		t.Errorf("cloudflared_state bin_path = %q", resp.BinPath)
	}
	if resp.CredentialsDir == "" {
		t.Error("cloudflared_state credentials_dir is empty")
	}
}

// TestCloudflaredRunValidation covers the guard rails of /cloudflared_run
// without executing the real binary: bad actions, invalid tunnel names, and the
// cert.pem gate for the route action (safe to probe in a temp home dir).
func TestCloudflaredRunValidation(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)

	t.Setenv("USERPROFILE", t.TempDir())

	post := func(body string) (int, map[string]any) {
		req := httptest.NewRequest("POST", "/api/network/cloudflared_run", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}

	if code, m := post(`{"action":"explode"}`); code != http.StatusBadRequest {
		t.Fatalf("bad action: want 400, got %d: %s", code, m)
	}
	if code, _ := post(`{"action":"create","name":"-evil-"}`); code != http.StatusBadRequest {
		t.Fatalf("invalid tunnel name: want 400, got %d", code)
	}
	if code, m := post(`{"action":"route","name":"mi-tunel","hostname":"sync.dominio.com"}`); code != http.StatusBadRequest {
		t.Fatalf("route without cert.pem: want 400, got %d: %s", code, m)
	} else if msg, _ := m["error"].(string); !strings.Contains(msg, "autoriza") {
		t.Errorf("route gate error = %q, want mention of certificado/authoriza", msg)
	}
	if code, _ := post(`{"action":"route","name":"mi-tunel","hostname":"no-es-hostname"}`); code != http.StatusBadRequest {
		t.Fatalf("invalid hostname for route: want 400, got %d", code)
	}
}

// TestAuthorityGrantCarriesNoHubIdentity replaces the removed handshake-payload
// test with the same D-14 coverage on the one artifact that survives: the
// authority-signed invitation token. The hub's own DID, URL and IP must never
// leak, and there is no parallel delegation field to address a second surface.
func TestAuthorityGrantCarriesNoHubIdentity(t *testing.T) {
	owner, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	token, err := GenerateAuthorityJoinToken([]byte("authority-only-secret"), owner,
		"http://authority.test:9091", "http://custodian.test:9091", "sin-hub", 42, "/", "rw",
		"did_ed25519_collaborator", time.Now().Add(time.Hour), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil {
		t.Fatalf("token is not a self-verifiable authority grant: %v", err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token segments = %d, want 3", len(parts))
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"hub_did", "hub_url", "hub_ip", "delegation"} {
		if strings.Contains(string(raw), forbidden) {
			t.Errorf("authority grant mentions %q: %s", forbidden, raw)
		}
	}
	if claims.Issuer != owner.UserID {
		t.Errorf("issuer = %q, want %q", claims.Issuer, owner.UserID)
	}
	if claims.CustodianURL != "http://custodian.test:9091" {
		t.Errorf("custodian_url = %q, want the signed custodian address", claims.CustodianURL)
	}
}

// TestAuthorityGrantVerifierRejectsTamperedAndExpired pins the holder-side
// verifier used by the custodian and the sleeping collaborator: no join_secret
// is needed, but a changed signature or a past expiry is still refused.
func TestAuthorityGrantVerifierRejectsTamperedAndExpired(t *testing.T) {
	owner, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().Add(time.Hour)
	valid, err := GenerateAuthorityJoinToken([]byte("authority-only-secret"), owner,
		"http://authority.test:9091", "http://custodian.test:9091", "verifier", 43, "/", "rw",
		"did_ed25519_collaborator", expiry, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if claims, err := ValidateJoinTokenByDID(valid); err != nil || claims == nil || claims.ProjectID != 43 {
		t.Fatalf("valid grant not accepted: %v", err)
	}

	// An HMAC-only link is an awake-path credential, not a deferred grant.
	hmacOnly, err := GenerateJoinToken([]byte("authority-only-secret"), "http://authority.test:9091",
		"verifier", 43, "/", "rw", expiry, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateJoinTokenByDID(hmacOnly); err == nil {
		t.Error("HMAC-only link must not be accepted as an offline grant")
	}
	parts := strings.Split(valid, ".")
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	sig[0] ^= 0x01 // flip a real signature byte, not an unused base64 bit
	tampered := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(sig)
	if _, err := ValidateJoinTokenByDID(tampered); err == nil {
		t.Error("tampered authority signature must be rejected")
	}
	expired, err := GenerateAuthorityJoinToken([]byte("authority-only-secret"), owner,
		"http://authority.test:9091", "http://custodian.test:9091", "verifier", 43, "/", "rw",
		"did_ed25519_collaborator", time.Now().Add(-time.Minute), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateJoinTokenByDID(expired); err == nil {
		t.Error("expired authority grant must be rejected")
	}
	wrongAudience, err := GenerateAuthorityJoinToken([]byte("authority-only-secret"), owner,
		"http://authority.test:9091", "http://custodian.test:9091", "verifier", 43, "/", "rw",
		"did_ed25519_someone_else", expiry, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ValidateJoinTokenByDID(wrongAudience)
	if err != nil || claims == nil || claims.Audience == "did_ed25519_collaborator" {
		t.Errorf("wrong-audience grant = %+v (err %v), want a different addressed DID", claims, err)
	}
}
