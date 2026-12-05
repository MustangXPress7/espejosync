package crypto

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

// TestDelegationCreateAndVerify locks the happy path: a token signed by the
// owner (iss), bound to a project (aud), scoped to send+receive and not yet
// expired verifies with the owner's PUBLIC key only. The private key never
// leaves the owner and is never embedded in a test vector.
func TestDelegationCreateAndVerify(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	projectDID := DelegationAudienceForProject(42)
	token, err := CreateDelegation(id.UserID, projectDID, "send,receive", 15*time.Minute, id.PrivateKey)
	if err != nil {
		t.Fatalf("CreateDelegation: %v", err)
	}
	if token == "" {
		t.Fatal("CreateDelegation returned an empty token")
	}
	claims, err := VerifyDelegation(token, projectDID)
	if err != nil {
		t.Fatalf("VerifyDelegation: %v", err)
	}
	if claims.Issuer != id.UserID {
		t.Errorf("iss = %q, want owner DID %q", claims.Issuer, id.UserID)
	}
	if len(claims.Audience) != 1 || claims.Audience[0] != projectDID {
		t.Errorf("aud = %v, want [%s]", claims.Audience, projectDID)
	}
	if claims.Subject != "delegation" {
		t.Errorf("sub = %q, want delegation", claims.Subject)
	}
	if !DelegationHasScope(claims, "send", "receive") {
		t.Errorf("scope = %q, want send+receive", claims.Scope)
	}
}

// TestDelegationTamperedSignatureRejected flips one REAL bit of the decoded
// signature (not the last base64 character, which is flaky — see the identity
// test vector 5 note) and expects verification to fail.
func TestDelegationTamperedSignatureRejected(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	projectDID := DelegationAudienceForProject(7)
	token, err := CreateDelegation(id.UserID, projectDID, "send,receive", 15*time.Minute, id.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token should have 3 parts, got %d", len(parts))
	}
	rawSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("signature is not valid raw base64url: %v", err)
	}
	rawSig[0] ^= 0x01
	tampered := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(rawSig)
	if _, err := VerifyDelegation(tampered, projectDID); err == nil {
		t.Error("tampered signature must be rejected")
	}
}

// TestDelegationExpiredRejected: a token whose exp is in the past fails.
func TestDelegationExpiredRejected(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	projectDID := DelegationAudienceForProject(9)
	token, err := CreateDelegation(id.UserID, projectDID, "send,receive", -time.Hour, id.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyDelegation(token, projectDID); err == nil {
		t.Error("expired delegation must be rejected")
	}
}

// TestDelegationWrongAudienceRejected: a valid signature for project A must not
// authorize project B (prevents reusing a delegation as free hosting).
func TestDelegationWrongAudienceRejected(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	projectA := DelegationAudienceForProject(100)
	projectB := DelegationAudienceForProject(200)
	token, err := CreateDelegation(id.UserID, projectA, "send,receive", 15*time.Minute, id.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyDelegation(token, projectB); err == nil {
		t.Error("delegation for another project must be rejected")
	}
}

// TestDelegationScopeCheck: a token without "receive" fails the scope check
// even though its signature and audience are valid.
func TestDelegationScopeCheck(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	projectDID := DelegationAudienceForProject(11)
	token, err := CreateDelegation(id.UserID, projectDID, "send", 15*time.Minute, id.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := VerifyDelegation(token, projectDID)
	if err != nil {
		t.Fatalf("VerifyDelegation (signature/claims) should pass, scope is checked separately: %v", err)
	}
	if DelegationHasScope(claims, "receive") {
		t.Error("scope 'send' must not satisfy a 'receive' check")
	}
	if _, err := VerifyDelegationScoped(token, projectDID, "send", "receive"); err == nil {
		t.Error("delegation missing 'receive' must fail the scoped verification")
	}
}
