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
	// GlobalProjectID is the stable cross-node project identity carried inside
	// the signed invite. It never comes from a free request parameter (T-24.15-21).
	GlobalProjectID string `json:"global_project_id,omitempty"`
	ProjectName     string `json:"project_name"`
	// FolderPath se conserva en el payload por compatibilidad con tokens
	// ya emitidos, pero NO es un ambito de lectura: el grant se valida solo
	// por project_id + access (D-24.7-06, opcion B). pull/manifest/file no
	// filtran por carpeta.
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
	// CertFingerprint is the SHA-1 thumbprint of the custodian's TLS certificate
	// (same format as caThumbprint/cainstall.go). It travels signed inside the
	// invitation so the collaborator can verify the presented certificate before
	// trusting the custodian. Empty when TLS is not active at mint time.
	CertFingerprint string `json:"cert_fp,omitempty"`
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
func GenerateJoinTokenWithPort(secret []byte, serverURL, projectName string, projectID int64, folderPath, access string, expiresAt time.Time, tcAddr string, tcPort int, globalProjectID ...string) (string, error) {
	gid := ""
	if len(globalProjectID) > 0 {
		gid = strings.TrimSpace(globalProjectID[0])
	}
	return generateJoinToken(secret, JoinTokenPayload{
		ServerURL:       serverURL,
		ProjectID:       projectID,
		GlobalProjectID: gid,
		ProjectName:     projectName,
		FolderPath:      folderPath,
		Access:          access,
		ExpiresAt:       expiresAt.UTC().Format(time.RFC3339),
		TcAddr:          tcAddr,
		TcPort:          tcPort,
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
func GenerateAuthorityJoinTokenForCustodian(secret []byte, identity *crypto.Identity, serverURL, custodianURL, custodianTcAddr string, custodianTcPort int, projectName string, projectID int64, folderPath, access, recipientDID string, expiresAt time.Time, certFingerprint string, globalProjectID ...string) (string, error) {
	if identity == nil || len(identity.PrivateKey) != ed25519.PrivateKeySize {
		return "", errors.New("autoridad sin identidad Ed25519; no se puede firmar la invitación")
	}
	tc := strings.TrimSpace(custodianTcAddr)
	gid := ""
	if len(globalProjectID) > 0 {
		gid = strings.TrimSpace(globalProjectID[0])
	}
	payload := JoinTokenPayload{
		ServerURL:       serverURL,
		ProjectID:       projectID,
		GlobalProjectID: gid,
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
		CertFingerprint: strings.TrimSpace(certFingerprint),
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
	return GenerateAuthorityJoinTokenForCustodian(secret, identity, serverURL, custodianURL, tcAddr, tcPort, projectName, projectID, folderPath, access, recipientDID, expiresAt, "")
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

// ValidateJoinToken verifies a historical HMAC-signed invitation token.
//
// LEGACY CONFINEMENT (C-03 / D-24.3-05, decision of the owner 2026-12-05):
// HMAC historical links are kept ONLY to enter a project on this node. They
// are a courtesy door, never a grant: this wrapper must stay confined to the
// local join/accept entry points (projects.go ProjectJoinHandler and
// ProjectJoinAcceptHandler) and must never grant a new permission, never
// amplify payload.Access, never mint anything. Signature, expiry and scope
// are still verified, but everything beyond "you may enter" must come from
// the central grant validation (ValidateGrant / ValidateJoinTokenByDID) with
// the caller's own DID. Legacy HMAC links are scheduled for removal after
// 2026-12-05 (owner decision); no compatibility window is added elsewhere.
//
// A three-segment authority token (payload.HMAC.Ed25519) is NOT a legacy
// HMAC-only link for the purpose of new permissions: use ValidateGrant (or
// ValidateJoinTokenByDID) for anything beyond local entry. No parallel
// delegation is created (INV-10/16, D-24.3-05).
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
	// Single central validation: no parallel check remains. Callers that know
	// the calling DID and/or the expected project should call ValidateGrant /
	// ValidateJoinTokenGrant directly with those values so `aud` and scope are
	// checked too; this wrapper passes neither, which keeps every historical
	// consumer working while still verifying `iss`, signature, expiry and
	// non-empty `aud`.
	return ValidateJoinTokenGrant(token, "", 0)
}

// ValidateJoinTokenGrant parses an authority-signed three-segment token
// (payload.HMAC.Ed25519) and runs the single central ValidateGrant with the
// calling DID and expected project. Historical HMAC-only two-segment links
// are NOT accepted here (confined to local join/accept, ValidateJoinToken).
func ValidateJoinTokenGrant(token, callerDID string, expectedProjectID int64) (*JoinTokenPayload, error) {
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
	return ValidateGrant(payloadBytes, sigBytes, callerDID, expectedProjectID)
}

// ErrGrantAudienceMismatch is returned by ValidateGrant when `aud` does not
// match the calling DID: a token with `aud` ajeno is a 403, not a 401.
var ErrGrantAudienceMismatch = errors.New("la invitación está dirigida a otro destinatario (aud)")

// ErrGrantCertFingerprintMismatch is returned when the invitation's signed
// cert fingerprint does not match the certificate the collaborator is presented
// with. Regenerating the custodian certificate makes previously issued
// invitations stale until they are re-issued (D-24.3-06).
var ErrGrantCertFingerprintMismatch = errors.New("la huella del certificado no coincide con la invitación firmada; regenera o vuelve a emitir la invitación")

// ValidateGrantCertFingerprint compares the invitation's signed certificate
// fingerprint claim against the fingerprint of the certificate actually
// presented by the custodian. When the invitation carries a fingerprint claim,
// a mismatch (or a missing presented fingerprint) rejects trust. When the claim
// is empty, there is nothing to compare (legacy invite minted before TLS was
// active) and the check is a no-op. The fingerprint reuses caThumbprint's
// format (uppercase SHA-1 hex of the cert DER) so no format/algorithm changes.
func ValidateGrantCertFingerprint(claims *JoinTokenPayload, presentedFingerprint string) error {
	if claims == nil {
		return errors.New("invitación inválida")
	}
	expected := strings.TrimSpace(claims.CertFingerprint)
	if expected == "" {
		return nil
	}
	presented := strings.TrimSpace(presentedFingerprint)
	if presented == "" {
		return errors.New("no se pudo comprobar la huella del certificado del custodio")
	}
	if !strings.EqualFold(expected, presented) {
		return ErrGrantCertFingerprintMismatch
	}
	return nil
}

// ValidateJoinTokenGrantWithCert validates the authority-signed grant (central
// ValidateGrant) and then compares the signed certificate fingerprint claim
// against the certificate presented by the custodian. Use this at trust points
// where the collaborator has the presented certificate fingerprint.
func ValidateJoinTokenGrantWithCert(token, callerDID string, expectedProjectID int64, presentedCertFingerprint string) (*JoinTokenPayload, error) {
	claims, err := ValidateJoinTokenGrant(token, callerDID, expectedProjectID)
	if err != nil {
		return nil, err
	}
	if err := ValidateGrantCertFingerprint(claims, presentedCertFingerprint); err != nil {
		return nil, err
	}
	return claims, nil
}

// ValidateGrant is the SINGLE central validation of an authority-signed grant
// (C-03 / C-08, D-24.3-05). Every consumer of an authority-signed token must
// go through it; there is no parallel check and no second credential
// (INV-10/16). It reuses the existing Ed25519 verification and the expiry
// parsing of decodeJoinTokenPayload.
//
// payload       raw signed payload bytes (exactly what was signed).
// signature     Ed25519 signature over `payload` (must be ed25519.SignatureSize).
// callerDID     DID presenting the grant. When non-empty, `aud` MUST equal it
//
//	(case-insensitive, `did_ed25519_…` normalised to `did:ed25519:…`); a
//	token with `aud` ajeno is rejected. When empty, `aud` must still be
//	non-empty but matching cannot be checked here.
//
// expectedProjectID project scope. When > 0, `payload.ProjectID` MUST equal it
//
//	("alcance"); a token for another project is rejected.
//
// Verified on every call: `iss` non-empty and the Ed25519 signature verifies
// with the key derived from `iss`; `aud` non-empty (and matching `callerDID`
// when known); expiry `expires_at` RFC3339 present and not in the past; the
// project scope matches `expectedProjectID` when known; `access` scope, when
// present, is a known scope (rw/ro) and is never widened. Legacy HMAC-only
// links are NOT accepted here: no Ed25519 segment, no grant (INV-16).
func ValidateGrant(payload, signature []byte, callerDID string, expectedProjectID int64) (*JoinTokenPayload, error) {
	if len(payload) == 0 {
		return nil, errors.New("grant sin payload")
	}
	if len(signature) != ed25519.SignatureSize {
		return nil, errors.New("firma de la autoridad no válida")
	}
	// Expiry parsing reused from decodeJoinTokenPayload (`:209-222`).
	parsed, err := decodeJoinTokenPayload(payload)
	if err != nil {
		return nil, err
	}
	issuer := strings.TrimSpace(parsed.Issuer)
	if issuer == "" {
		return nil, errors.New("la invitación no identifica a la autoridad")
	}
	pub, err := crypto.PublicKeyFromUserID(issuer)
	if err != nil || !ed25519.Verify(pub, payload, signature) {
		return nil, errors.New("firma de la autoridad no válida")
	}
	audience := strings.TrimSpace(parsed.Audience)
	if audience == "" {
		return nil, errors.New("la invitación no tiene destinatario (aud)")
	}
	callerDID = strings.TrimSpace(callerDID)
	if callerDID != "" && !strings.EqualFold(normalizeInviteDID(audience), normalizeInviteDID(callerDID)) {
		return nil, ErrGrantAudienceMismatch
	}
	if expectedProjectID > 0 && parsed.ProjectID != expectedProjectID {
		return nil, errors.New("la invitación es para otro proyecto")
	}
	if scope := strings.TrimSpace(parsed.Access); scope != "" && scope != "rw" && scope != "ro" {
		return nil, errors.New("alcance de la invitación no válido")
	}
	return parsed, nil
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
