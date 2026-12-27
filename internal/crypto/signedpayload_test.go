package crypto

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"testing"
)

func signRawForTest(id *Identity, payload []byte) []byte {
	return ed25519.Sign(id.PrivateKey, payload)
}

func TestSignedPayloadRoundTrip(t *testing.T) {
	id, err := GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	p := SignedPayload{
		FromDID:     id.UserID,
		ToDID:       "did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		TS:          "2026-12-05T12:00:00Z",
		Nonce:       "nonce-abc",
		Token:       "tok",
		ServerURL:   "http://127.0.0.1:9091",
		ProjectID:   7,
		ProjectName: "Proyecto",
		FolderPath:  "/",
		Access:      "rw",
		ExpiresAt:   "2026-12-06T12:00:00Z",
		TcAddr:      "tcp.node.ts.net",
		TcPort:      9091,
		FromName:    "Alicia",
	}
	env, err := SignPayload(p, id.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	got, signer, err := VerifyEnvelope(env)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if signer != id.UserID {
		t.Fatalf("signer = %q, want %q", signer, id.UserID)
	}
	if got.ToDID != p.ToDID || got.Nonce != p.Nonce || got.ProjectID != p.ProjectID || got.ServerURL != p.ServerURL {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func TestSignedPayloadCanonicalStableOrder(t *testing.T) {
	id, _ := GenerateIdentity()
	p := SignedPayload{FromDID: id.UserID, ToDID: "x", TS: "t", Nonce: "n", ServerURL: "s", ProjectName: "p"}
	a, _ := CanonicalSignedPayload(p)
	b, _ := CanonicalSignedPayload(p)
	if string(a) != string(b) {
		t.Fatal("canonical bytes not stable")
	}
	// Field order is declaration order; from_did first.
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(a, &raw)
	if !json.Valid(a) {
		t.Fatal("canonical output is not valid JSON")
	}
	// Re-serializing a decoded copy yields identical bytes.
	var re SignedPayload
	_ = json.Unmarshal(a, &re)
	c, _ := CanonicalSignedPayload(re)
	if string(a) != string(c) {
		t.Fatalf("canonical re-serialization differs:\n%s\n%s", a, c)
	}
}

func TestSignedPayloadRejectsTamperedByte(t *testing.T) {
	id, _ := GenerateIdentity()
	p := SignedPayload{FromDID: id.UserID, ToDID: "did:x", TS: "2026-12-05T12:00:00Z", Nonce: "n", ProjectName: "Proyecto", ServerURL: "http://x"}
	env, err := SignPayload(p, id.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	payloadBytes, _ := base64.RawURLEncoding.DecodeString(env.Payload)
	sigBytes, _ := base64.RawURLEncoding.DecodeString(env.Signature)
	// Flip one byte inside the payload.
	tampered := append([]byte(nil), payloadBytes...)
	tampered[len(tampered)/2] ^= 0x01
	if _, _, err := VerifySignedPayload(tampered, sigBytes); err == nil {
		t.Fatal("tampered payload byte verified; want rejection")
	}
	// Flip one byte inside the signature.
	sigTampered := append([]byte(nil), sigBytes...)
	sigTampered[0] ^= 0x01
	if _, _, err := VerifySignedPayload(payloadBytes, sigTampered); err == nil {
		t.Fatal("tampered signature byte verified; want rejection")
	}
}

func TestSignedPayloadRejectsForeignKey(t *testing.T) {
	signer, _ := GenerateIdentity()
	other, _ := GenerateIdentity()
	// Payload claims signer's DID but is signed with a different key.
	p := SignedPayload{FromDID: signer.UserID, ToDID: "did:x", TS: "t", Nonce: "n"}
	payloadBytes, _ := CanonicalSignedPayload(p)
	sig := signRawForTest(other, payloadBytes)
	if _, _, err := VerifySignedPayload(payloadBytes, sig); err == nil {
		t.Fatal("foreign key verified; want rejection")
	}
}

func TestSignedPayloadRejectsUnsignedAndMissingSigner(t *testing.T) {
	id, _ := GenerateIdentity()
	payloadBytes, _ := CanonicalSignedPayload(SignedPayload{FromDID: id.UserID, TS: "t", Nonce: "n"})
	// No signature.
	if _, _, err := VerifySignedPayload(payloadBytes, nil); err == nil {
		t.Fatal("missing signature verified; want rejection")
	}
	if _, _, err := VerifyEnvelope(SignedEnvelope{Payload: base64.RawURLEncoding.EncodeToString(payloadBytes), Signature: ""}); err == nil {
		t.Fatal("empty signature envelope verified; want rejection")
	}
	// Missing signer DID.
	noSigner, _ := CanonicalSignedPayload(SignedPayload{TS: "t", Nonce: "n"})
	if _, _, err := VerifySignedPayload(noSigner, make([]byte, 64)); err == nil {
		t.Fatal("missing from_did verified; want rejection")
	}
}

func TestSignedPayloadIgnoresDeclaredFromDIDOutsideSignedPayload(t *testing.T) {
	id, _ := GenerateIdentity()
	other, _ := GenerateIdentity()
	p := SignedPayload{FromDID: id.UserID, ToDID: "did:x", TS: "t", Nonce: "n", ProjectName: "p"}
	env, err := SignPayload(p, id.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	// Inject a declared from_did outside the signed payload. It must be ignored.
	wire, _ := json.Marshal(map[string]interface{}{
		"payload":   env.Payload,
		"signature": env.Signature,
		"from_did":  other.UserID,
	})
	var parsed SignedEnvelope
	if err := json.Unmarshal(wire, &parsed); err != nil {
		t.Fatal(err)
	}
	_, signer, err := VerifyEnvelope(parsed)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if signer != id.UserID {
		t.Fatalf("signer = %q, want verified %q (declared from_did ignored)", signer, id.UserID)
	}
}

func TestSignedPayloadInvalidPrivateKeyLength(t *testing.T) {
	if _, err := SignPayload(SignedPayload{}, make([]byte, 3)); err == nil {
		t.Fatal("short private key accepted")
	}
}
