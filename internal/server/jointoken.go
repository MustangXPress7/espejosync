package server

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"espejosync/internal/crypto"
)

type JoinTokenPayload struct {
	ServerURL   string `json:"server_url"`
	ProjectID   int64  `json:"project_id"`
	ProjectName string `json:"project_name"`
	FolderPath  string `json:"folder_path"`
	Access      string `json:"access"`
	ExpiresAt   string `json:"expires_at"`
	// TcAddr es la dirección tailcat del owner (0.10.3), cuando el túnel está
	// habilitado. Viaja firmada dentro del token para que los colaboradores
	// puedan dialar al owner sin URL HTTP alcanzable. Vacía = URL HTTP plana.
	TcAddr string `json:"tc_addr,omitempty"`
	// TcPort es el puerto TCP exacto que el servidor tailcat del owner sirve
	// (su propio puerto HTTP). El server_url público del túnel (frp) lleva el
	// puerto del vhost (80/443/8080…), que NO es el puerto real del servicio:
	// sin esta información, el dial por tailcat va a un puerto equivocado y
	// todo salta con 502. Al viajar firmada con la identidad tailcat (estable
	// entre reinicios), la conexión se puede regenerar y sobrevive a cambios
	// de red del owner.
	TcPort int `json:"tc_port,omitempty"`
	// Issuer is the authority DID. The Ed25519 signature is derived from it,
	// so a holder can verify the token without the authority's join_secret.
	Issuer string `json:"iss,omitempty"`
	// Audience is the addressed collaborator DID. A token is only a grant for
	// that recipient; it cannot be replayed by a different contact.
	Audience string `json:"aud,omitempty"`
	// CustodianURL is where the collaborator must pull when the authority is
	// offline. It is signed by the authority, so the offline accept never has
	// to invent an address or store the authority's dead URL.
	CustodianURL string `json:"custodian_url,omitempty"`
	// CustodianTcAddr is the custodian's Tailcat identity — the address the
	// collaborator must dial when the authority is offline. For a local project
	// it mirrors TcAddr because the node is its own custodian.
	CustodianTcAddr string `json:"custodian_tc_addr,omitempty"`
	// CustodianTcPort is the exact TCP port of the custodian's Tailcat service.
	// The public tunnel URL carries a vhost port that is not the service port.
	CustodianTcPort int `json:"custodian_tc_port,omitempty"`
}

// GenerateJoinToken mints the HMAC-only invitation token (LAN links produced
// before the authority signature existed). See GenerateAuthorityJoinToken for
// the self-verifiable form used by deferred invitations.
func GenerateJoinToken(secret []byte, serverURL, projectName string, projectID int64, folderPath, access string, expiresAt time.Time, tcAddr string) (string, error) {
	return GenerateJoinTokenWithPort(secret, serverURL, projectName, projectID, folderPath, access, expiresAt, tcAddr, 0)
}

// GenerateJoinTokenWithPort mints the signed invitation embedding the full
// Tailcat connection info: the owner's tc address AND the exact TCP service
// port to dial through the tunnel.
func GenerateJoinTokenWithPort(secret []byte, serverURL, projectName string, projectID int64, folderPath, access string, expiresAt time.Time, tcAddr string, tcPort int) (string, error) {
	return generateJoinToken(secret, JoinTokenPayload{
		ServerURL:   serverURL,
		ProjectID:   projectID,
		ProjectName: projectName,
		FolderPath:  folderPath,
		Access:      access,
		ExpiresAt:   expiresAt.UTC().Format(time.RFC3339),
		TcAddr:      tcAddr,
		TcPort:      tcPort,
	})
}

// GenerateAuthorityJoinToken mints a single self-verifiable invitation token.
// It keeps the HMAC signature for the authority-side join endpoint and appends
// an Ed25519 signature made with the authority's project identity, so the
// custodio and a sleeping collaborator can verify the very same token without
// ever receiving the join_secret or a second delegation credential.
// GenerateAuthorityJoinTokenForCustodian is the single mint used by all four
// invite entries. It signs an explicit custodian triple: tc_addr/tc_port are
// the address the collaborator must dial (the custodian for hosted projects,
// the local node otherwise) and the dedicated custodian_* claims carry the
// same values. The three-segment format — payload.HMAC.Ed25519 — and the
// HMAC segment consumed by /api/project/join are unchanged (G-23.18-1).
func GenerateAuthorityJoinTokenForCustodian(secret []byte, identity *crypto.Identity, serverURL, custodianURL, custodianTcAddr string, custodianTcPort int, projectName string, projectID int64, folderPath, access, recipientDID string, expiresAt time.Time) (string, error) {
	if identity == nil || len(identity.PrivateKey) != ed25519.PrivateKeySize {
		return "", errors.New("autoridad sin identidad Ed25519; no se puede firmar la invitación")
	}
	tc := strings.TrimSpace(custodianTcAddr)
	payload := JoinTokenPayload{
		ServerURL:       serverURL,
		ProjectID:       projectID,
		ProjectName:     projectName,
		FolderPath:      folderPath,
		Access:          access,
		ExpiresAt:       expiresAt.UTC().Format(time.RFC3339),
		TcAddr:          tc,
		TcPort:          custodianTcPort,
		Issuer:          strings.TrimSpace(identity.UserID),
		Audience:        strings.TrimSpace(recipientDID),
		CustodianURL:    strings.TrimSpace(custodianURL),
		CustodianTcAddr: tc,
		CustodianTcPort: custodianTcPort,
	}
	base, err := generateJoinToken(secret, payload)
	if err != nil {
		return "", err
	}
	parts := strings.Split(base, ".")
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", fmt.Errorf("failed to decode signed payload: %w", err)
	}
	sig := ed25519.Sign(identity.PrivateKey, payloadBytes)
	return base + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// GenerateAuthorityJoinToken keeps the historical signature for local callers
// and tests: the passed tcAddr/tcPort are the destination identity because
// authority and custodian are the same node (no hosting row).
func GenerateAuthorityJoinToken(secret []byte, identity *crypto.Identity, serverURL, custodianURL, projectName string, projectID int64, folderPath, access, recipientDID string, expiresAt time.Time, tcAddr string, tcPort int) (string, error) {
	return GenerateAuthorityJoinTokenForCustodian(secret, identity, serverURL, custodianURL, tcAddr, tcPort, projectName, projectID, folderPath, access, recipientDID, expiresAt)
}

func generateJoinToken(secret []byte, payload JoinTokenPayload) (string, error) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("failed to marshal payload: %w", err)
	}

	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadBytes)

	mac := hmac.New(sha256.New, secret)
	mac.Write(payloadBytes)
	sig := mac.Sum(nil)
	sigB64 := base64.RawURLEncoding.EncodeToString(sig)

	return payloadB64 + "." + sigB64, nil
}

func ValidateJoinToken(secret []byte, token string) (*JoinTokenPayload, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 2 && len(parts) != 3 {
		return nil, errors.New("invalid token format")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid token payload encoding")
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid token signature encoding")
	}

	mac := hmac.New(sha256.New, secret)
	mac.Write(payloadBytes)
	expectedSig := mac.Sum(nil)

	if !hmac.Equal(sigBytes, expectedSig) {
		return nil, errors.New("invalid token signature")
	}

	payload, err := decodeJoinTokenPayload(payloadBytes)
	if err != nil {
		return nil, err
	}
	return payload, nil
}

// ValidateJoinTokenByDID verifies the authority signature on a token held by
// the custodio or by a collaborator. It never needs the authority's
// join_secret: the public key is derived from the signed `iss` DID. A token
// without the third (Ed25519) segment is rejected — an older HMAC-only link
// is only valid at the authority's own join endpoint.
func ValidateJoinTokenByDID(token string) (*JoinTokenPayload, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return nil, errors.New("la invitación no lleva firma de la autoridad")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("codificación de la invitación inválida")
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("codificación de la firma inválida")
	}
	payload, err := decodeJoinTokenPayload(payloadBytes)
	if err != nil {
		return nil, err
	}
	issuer := strings.TrimSpace(payload.Issuer)
	if issuer == "" {
		return nil, errors.New("la invitación no identifica a la autoridad")
	}
	pub, err := crypto.PublicKeyFromUserID(issuer)
	if err != nil || !ed25519.Verify(pub, payloadBytes, sigBytes) {
		return nil, errors.New("firma de la autoridad no válida")
	}
	return payload, nil
}

func decodeJoinTokenPayload(payloadBytes []byte) (*JoinTokenPayload, error) {
	var payload JoinTokenPayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return nil, errors.New("invalid token payload")
	}
	expiresAt, err := time.Parse(time.RFC3339, payload.ExpiresAt)
	if err != nil {
		return nil, errors.New("invalid token expiry")
	}
	if time.Now().After(expiresAt) {
		return nil, errors.New("token expired")
	}
	return &payload, nil
}

func splitToken(token string) []string {
	for i := 0; i < len(token); i++ {
		if token[i] == '.' {
			return []string{token[:i], token[i+1:]}
		}
	}
	return nil
}
