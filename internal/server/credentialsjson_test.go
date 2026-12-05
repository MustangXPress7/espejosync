package server

// Cloudflare credentials.json validation tests (D-18-05 / D-18-07): the
// backend validator accepts the real cloudflared credentials file shape
// (AccountTag / TunnelID / TunnelSecret, with optional UTF-8 BOM) and rejects
// malformed content with actionable Spanish errors. Tests A-C from plan 18-02.

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testCredentialsJSON returns a real-shaped credentials.json (capitalized keys
// as Cloudflare emits them) with a valid 32-byte secret.
func testCredentialsJSON() string {
	secret := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xAB}, 32))
	return fmt.Sprintf(`{
		"AccountTag": "699d98642c564d2e855e9661899b7252",
		"TunnelID": "c1744f8b-faa1-48a4-9e5c-02ac921467fa",
		"TunnelSecret": %q
	}`, secret)
}

// TestValidateCredentialsJSON_Valid (Test A): a real-shaped credentials.json
// validates and returns the tunnel_id; the SAME bytes prefixed with the UTF-8
// BOM (EF BB BF) also validate and return the same tunnelID.
func TestValidateCredentialsJSON_Valid(t *testing.T) {
	raw := testCredentialsJSON()
	wantID := "c1744f8b-faa1-48a4-9e5c-02ac921467fa"

	id, err := validateCredentialsJSON([]byte(raw))
	if err != nil {
		t.Fatalf("valid credentials.json rejected: %v", err)
	}
	if id != wantID {
		t.Errorf("tunnelID = %q, want %q", id, wantID)
	}

	withBOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte(raw)...)
	id2, err := validateCredentialsJSON(withBOM)
	if err != nil {
		t.Fatalf("BOM-prefixed credentials.json rejected: %v", err)
	}
	if id2 != wantID {
		t.Errorf("tunnelID (BOM) = %q, want %q", id2, wantID)
	}

	// Lowercase keys (json tags) must also work — case-insensitive key match.
	lower := fmt.Sprintf(`{"tunnel_id":"%s","account_tag":"699d98642c564d2e855e9661899b7252","tunnel_secret":%q}`,
		wantID, base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xAB}, 32)))
	id3, err := validateCredentialsJSON([]byte(lower))
	if err != nil {
		t.Fatalf("lowercase-key credentials.json rejected: %v", err)
	}
	if id3 != wantID {
		t.Errorf("tunnelID (lowercase keys) = %q, want %q", id3, wantID)
	}
}

// TestValidateCredentialsJSON_Rejects (Test B): every malformed class returns
// a NON-empty Spanish error naming the offending field (or the JSON itself).
func TestValidateCredentialsJSON_Rejects(t *testing.T) {
	secret32 := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xAB}, 32))
	shortSecret := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xAB}, 8))

	cases := []struct {
		name    string
		json    string
		wantSub string // substring the Spanish error must contain
	}{
		{"malformed json", `{not json`, "credentials.json inválido"},
		{"missing tunnel_id", fmt.Sprintf(`{"account_tag":"699d98642c564d2e855e9661899b7252","tunnel_secret":%q}`, secret32), "tunnel_id"},
		{"missing account_tag", fmt.Sprintf(`{"tunnel_id":"c1744f8b-faa1-48a4-9e5c-02ac921467fa","tunnel_secret":%q}`, secret32), "account_tag"},
		{"missing tunnel_secret", `{"tunnel_id":"c1744f8b-faa1-48a4-9e5c-02ac921467fa","account_tag":"699d98642c564d2e855e9661899b7252"}`, "tunnel_secret"},
		{"tunnel_id not a UUID", fmt.Sprintf(`{"tunnel_id":"not-a-uuid","account_tag":"699d98642c564d2e855e9661899b7252","tunnel_secret":%q}`, secret32), "tunnel_id"},
		{"tunnel_id wrong group length", fmt.Sprintf(`{"tunnel_id":"c1744f8b-faa1-48a4-9e5c-02ac9214","account_tag":"699d98642c564d2e855e9661899b7252","tunnel_secret":%q}`, secret32), "tunnel_id"},
		{"account_tag not 32 hex", fmt.Sprintf(`{"tunnel_id":"c1744f8b-faa1-48a4-9e5c-02ac921467fa","account_tag":"xyz","tunnel_secret":%q}`, secret32), "account_tag"},
		{"account_tag uppercase hex", fmt.Sprintf(`{"tunnel_id":"c1744f8b-faa1-48a4-9e5c-02ac921467fa","account_tag":"699D98642C564D2E855E9661899B7252","tunnel_secret":%q}`, secret32), "account_tag"},
		{"tunnel_secret not base64", `{"tunnel_id":"c1744f8b-faa1-48a4-9e5c-02ac921467fa","account_tag":"699d98642c564d2e855e9661899b7252","tunnel_secret":"!!!"}`, "tunnel_secret"},
		{"tunnel_secret base64 but under 32 bytes", fmt.Sprintf(`{"tunnel_id":"c1744f8b-faa1-48a4-9e5c-02ac921467fa","account_tag":"699d98642c564d2e855e9661899b7252","tunnel_secret":%q}`, shortSecret), "tunnel_secret"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id, err := validateCredentialsJSON([]byte(tc.json))
			if err == nil {
				t.Fatalf("expected rejection for %q, got tunnelID %q", tc.json, id)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("error = %q, want it to mention %q", err.Error(), tc.wantSub)
			}
		})
	}
}

// TestValidateCredentialsJSON_Oversized (D-18-07 size edge): content over 1 MB
// is rejected before any parsing regardless of shape.
func TestValidateCredentialsJSON_Oversized(t *testing.T) {
	blob := bytes.Repeat([]byte{' '}, 1<<20+1)
	id, err := validateCredentialsJSON(blob)
	if err == nil {
		t.Fatalf("expected rejection for 1MB+ content, got tunnelID %q", id)
	}
	if !strings.Contains(err.Error(), "1 MB") {
		t.Errorf("error = %q, want the 1 MB clamp message", err.Error())
	}
}

// TestValidateCredentialsJSON_TrailingGarbage (Task 3 defense-in-depth): the
// backend MUST fail closed on malformed classes the client validator might
// accept. json.Unmarshal rejects trailing garbage after the top-level JSON
// object naturally; pin that behavior (a valid object followed by junk -> error,
// trailing whitespace -> still valid).
func TestValidateCredentialsJSON_TrailingGarbage(t *testing.T) {
	raw := testCredentialsJSON()

	// Well-formed JSON followed by non-whitespace: rejected as invalid JSON.
	id, err := validateCredentialsJSON([]byte(raw + ` trailing`))
	if err == nil {
		t.Fatalf("expected rejection for trailing garbage, got tunnelID %q", id)
	}
	if !strings.Contains(err.Error(), "no es JSON válido") {
		t.Errorf("error = %q, want the generic invalid-JSON message", err.Error())
	}

	// Trailing whitespace/newlines are legal JSON padding: still accepted.
	withPadding := raw + "\n\n   "
	id2, err := validateCredentialsJSON([]byte(withPadding))
	if err != nil {
		t.Fatalf("valid credentials.json with trailing whitespace rejected: %v", err)
	}
	if id2 != "c1744f8b-faa1-48a4-9e5c-02ac921467fa" {
		t.Errorf("tunnelID = %q, want the fixture tunnel id", id2)
	}
}

// TestHandleConfigureNamedTunnel_ValidatesCredentials (Test C): the configure
// handler validates the credentials.json SERVER-SIDE before persisting. A
// valid file → 200 with cf_credentials_file persisted as the abs path; an
// invalid file → 400 with a Spanish error and cf_credentials_file untouched.
func TestHandleConfigureNamedTunnel_ValidatesCredentials(t *testing.T) {
	postNamedTunnel := func(t *testing.T, h *NetworkHandler, credsPath string) *httptest.ResponseRecorder {
		t.Helper()
		body := fmt.Sprintf(`{"tunnel_name":"espejosync","credentials_file":%q,"hostname":"sync.example.com"}`, credsPath)
		req := httptest.NewRequest(http.MethodPost, "/api/network?action=named_tunnel", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	writeCreds := func(t *testing.T, content string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "credentials.json")
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	t.Run("invalid credentials file rejected and not persisted", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)

		bad := writeCreds(t, `{"AccountTag":"bad","TunnelID":"nope","TunnelSecret":"!!!"}`)
		rec := postNamedTunnel(t, h, bad)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for an invalid credentials.json, got %d (body: %s)", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "credentials.json inválido") {
			t.Errorf("body should carry a Spanish validation hint: %s", rec.Body.String())
		}
		if got, _ := d.GetSetting("cf_credentials_file"); got != "" {
			t.Errorf("cf_credentials_file persisted despite invalid content: %q", got)
		}
		if got, _ := d.GetSetting("tunnel_kind"); got != "" {
			t.Errorf("tunnel_kind persisted despite invalid content: %q", got)
		}
	})

	t.Run("missing credentials file rejected and not persisted", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)

		missing := filepath.Join(t.TempDir(), "does-not-exist.json")
		rec := postNamedTunnel(t, h, missing)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for a missing credentials file, got %d (body: %s)", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "no se puede leer") {
			t.Errorf("body should carry the read-error message: %s", rec.Body.String())
		}
		if got, _ := d.GetSetting("cf_credentials_file"); got != "" {
			t.Errorf("cf_credentials_file persisted despite missing file: %q", got)
		}
	})

	t.Run("valid credentials file accepted and abs path persisted", func(t *testing.T) {
		d := newTestDB(t)
		defer d.Close()
		h := newTestNetworkHandler(t, d)

		valid := writeCreds(t, testCredentialsJSON())
		rec := postNamedTunnel(t, h, valid)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for a valid credentials.json, got %d (body: %s)", rec.Code, rec.Body.String())
		}
		abs, err := filepath.Abs(valid)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := d.GetSetting("cf_credentials_file"); got != abs {
			t.Errorf("cf_credentials_file = %q, want abs path %q", got, abs)
		}
		if got, _ := d.GetSetting("tunnel_kind"); got != "named" {
			t.Errorf("tunnel_kind = %q, want %q", got, "named")
		}
	})
}

// TestExpandEnvVars (CR-01 regression, gap closure): %VAR% windows-style env
// references in the wizard's autofilled credentials path MUST expand against
// the process environment so the named-tunnel save and readiness reads reach
// the real file. os.ExpandEnv only handles $VAR/${VAR}, which is why the
// expansion is done explicitly before filepath.Abs.
func TestExpandEnvVars(t *testing.T) {
	t.Setenv("ESPEJOSYNC_CF_TEST", `C:\Users\prueba`)
	cases := []struct {
		in   string
		want string
	}{
		{`%ESPEJOSYNC_CF_TEST%\.cloudflared\abc.json`, `C:\Users\prueba\.cloudflared\abc.json`},
		{`C:\Users\prueba\.cloudflared\abc.json`, `C:\Users\prueba\.cloudflared\abc.json`},
		{`%UNDEFINED_VAR_12345%\.cloudflared\x.json`, `\.cloudflared\x.json`},
		{``, ``},
	}
	for _, c := range cases {
		if got := expandEnvVars(c.in); got != c.want {
			t.Errorf("expandEnvVars(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
