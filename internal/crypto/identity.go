package crypto

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Identity represents a Syncthing-style Ed25519 identity.
// Private key never leaves the device. Public key derives the User ID.
type Identity struct {
	PrivateKey ed25519.PrivateKey
	PublicKey  ed25519.PublicKey
	UserID     string // did:ed25519:<base64url(public_key)>
}

// GenerateIdentity creates a new Ed25519 keypair and derives the User ID.
func GenerateIdentity() (*Identity, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	userID := "did:ed25519:" + base64.RawURLEncoding.EncodeToString(pub)
	return &Identity{
		PrivateKey: priv,
		PublicKey:  pub,
		UserID:     userID,
	}, nil
}

// LoadIdentity reconstructs an Identity from a private key (32-byte seed or 64-byte full private key).
func LoadIdentity(privateKey []byte) (*Identity, error) {
	var priv ed25519.PrivateKey
	switch len(privateKey) {
	case ed25519.SeedSize: // 32 bytes - seed
		priv = ed25519.NewKeyFromSeed(privateKey)
	case ed25519.PrivateKeySize: // 64 bytes - full private key
		priv = privateKey
	default:
		return nil, errors.New("invalid private key length: expected 32 or 64 bytes")
	}

	pub := priv.Public().(ed25519.PublicKey)
	userID := "did:ed25519:" + base64.RawURLEncoding.EncodeToString(pub)
	return &Identity{
		PrivateKey: priv,
		PublicKey:  pub,
		UserID:     userID,
	}, nil
}

// PublicKeyFromUserID extracts the raw Ed25519 public key from a User ID string.
// Returns the 32-byte public key.
func PublicKeyFromUserID(userID string) (ed25519.PublicKey, error) {
	const prefix = "did:ed25519:"
	if len(userID) < len(prefix) || userID[:len(prefix)] != prefix {
		return nil, errors.New("invalid User ID format: missing did:ed25519: prefix")
	}

	b64 := userID[len(prefix):]
	pub, err := base64.RawURLEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}

	if len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("invalid public key length in User ID")
	}

	return ed25519.PublicKey(pub), nil
}

// VerifyUserID checks that a User ID string is well-formed and contains a valid Ed25519 public key.
func VerifyUserID(userID string) bool {
	_, err := PublicKeyFromUserID(userID)
	return err == nil
}

// UserIDFromPublicKey derives the User ID string from a raw Ed25519 public key.
func UserIDFromPublicKey(pub ed25519.PublicKey) string {
	return "did:ed25519:" + base64.RawURLEncoding.EncodeToString(pub)
}

// JWT claims for invitation tokens
type InvitationClaims struct {
	jwt.RegisteredClaims
	ProjectID       int    `json:"project_id"`
	GlobalProjectID string `json:"global_project_id,omitempty"`
	ProjectName     string `json:"project_name"`
	Access          string `json:"access"`
	FolderPath      string `json:"folder_path"`
}

// SignJWT creates an EdDSA JWT token with the given payload and private key.
// The private key should be a 64-byte ed25519.PrivateKey (or 32-byte seed).
func SignJWT(claims InvitationClaims, privateKey ed25519.PrivateKey) (string, error) {
	// Use the first 32 bytes as seed if full private key provided
	var seed []byte
	if len(privateKey) == ed25519.PrivateKeySize {
		seed = privateKey[:ed25519.SeedSize]
	} else if len(privateKey) == ed25519.SeedSize {
		seed = privateKey
	} else {
		return "", errors.New("invalid private key length")
	}
	
	// Create a new key from seed
	privKey := ed25519.NewKeyFromSeed(seed)
	
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	return token.SignedString(privKey)
}

// VerifyJWT verifies an EdDSA JWT token and returns the claims if valid.
// The public key should be a 32-byte ed25519.PublicKey.
func VerifyJWT(tokenString string, publicKey ed25519.PublicKey) (*InvitationClaims, error) {
	claims := &InvitationClaims{}
	
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodEd25519); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return publicKey, nil
	})
	
	if err != nil {
		return nil, err
	}
	
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	
	return claims, nil
}

// CreateInvitationToken creates an invitation JWT for a project.
func CreateInvitationToken(
	issuerUserID string,
	targetUserID string,
	projectID int,
	projectName string,
	access string,
	folderPath string,
	expiresInDays int,
	privateKey ed25519.PrivateKey,
	globalProjectID ...string,
) (string, error) {
	now := time.Now()
	exp := now.AddDate(0, 0, expiresInDays)
	if expiresInDays <= 0 {
		exp = now.AddDate(0, 0, 7) // default 7 days
	}
	
	gid := ""
	if len(globalProjectID) > 0 {
		gid = strings.TrimSpace(globalProjectID[0])
	}
	claims := InvitationClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuerUserID,
			Subject:   "invitation",
			Audience:  jwt.ClaimStrings{targetUserID},
			ExpiresAt: jwt.NewNumericDate(exp),
			NotBefore: jwt.NewNumericDate(now),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        "", // JWT ID (optional)
		},
		ProjectID:       projectID,
		GlobalProjectID: gid,
		ProjectName:     projectName,
		Access:          access,
		FolderPath:      folderPath,
	}

	return SignJWT(claims, privateKey)
}

// GetInvitationClaims verifies an EdDSA invitation and returns its claims.
// It is a named alias of VerifyJWT so callers can read the signed global
// project identity without depending on the low-level verifier name.
func GetInvitationClaims(tokenString string, publicKey ed25519.PublicKey) (*InvitationClaims, error) {
	return VerifyJWT(tokenString, publicKey)
}