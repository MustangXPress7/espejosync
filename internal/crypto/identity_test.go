package crypto

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestGenerateIdentity(t *testing.T) {
	id1, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity failed: %v", err)
	}

	if id1.UserID == "" {
		t.Error("UserID should not be empty")
	}
	if len(id1.PrivateKey) != 64 {
		t.Errorf("PrivateKey should be 64 bytes, got %d", len(id1.PrivateKey))
	}
	if len(id1.PublicKey) != 32 {
		t.Errorf("PublicKey should be 32 bytes, got %d", len(id1.PublicKey))
	}
	const prefix = "did:ed25519:"
	if len(id1.UserID) < len(prefix) || id1.UserID[:len(prefix)] != prefix {
		t.Errorf("UserID should start with 'did:ed25519:', got %s", id1.UserID)
	}

	// Generate a second identity - should be different
	id2, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity failed: %v", err)
	}

	if id1.UserID == id2.UserID {
		t.Error("Two generated identities should have different UserIDs")
	}
	if string(id1.PrivateKey) == string(id2.PrivateKey) {
		t.Error("Two generated identities should have different private keys")
	}
}

func TestLoadIdentityFromSeed(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity failed: %v", err)
	}

	// Load from 32-byte seed (first 32 bytes of private key)
	loaded, err := LoadIdentity(id.PrivateKey[:32])
	if err != nil {
		t.Fatalf("LoadIdentity from seed failed: %v", err)
	}

	if loaded.UserID != id.UserID {
		t.Errorf("Loaded UserID %s != original %s", loaded.UserID, id.UserID)
	}
	if string(loaded.PublicKey) != string(id.PublicKey) {
		t.Error("Loaded PublicKey != original PublicKey")
	}
	if string(loaded.PrivateKey) != string(id.PrivateKey) {
		t.Error("Loaded PrivateKey != original PrivateKey")
	}
}

func TestLoadIdentityFromFullPrivateKey(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity failed: %v", err)
	}

	// Load from 64-byte full private key
	loaded, err := LoadIdentity(id.PrivateKey)
	if err != nil {
		t.Fatalf("LoadIdentity from full key failed: %v", err)
	}

	if loaded.UserID != id.UserID {
		t.Errorf("Loaded UserID %s != original %s", loaded.UserID, id.UserID)
	}
	if string(loaded.PublicKey) != string(id.PublicKey) {
		t.Error("Loaded PublicKey != original PublicKey")
	}
}

func TestLoadIdentityInvalidLength(t *testing.T) {
	_, err := LoadIdentity([]byte{1, 2, 3}) // invalid length
	if err == nil {
		t.Error("LoadIdentity should fail with invalid key length")
	}
}

func TestPublicKeyFromUserID(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity failed: %v", err)
	}

	pubKey, err := PublicKeyFromUserID(id.UserID)
	if err != nil {
		t.Fatalf("PublicKeyFromUserID failed: %v", err)
	}

	if string(pubKey) != string(id.PublicKey) {
		t.Errorf("Extracted public key != original: %x vs %x", pubKey, id.PublicKey)
	}
}

func TestPublicKeyFromUserIDInvalid(t *testing.T) {
	tests := []string{
		"",
		"did:ed25519:",
		"did:ed25519:invalid_base64!",
		"did:other:key",
		"invalid",
	}

	for _, tc := range tests {
		_, err := PublicKeyFromUserID(tc)
		if err == nil {
			t.Errorf("PublicKeyFromUserID should fail for %q", tc)
		}
	}
}

func TestVerifyUserID(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity failed: %v", err)
	}

	if !VerifyUserID(id.UserID) {
		t.Error("VerifyUserID should return true for valid UserID")
	}

	if VerifyUserID("invalid") {
		t.Error("VerifyUserID should return false for invalid UserID")
	}
	if VerifyUserID("did:ed25519:") {
		t.Error("VerifyUserID should return false for incomplete UserID")
	}
	if VerifyUserID("did:ed25519:invalid_base64!") {
		t.Error("VerifyUserID should return false for invalid base64")
	}
}

func TestUserIDFromPublicKey(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity failed: %v", err)
	}

	userID := UserIDFromPublicKey(id.PublicKey)
	if userID != id.UserID {
		t.Errorf("UserIDFromPublicKey: %s != %s", userID, id.UserID)
	}
}

// TestCrossLanguageVectors generates golden test vectors for cross-language JWT compatibility.
// These vectors are written to test_vectors.json for JS tests to consume.
func TestCrossLanguageVectors(t *testing.T) {
	// Fixed seed for deterministic test vectors
	fixedSeed, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	
	// Generate identity from fixed seed
	id, err := LoadIdentity(fixedSeed)
	if err != nil {
		t.Fatalf("LoadIdentity from fixed seed failed: %v", err)
	}
	
	// Test vector 1: Fixed seed -> deterministic keypair
	t.Logf("Test Vector 1 - Seed: %s", hex.EncodeToString(fixedSeed))
	t.Logf("  UserID: %s", id.UserID)
	t.Logf("  PublicKey: %s", hex.EncodeToString(id.PublicKey))
	t.Logf("  PrivateKey (seed): %s", hex.EncodeToString(id.PrivateKey[:32]))
	
	// Use current time for validity
	now := time.Now()
	exp := now.Add(24 * time.Hour)
	
	// Test vector 2: Go sign JWT with fixed payload + private key
	claims := InvitationClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    id.UserID,
			Subject:   "invitation",
			Audience:  jwt.ClaimStrings{"any"},
			ExpiresAt: jwt.NewNumericDate(exp),
			NotBefore: jwt.NewNumericDate(now),
			IssuedAt:  jwt.NewNumericDate(now),
		},
		ProjectID:   42,
		ProjectName: "Test Project",
		Access:      "rw",
		FolderPath:  "/test",
	}
	
	goSignedJWT, err := SignJWT(claims, id.PrivateKey)
	if err != nil {
		t.Fatalf("SignJWT failed: %v", err)
	}
	t.Logf("Test Vector 2 - Go signed JWT: %s", goSignedJWT)
	
	// Test vector 3: Verify Go-signed JWT with Go (sanity check)
	goVerified, err := VerifyJWT(goSignedJWT, id.PublicKey)
	if err != nil {
		t.Fatalf("VerifyJWT (Go) failed: %v", err)
	}
	if goVerified.ProjectID != 42 || goVerified.ProjectName != "Test Project" {
		t.Errorf("Go verified claims mismatch: %+v", goVerified)
	}
	
	// Test vector 4: JWT structure validation
	parts := splitJWT(goSignedJWT)
	if len(parts) != 3 {
		t.Errorf("JWT should have 3 parts, got %d", len(parts))
	}
	
	// Test vector 5: Invalid signature rejected
	//
	// MEDIDO: esta comprobacion era FLAKY, ~25% de las ejecuciones (3 de 12 measurements).
	// El metodo anterior sustitutia el ULTIMO caracter de la firma por una "X" fija. Ese
	// caracter solo aporta 4 bits significativos (una firma Ed25519 de 64 bytes ocupa 86
	// chars base64url y el ultimo grupo de 2 chars codifica un byte entero), asi que el
	// decodificador ignora los 2 bits sobrantes y varias cadenas distintas decodifican a los
	// MISMOS bytes. Cuando la "X" caia en el grupo canonico, la "firma invalida" era la
	// firma buena y VerifyJWT la aceptaba. El fallo dependia de los timestamps now-relativos
	// del payload: por eso la mayoria de las corridas pasaban y el "665 pass, 0 fail" de una
	// sesion completa fue suerte, no evidencia de que el test comprobara nada.
	//
	// Ahora se decodifica la firma, se voltea un bit REAL y se vuelve a codificar. El cambio en
	// los bytes es siempre efectivo, asi que la asercion comprueba lo que dice comprobar.
	// Ventana #59 en .planning/WINDOWS.md.
	rawSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("Test vector 5: signature is not valid raw base64url: %v", err)
	}
	rawSig[0] ^= 0x01
	tamperedJWT := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(rawSig)
	_, err = VerifyJWT(tamperedJWT, id.PublicKey)
	if err == nil {
		t.Error("Invalid signature should be rejected")
	}
	
	// Test vector 6: Expired JWT rejected
	expiredClaims := InvitationClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    id.UserID,
			Subject:   "invitation",
			Audience:  jwt.ClaimStrings{"any"},
			ExpiresAt: jwt.NewNumericDate(now.Add(-time.Hour)), // expired 1 hour ago
			NotBefore: jwt.NewNumericDate(now.Add(-2 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now.Add(-2 * time.Hour)),
		},
		ProjectID:   42,
		ProjectName: "Test Project",
		Access:      "rw",
		FolderPath:  "/test",
	}
	expiredJWT, err := SignJWT(expiredClaims, id.PrivateKey)
	if err != nil {
		t.Fatalf("SignJWT (expired) failed: %v", err)
	}
	_, err = VerifyJWT(expiredJWT, id.PublicKey)
	if err == nil {
		t.Error("Expired JWT should be rejected")
	}
	
	// Write golden test vectors to file for JS tests
	vectors := map[string]any{
		"seed":              hex.EncodeToString(fixedSeed),
		"user_id":           id.UserID,
		"public_key":        hex.EncodeToString(id.PublicKey),
		"private_key_seed":  hex.EncodeToString(id.PrivateKey[:32]),
		"private_key_full":  hex.EncodeToString(id.PrivateKey),
		"go_signed_jwt":     goSignedJWT,
		"expired_jwt":       expiredJWT,
		"claims": map[string]any{
			"iss":          id.UserID,
			"sub":          "invitation",
			"aud":          "any",
			"project_id":   42,
			"project_name": "Test Project",
			"access":       "rw",
			"folder_path":  "/test",
			"exp":          exp.Unix(),
			"nbf":          now.Unix(),
			"iat":          now.Unix(),
		},
	}
	
	vectorsJSON, _ := json.MarshalIndent(vectors, "", "  ")
	fixturePath := "test_vectors.json"
	if err := os.WriteFile(fixturePath, vectorsJSON, 0644); err != nil {
		t.Fatalf("Failed to write test vectors: %v", err)
	}
	t.Logf("Wrote test vectors to %s", fixturePath)
}

func splitJWT(token string) []string {
	parts := make([]string, 0, 3)
	start := 0
	for i := 0; i < len(token); i++ {
		if token[i] == '.' {
			parts = append(parts, token[start:i])
			start = i + 1
		}
	}
	parts = append(parts, token[start:])
	return parts
}