package server

// 24.7-03 (tracer): el token de invitación está ligado al DID del destinatario.
// ValidateJoinTokenGrant comprueba que el holder (callerDID) coincida con `aud`;
// si no coinciden, el canje falla con ErrGrantAudienceMismatch. No hay corte
// limpio de tokens bearer legacy: cuando no hay holder identificado (callerDID
// vacío) la comprobación de audiencia no se aplica y queda para la Opción B
// (período de gracia) del estudio D-24.7-03.

import (
	"encoding/base64"
	"errors"
	"testing"

	"espejosync/internal/crypto"
)

func encodeSignedToken(t *testing.T, raw []byte, sig []byte) string {
	t.Helper()
	return base64.RawURLEncoding.EncodeToString(raw) + "." +
		base64.RawURLEncoding.EncodeToString(sig) + "." +
		base64.RawURLEncoding.EncodeToString(sig)
}

func TestTokenBinding(t *testing.T) {
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	holder := "did:ed25519:holder-node"
	recipient := "did:ed25519:recipient-node"

	// holder == destinatario: el canje prosigue.
	raw, sig := mintGrantPayload(t, identity, baseGrantPayload(identity, recipient, 7))
	if _, err := ValidateJoinTokenGrant(encodeSignedToken(t, raw, sig), recipient, 7); err != nil {
		t.Fatalf("holder == destinatario rechazado: %v", err)
	}

	// holder ≠ destinatario: el canje falla con audiencia no válida.
	raw2, sig2 := mintGrantPayload(t, identity, baseGrantPayload(identity, recipient, 7))
	if _, err := ValidateJoinTokenGrant(encodeSignedToken(t, raw2, sig2), holder, 7); err == nil {
		t.Fatal("holder distinto al destinatario aceptado")
	} else if !errors.Is(err, ErrGrantAudienceMismatch) {
		t.Fatalf("esperado ErrGrantAudienceMismatch, obtuvo %v", err)
	}

	// titular no identificado (callerDID vacío): no se puede comprobar el holder,
	// el canje no se rechaza por audiencia (se valida iss, firma y expiración).
	if _, err := ValidateJoinTokenGrant(encodeSignedToken(t, raw, sig), "", 7); err != nil {
		t.Fatalf("sin titular identificado rechazado por audiencia: %v", err)
	}
}
