package crypto

import (
	"crypto/ed25519"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// DelegationClaims is the signed credential with which the owner authorizes a
// hub to act on their behalf for one project (send + receive). It is a NEW type:
// invitation claims carry project_id/access/folder_path and sub="invitation",
// which is a different semantic. Only the signing mechanism is shared with
// identity.go (EdDSA via jwt/v5); no private key ever leaves the owner node.
type DelegationClaims struct {
	jwt.RegisteredClaims
	Scope string `json:"scope"`
}

// DelegationAudienceForProject derives the stable audience DID a delegation is
// bound to. The project DID is not an Ed25519 identity — it is an audience
// identifier fixed to the numeric project id, so a delegation cannot be reused
// for another project (D-10 / Pitfall 3). Both the signer and the verifier use
// this helper, so they always agree on the audience string.
func DelegationAudienceForProject(projectID int64) string {
	return fmt.Sprintf("did:espejosync:project:%d", projectID)
}

// DelegationAudienceForGlobalProject derives the same audience shape from a
// project's stable global identity. Two nodes whose local project id is both 1
// now produce different audiences, so a delegation scoped to one cannot open
// the other (G-24.15-5A / T-24.15-21).
func DelegationAudienceForGlobalProject(globalID string) string {
	globalID = strings.TrimSpace(globalID)
	if globalID == "" {
		// Fail closed: an unknown identity must not collapse to the local-id
		// audience shared by every node.
		return "did:espejosync:project:unknown"
	}
	return "did:espejosync:project:" + globalID
}

// signDelegation signs DelegationClaims with EdDSA. It mirrors SignJWT from
// identity.go (same audited mechanism) but is typed for the new claims; it
// accepts either a 32-byte seed or a 64-byte ed25519.PrivateKey.
func signDelegation(claims DelegationClaims, privateKey ed25519.PrivateKey) (string, error) {
	var seed []byte
	switch len(privateKey) {
	case ed25519.PrivateKeySize:
		seed = privateKey[:ed25519.SeedSize]
	case ed25519.SeedSize:
		seed = privateKey
	default:
		return "", fmt.Errorf("invalid private key length")
	}
	privKey := ed25519.NewKeyFromSeed(seed)
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	return token.SignedString(privKey)
}

// CreateDelegation issues a short-lived EdDSA delegation.
//   - ownerDID  -> iss (the authority that signs; its private key stays put)
//   - projectDID -> aud (the project this credential is scoped to)
//   - scope     -> comma-separated capabilities, e.g. "send,receive"
//   - ttl       -> validity window (short by design, e.g. 15 minutes)
func CreateDelegation(ownerDID, projectDID, scope string, ttl time.Duration, privateKey ed25519.PrivateKey) (string, error) {
	if strings.TrimSpace(ownerDID) == "" || strings.TrimSpace(projectDID) == "" {
		return "", fmt.Errorf("owner and project DID are required")
	}
	// A little clock-skew slack on nbf/iat avoids rejecting a just-issued token
	// on the verifier; exp is derived strictly from ttl.
	now := time.Now().UTC().Add(-time.Minute)
	claims := DelegationClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    ownerDID,
			Subject:   "delegation",
			Audience:  jwt.ClaimStrings{projectDID},
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl + time.Minute)),
			NotBefore: jwt.NewNumericDate(now),
			IssuedAt:  jwt.NewNumericDate(now),
		},
		Scope: scope,
	}
	return signDelegation(claims, privateKey)
}

// parseDelegation verifies the signature and registered claims. The public key
// is derived from the token's own `iss` DID — the private key is never needed
// or transported. aud, exp and the signing method are checked here; scope is a
// separate capability check (see DelegationHasScope / VerifyDelegationScoped).
func parseDelegation(tokenString, expectedProjectDID string) (*DelegationClaims, error) {
	claims := &DelegationClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodEd25519); !ok {
			return nil, fmt.Errorf("unexpected signing method: %s", token.Method.Alg())
		}
		c, ok := token.Claims.(*DelegationClaims)
		if !ok {
			return nil, fmt.Errorf("invalid delegation claims")
		}
		pub, err := PublicKeyFromUserID(c.Issuer)
		if err != nil {
			return nil, err
		}
		return pub, nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, fmt.Errorf("invalid delegation token")
	}
	if claims.ExpiresAt == nil || claims.ExpiresAt.Time.Before(time.Now()) {
		return nil, fmt.Errorf("delegation expired")
	}
	if expectedProjectDID != "" && (len(claims.Audience) != 1 || claims.Audience[0] != expectedProjectDID) {
		return nil, fmt.Errorf("delegation audience does not match project")
	}
	return claims, nil
}

// VerifyDelegation validates a token's signature, EdDSA method, issuer-derived
// public key, expiry and project audience. It does not enforce a particular
// scope; use VerifyDelegationScoped when a capability is required.
func VerifyDelegation(tokenString, expectedProjectDID string) (*DelegationClaims, error) {
	return parseDelegation(tokenString, expectedProjectDID)
}

// DelegationHasScope reports whether the claims grant every requested scope.
// The scope string is a comma-separated list (e.g. "send,receive").
func DelegationHasScope(claims *DelegationClaims, scopes ...string) bool {
	if claims == nil {
		return false
	}
	granted := map[string]bool{}
	for _, s := range strings.Split(claims.Scope, ",") {
		if s = strings.TrimSpace(s); s != "" {
			granted[s] = true
		}
	}
	for _, want := range scopes {
		if !granted[want] {
			return false
		}
	}
	return len(scopes) > 0
}

// VerifyDelegationScoped verifies the token and additionally requires every
// named scope. The hub uses this with ("send", "receive") before admitting a
// collaborator change (D-10).
func VerifyDelegationScoped(tokenString, expectedProjectDID string, scopes ...string) (*DelegationClaims, error) {
	claims, err := parseDelegation(tokenString, expectedProjectDID)
	if err != nil {
		return nil, err
	}
	if !DelegationHasScope(claims, scopes...) {
		return nil, fmt.Errorf("delegation missing required scope")
	}
	return claims, nil
}
