package server

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

func TestHostnameExpiry(t *testing.T) {
	baseTime := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	testCases := []struct {
		name         string
		expiresAtStr string
		wantExpiring bool
		wantExpired  bool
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

func newTestNetworkHandler(t *testing.T, d *db.Database) *NetworkHandler {
	t.Helper()
	storage := t.TempDir()
	h := NewNetworkHandler(storage, 8080, d, []byte("join-secret"), nil, nil)
	t.Cleanup(func() {
		h.Close()
	})
	return h
}
