package crypto

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

// SignedPayload is the canonical, signable shape of an incoming share invitation
// (POST /api/network/share-incoming). Field order is fixed by declaration so a
// sender and a receiver canonicalize identically; the signature is verified over
// the exact canonical bytes. The signer DID (FromDID) is bound by the signature:
// it is read from inside the signed payload and used to pick the Ed25519 key,
// never trusted from any separate declared field.
//
// FromDID is the signer's existing identity ("did:ed25519:<base64url(pubkey)>"),
// ToDID must equal the receiver's local identity, TS is an RFC3339 timestamp,
// and Nonce is a per-sender unique anti-replay value. No new credential is
// minted; the signature reuses the node's existing Ed25519 identity.
type SignedPayload struct {
	FromDID     string `json:"from_did"`
	ToDID       string `json:"to_did"`
	TS          string `json:"ts"`
	Nonce       string `json:"nonce"`
	Token       string `json:"token"`
	ServerURL   string `json:"server_url"`
	// FromServerURL is the authority/owner's own URL, used as the return
	// address for the accept handshake (POST /api/project/join/accept). It is
	// kept separate from ServerURL, which for hosted projects names the
	// custodian's URL for dial-back and downloads. FromServerURL guarantees
	// the accept callback always reaches the authority that signed the token,
	// never the custodian.
	FromServerURL string `json:"from_server_url"`
	ProjectID   int64  `json:"project_id"`
	ProjectName string `json:"project_name"`
	FolderPath  string `json:"folder_path"`
	Access      string `json:"access"`
	ExpiresAt   string `json:"expires_at"`
	TcAddr      string `json:"tc_addr"`
	TcPort      int    `json:"tc_port"`
	FromName    string `json:"from_name"`
}

// SignedEnvelope is the wire form posted to share-incoming: the canonical
// payload encoded as base64url JSON, plus a base64url Ed25519 signature over
// those exact decoded bytes. Unknown extra fields are ignored, so a declared
// from_did or any other extra key outside the signed payload has no effect.
type SignedEnvelope struct {
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
}

// CanonicalSignedPayload returns the stable canonical bytes that are signed and
// verified. json.Marshal on a struct emits fields in declaration order with no
// insignificant whitespace; string fields are trimmed so incidental surrounding
// whitespace does not break verification.
func CanonicalSignedPayload(p SignedPayload) ([]byte, error) {
	p.FromDID = strings.TrimSpace(p.FromDID)
	p.ToDID = strings.TrimSpace(p.ToDID)
	p.TS = strings.TrimSpace(p.TS)
	p.Nonce = strings.TrimSpace(p.Nonce)
	p.Token = strings.TrimSpace(p.Token)
	p.ServerURL = strings.TrimSpace(p.ServerURL)
	p.FromServerURL = strings.TrimSpace(p.FromServerURL)
	p.ProjectName = strings.TrimSpace(p.ProjectName)
	p.FolderPath = strings.TrimSpace(p.FolderPath)
	p.Access = strings.TrimSpace(p.Access)
	p.ExpiresAt = strings.TrimSpace(p.ExpiresAt)
	p.TcAddr = strings.TrimSpace(p.TcAddr)
	p.FromName = strings.TrimSpace(p.FromName)
	return json.Marshal(p)
}

// SignPayload canonicalizes p, signs the canonical bytes with priv (the signer's
// existing Ed25519 private key), and returns the wire envelope. FromDID is not
// invented here: callers set p.FromDID to the signer's own identity, and
// verification re-derives the key from it, so it cannot be forged.
func SignPayload(p SignedPayload, priv ed25519.PrivateKey) (SignedEnvelope, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return SignedEnvelope{}, errors.New("invalid Ed25519 private key length")
	}
	payloadBytes, err := CanonicalSignedPayload(p)
	if err != nil {
		return SignedEnvelope{}, err
	}
	sig := ed25519.Sign(priv, payloadBytes)
	return SignedEnvelope{
		Payload:   base64.RawURLEncoding.EncodeToString(payloadBytes),
		Signature: base64.RawURLEncoding.EncodeToString(sig),
	}, nil
}

// VerifySignedPayload checks a raw canonical payload against a signature,
// deriving the Ed25519 public key from the payload's own FromDID DID. On
// success it returns the decoded payload and the verified signer DID. Any byte
// alteration in payloadBytes breaks verification. FromDID is never taken from a
// separate declared field: the returned signer DID comes only from the verified
// payload that the key was proven to control.
func VerifySignedPayload(payloadBytes, sigBytes []byte) (SignedPayload, string, error) {
	var p SignedPayload
	if err := json.Unmarshal(payloadBytes, &p); err != nil {
		return p, "", errors.New("invalid signed payload")
	}
	signer := strings.TrimSpace(p.FromDID)
	if signer == "" {
		return p, "", errors.New("la invitación no identifica al firmante")
	}
	pub, err := PublicKeyFromUserID(signer)
	if err != nil {
		return p, signer, errors.New("firma no válida")
	}
	if len(sigBytes) != ed25519.SignatureSize || !ed25519.Verify(pub, payloadBytes, sigBytes) {
		return p, signer, errors.New("firma no válida")
	}
	return p, signer, nil
}

// VerifyEnvelope decodes a SignedEnvelope and verifies it. The signature is
// checked over the exact decoded payload bytes; any byte change, an unsigned
// payload, a foreign key, or an altered signature is rejected.
func VerifyEnvelope(env SignedEnvelope) (SignedPayload, string, error) {
	var p SignedPayload
	if strings.TrimSpace(env.Payload) == "" || strings.TrimSpace(env.Signature) == "" {
		return p, "", errors.New("firma no válida: falta payload o firma")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(env.Payload))
	if err != nil {
		return p, "", errors.New("firma no válida: payload inválido")
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(env.Signature))
	if err != nil {
		return p, "", errors.New("firma no válida: firma inválida")
	}
	return VerifySignedPayload(payloadBytes, sigBytes)
}
