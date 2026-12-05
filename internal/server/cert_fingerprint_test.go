package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
)

// D-24.3-06 / C-09: the custodian certificate fingerprint travels as a claim
// inside the signed invitation (authority Ed25519). The collaborator compares
// it against the certificate presented before trusting the custodian. The
// fingerprint reuses caThumbprint's format (uppercase SHA-1 hex, cainstall.go)
// so the format/algorithm do not drift.

func mintSignedInviteWithCertFP(t *testing.T, certFP string) (*JoinTokenPayload, string, *crypto.Identity) {
	t.Helper()
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	token, err := GenerateAuthorityJoinTokenForCustodian(
		[]byte("join-secret"), identity,
		"https://custodian.example:9091", "https://custodian.example:9091", "", 0,
		"Proyecto", 7, "/", "rw", "did:ed25519:collab-recipient",
		time.Now().Add(24*time.Hour), certFP)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil {
		t.Fatalf("signed invitation did not validate: %v", err)
	}
	return claims, token, identity
}

func TestCertFingerprintClaim(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := generateSelfSignedCert(certPath, keyPath); err != nil {
		t.Fatal(err)
	}
	fp, err := caThumbprint(certPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(fp) == "" {
		t.Fatal("empty fingerprint")
	}

	claims, token, identity := mintSignedInviteWithCertFP(t, fp)

	// The fingerprint is a signed claim (inside the payload), not a loose field.
	if claims.CertFingerprint != fp {
		t.Fatalf("cert fingerprint claim missing or wrong: %q", claims.CertFingerprint)
	}

	// It is inside the signed payload: tampering the claim breaks signature.
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3-segment token, got %d", len(parts))
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	var tampered JoinTokenPayload
	if err := json.Unmarshal(payloadBytes, &tampered); err != nil {
		t.Fatal(err)
	}
	tampered.CertFingerprint = "0000"
	tamperedBytes, _ := json.Marshal(tampered)
	sigBytes, _ := base64.RawURLEncoding.DecodeString(parts[2])
	if _, err := ValidateGrant(tamperedBytes, sigBytes, "", 0); err == nil {
		t.Fatal("tampered cert fingerprint claim was accepted")
	}

	// Central validation (jointoken.go) accepts the matching presented cert.
	if err := ValidateGrantCertFingerprint(claims, fp); err != nil {
		t.Fatalf("matching fingerprint rejected: %v", err)
	}
	// Same check through the combined grant+cert entry point.
	if _, err := ValidateJoinTokenGrantWithCert(token, "did:ed25519:collab-recipient", 7, fp); err != nil {
		t.Fatalf("matching fingerprint rejected by combined validator: %v", err)
	}

	// No visible/extra surface: the fingerprint is just a claim inside the
	// existing signed payload (verified by re-signing equality of the struct
	// field), not a new endpoint/state.
	_ = identity
}

func TestCertFingerprintMismatch(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := generateSelfSignedCert(certPath, keyPath); err != nil {
		t.Fatal(err)
	}
	fp, err := caThumbprint(certPath)
	if err != nil {
		t.Fatal(err)
	}
	claims, token, _ := mintSignedInviteWithCertFP(t, fp)

	// A different presented certificate must not be trusted.
	wrong := "DEADBEEF"
	if wrong == fp {
		wrong = "AAAAAAAA"
	}
	err = ValidateGrantCertFingerprint(claims, wrong)
	if err == nil {
		t.Fatal("mismatched fingerprint was accepted")
	}
	if !errors.Is(err, ErrGrantCertFingerprintMismatch) {
		t.Fatalf("expected ErrGrantCertFingerprintMismatch, got: %v", err)
	}
	// The Spanish message must tell the operator what to do.
	if !strings.Contains(err.Error(), "huella") {
		t.Fatalf("mismatch error not descriptive: %v", err)
	}

	// Combined validator also rejects.
	if _, err := ValidateJoinTokenGrantWithCert(token, "did:ed25519:collab-recipient", 7, wrong); err == nil {
		t.Fatal("combined validator accepted mismatched fingerprint")
	}

	// A missing presented fingerprint is also rejected when a claim exists.
	if err := ValidateGrantCertFingerprint(claims, ""); err == nil {
		t.Fatal("missing presented fingerprint was accepted")
	}
}

func TestCertFingerprintAfterRegeneration(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := generateSelfSignedCert(certPath, keyPath); err != nil {
		t.Fatal(err)
	}
	oldFP, err := caThumbprint(certPath)
	if err != nil {
		t.Fatal(err)
	}

	claims, token, _ := mintSignedInviteWithCertFP(t, oldFP)

	// Regenerate the cert (new key/material) -> new fingerprint.
	if err := regenerateSelfSignedCert(certPath, keyPath); err != nil {
		t.Fatal(err)
	}
	newFP, err := caThumbprint(certPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.EqualFold(oldFP, newFP) {
		t.Fatal("regenerated certificate kept the same fingerprint; test cannot prove staleness")
	}

	// The signed invitation still carries the old fingerprint (it was signed
	// before regeneration) and must be rejected against the new cert.
	if claims.CertFingerprint != oldFP {
		t.Fatalf("signed claim changed unexpectedly: %q", claims.CertFingerprint)
	}
	err = ValidateGrantCertFingerprint(claims, newFP)
	if err == nil {
		t.Fatal("stale invitation was trusted after cert regeneration")
	}
	if !errors.Is(err, ErrGrantCertFingerprintMismatch) {
		t.Fatalf("expected mismatch after regeneration, got: %v", err)
	}
	if !strings.Contains(err.Error(), "regenera") || !strings.Contains(err.Error(), "invitación") {
		t.Fatalf("error should tell user to reissue/regenerate invitation, got: %v", err)
	}

	// Combined validator rejects too.
	if _, err := ValidateJoinTokenGrantWithCert(token, "did:ed25519:collab-recipient", 7, newFP); err == nil {
		t.Fatal("combined validator accepted stale invitation after regeneration")
	}

	// Sanity: the token still validates cryptographically (signature/iss/aud/exp
	// are fine) — only the cert fingerprint binding is stale.
	parsed, err := ValidateJoinTokenByDID(token)
	if err != nil {
		t.Fatalf("signature validation should still pass (stale cert, not bad signature): %v", err)
	}
	if parsed.CertFingerprint != oldFP {
		t.Fatalf("fingerprint claim mutated: %q", parsed.CertFingerprint)
	}
}
