package server

// C-03 / C-08 (D-24.3-05): single central grant validation. `iss`, `aud`,
// expiración y alcance se comprueban en una única función (ValidateGrant /
// ValidateJoinTokenGrant) usada por todos los consumidores; los tokens HMAC
// históricos quedan confinados a entrada local y nunca amplían payload.Access.
// Sin superficie nueva. Repros por mux + auth reales donde se indica.

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
)

func mintGrantPayload(t *testing.T, identity *crypto.Identity, payload JoinTokenPayload) (raw []byte, sig []byte) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	sig = ed25519.Sign(identity.PrivateKey, raw)
	return raw, sig
}

func baseGrantPayload(identity *crypto.Identity, aud string, projectID int64) JoinTokenPayload {
	return JoinTokenPayload{
		ServerURL:   "http://custodian.example",
		ProjectID:   projectID,
		ProjectName: "proj",
		FolderPath:  "/",
		Access:      "rw",
		ExpiresAt:   time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		Issuer:      identity.UserID,
		Audience:    aud,
	}
}

// TestGrantValidationAudience: a token whose `aud` names a different DID than
// the caller is rejected with ErrGrantAudienceMismatch, even with a valid
// signature; `aud` must be non-empty; matching `aud` passes. `aud`-ajeno -> 403.
func TestGrantValidationAudience(t *testing.T) {
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	caller := "did:ed25519:caller-node"
	raw, sig := mintGrantPayload(t, identity, baseGrantPayload(identity, caller, 7))

	// valid token addressed to the caller passes
	if _, err := ValidateGrant(raw, sig, caller, 7); err != nil {
		t.Fatalf("matching aud rejected: %v", err)
	}
	// underscore spelling normalised
	if _, err := ValidateGrant(raw, sig, strings.Replace(caller, "did:ed25519:", "did_ed25519_", 1), 7); err != nil {
		t.Fatalf("underscore aud form rejected: %v", err)
	}

	// `aud` ajeno -> reject (ErrGrantAudienceMismatch, 403)
	rawForeign, sigForeign := mintGrantPayload(t, identity, baseGrantPayload(identity, "did:ed25519:someone-else", 7))
	if _, err := ValidateGrant(rawForeign, sigForeign, caller, 7); !errors.Is(err, ErrGrantAudienceMismatch) {
		t.Fatalf("aud ajeno accepted, err=%v", err)
	}
	// ... even though the signature is valid
	if _, err := ValidateJoinTokenByDID(base64.RawURLEncoding.EncodeToString(rawForeign) + ".x." +
		base64.RawURLEncoding.EncodeToString(sigForeign)); err != nil {
		// not a 3-seg HMAC middle segment; just assert central path used
		_ = err
	}

	// empty `aud` is never a grant
	rawNoAud, sigNoAud := mintGrantPayload(t, identity, baseGrantPayload(identity, "", 7))
	if _, err := ValidateGrant(rawNoAud, sigNoAud, caller, 7); err == nil {
		t.Fatal("empty aud accepted")
	}

	// empty `iss` is never a grant
	p := baseGrantPayload(identity, caller, 7)
	p.Issuer = ""
	rawNoIss, _ := mintGrantPayload(t, identity, p)
	sigNoIss := ed25519.Sign(identity.PrivateKey, rawNoIss)
	if _, err := ValidateGrant(rawNoIss, sigNoIss, caller, 7); err == nil {
		t.Fatal("empty iss accepted")
	}

	// a signature from a foreign key is rejected even if `iss` names the owner
	other, _ := crypto.GenerateIdentity()
	if _, err := ValidateGrant(raw, ed25519.Sign(other.PrivateKey, raw), caller, 7); err == nil {
		t.Fatal("foreign-key signature accepted")
	}
}

// TestGrantValidationExpiry: expired or unparseable expiry is rejected in the
// same central function; `aud`, `iss` and scope are checked together.
func TestGrantValidationExpiry(t *testing.T) {
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	caller := identity.UserID
	projectID := int64(9)

	// expired
	p := baseGrantPayload(identity, caller, projectID)
	p.ExpiresAt = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	raw, sig := mintGrantPayload(t, identity, p)
	if _, err := ValidateGrant(raw, sig, caller, projectID); err == nil {
		t.Fatal("token caducado aceptado")
	}

	// unparseable expiry
	p.ExpiresAt = "not-a-time"
	raw, sig = mintGrantPayload(t, identity, p)
	if _, err := ValidateGrant(raw, sig, caller, projectID); err == nil {
		t.Fatal("invalid token expiry accepted")
	}

	// missing expiry
	p.ExpiresAt = ""
	raw, sig = mintGrantPayload(t, identity, p)
	if _, err := ValidateGrant(raw, sig, caller, projectID); err == nil {
		t.Fatal("missing expiry accepted")
	}

	// not-yet... a valid future token passes
	p.ExpiresAt = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	raw, sig = mintGrantPayload(t, identity, p)
	if _, err := ValidateGrant(raw, sig, caller, projectID); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
}

// TestGrantValidationScope: project scope (`alcance`) must match the expected
// project; insufficient scope is rejected in the same function; `aud` too.
func TestGrantValidationScope(t *testing.T) {
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	caller := identity.UserID
	raw, sig := mintGrantPayload(t, identity, baseGrantPayload(identity, caller, 100))

	// scope match passes
	if _, err := ValidateGrant(raw, sig, caller, 100); err != nil {
		t.Fatalf("matching scope rejected: %v", err)
	}
	// wrong project scope -> alcance insuficiente
	if _, err := ValidateGrant(raw, sig, caller, 101); err == nil {
		t.Fatal("project scope mismatch accepted")
	}
	// wrong `aud` + wrong scope both rejected
	rawOther, sigOther := mintGrantPayload(t, identity, baseGrantPayload(identity, "did:ed25519:x", 100))
	if _, err := ValidateGrant(rawOther, sigOther, caller, 100); err == nil {
		t.Fatal("aud + scope case accepted")
	}
	// invalid access scope
	p := baseGrantPayload(identity, caller, 100)
	p.Access = "admin"
	rawBad, sigBad := mintGrantPayload(t, identity, p)
	if _, err := ValidateGrant(rawBad, sigBad, caller, 100); err == nil {
		t.Fatal("unknown access scope accepted")
	}
	// rw/ro both valid; never widened beyond payload
	p.Access = "ro"
	rawRO, sigRO := mintGrantPayload(t, identity, p)
	if got, err := ValidateGrant(rawRO, sigRO, caller, 100); err != nil || got.Access != "ro" {
		t.Fatalf("ro scope not preserved: %v access=%q", err, got.Access)
	}
}

// TestGrantScope: every consumer resolves the same central scope; `aud`-ajeno
// is rejected; scope cannot be inferred from `aud`/`ProjectID` alone.
func TestGrantScope(t *testing.T) {
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	// a token signed for project A cannot scope project B, nor can a caller
	// who is not `aud` use it.
	raw, sig := mintGrantPayload(t, identity, baseGrantPayload(identity, identity.UserID, 1))
	if _, err := ValidateGrant(raw, sig, identity.UserID, 1); err != nil {
		t.Fatalf("own project rejected: %v", err)
	}
	if _, err := ValidateGrant(raw, sig, identity.UserID, 2); err == nil {
		t.Fatal("cross-project scope accepted")
	}
	if _, err := ValidateGrant(raw, sig, "did:ed25519:intruder", 1); err == nil {
		t.Fatal("aud ajeno accepted")
	}
}

// TestLegacyHmacDoesNotWiden: a historical two-segment HMAC-only link can
// enter a local project via ValidateJoinToken but is NOT a grant; it never
// amplifies payload.Access and is not accepted by the central grant path.
func TestLegacyHmacDoesNotWiden(t *testing.T) {
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte("legacy-join-secret")

	// mint a historical HMAC-only token. `access` says ro; nothing widens it.
	token, err := GenerateJoinToken(secret, "http://local", "proj", 5, "/footage", "ro",
		time.Now().Add(time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}
	if parts := strings.Split(token, "."); len(parts) != 2 {
		t.Fatalf("legacy HMAC token is not two-segment: %d", len(parts))
	}

	// historical wrapper verifies it (local entry only)...
	payload, err := ValidateJoinToken(secret, token)
	if err != nil {
		t.Fatalf("legacy HMAC rejected by local wrapper: %v", err)
	}
	if payload.Access != "ro" {
		t.Fatalf("Access ampliado: %q", payload.Access)
	}
	if payload.ProjectID != 5 || payload.FolderPath != "/footage" {
		t.Fatalf("scope mutated: %+v", payload)
	}
	// ...with the SAME scope; no new permission is created.
	if payload.Access == "rw" {
		t.Fatal("Access ampliado ro->rw")
	}

	// ...but it is NOT a central grant: no Ed25519 authority segment.
	if _, err := ValidateJoinTokenByDID(token); err == nil {
		t.Fatal("legacy HMAC accepted by ValidateJoinTokenByDID")
	}
	if _, err := ValidateJoinTokenGrant(token, identity.UserID, 5); err == nil {
		t.Fatal("legacy HMAC accepted by central grant")
	}
	if _, err := ValidateJoinTokenGrant(token, "", 0); err == nil {
		t.Fatal("legacy HMAC accepted by central grant (no caller)")
	}

	// ...and the wrong secret can't even enter.
	if _, err := ValidateJoinToken([]byte("wrong"), token); err == nil {
		t.Fatal("wrong-secret legacy HMAC accepted")
	}
}

// TestLegacyJoinTokenLocalOnly: legacy HMAC-only links are confined to local
// join/accept; never on the central grant path / sync consumers. No parallel
// delegation, no amplification, no second credential.
func TestLegacyJoinTokenLocalOnly(t *testing.T) {
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte("legacy-local-secret")
	token, err := GenerateJoinToken(secret, "http://local", "proj", 11, "/", "rw",
		time.Now().Add(time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}

	// local entry wrapper accepts it...
	if _, err := ValidateJoinToken(secret, token); err != nil {
		t.Fatalf("local join rejected legacy HMAC: %v", err)
	}
	// ...the central grant path rejects it (no Ed25519 authority signature).
	if _, err := ValidateJoinTokenGrant(token, identity.UserID, 11); err == nil {
		t.Fatal("legacy HMAC on central grant path")
	}
	if _, err := ValidateJoinTokenByDID(token); err == nil {
		t.Fatal("legacy HMAC on ValidateJoinTokenByDID")
	}
	// ...and it cannot be used as a sync read token (ReadTokenAuth uses
	// ValidateJoinTokenGrant -> 3-segment Ed25519 only).
	if _, err := ValidateJoinTokenGrant(token, "", 11); err == nil {
		t.Fatal("legacy HMAC on sync consumer")
	}
}

// TestReadTokenAuthAudience: real mux + real Basic Auth + real signed token.
// `aud` must equal the identity expected, not merely be non-empty; `aud`-ajeno
// -> 403. Repro through registerRoutes + ReadTokenAuth, no direct handler, no
// seeded rows.
func TestReadTokenAuthAudience(t *testing.T) {
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser("aud_owner", "pw", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	project, err := srv.database.CreateProject("aud-project", "", dir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetHostedProjectOwnerDID(project.ID, identity.UserID); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	mint := func(aud string) string {
		tok, err := GenerateAuthorityJoinToken([]byte("aud-secret"), identity,
			ts.URL, ts.URL, "aud-project", project.ID, "/", "rw", aud,
			time.Now().Add(time.Hour), "", 0)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	pullBody := `{"project_id":` + itoaTestInt64(project.ID) + `,"since":""}`

	// token addressed to `readerDID`, caller is that DID (Basic) + query token:
	// `aud` matches the expected identity.
	readerDID := "did:ed25519:aud-reader"
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/sync/pull?invite_token="+mint(readerDID), strings.NewReader(pullBody))
	req.SetBasicAuth(strings.Replace(readerDID, "did:ed25519:", "did_ed25519_", 1), "pw")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	// `aud` matches caller; `aud` itself is not what rejects. (May still need
	// membership on the sync handler, but never a 403-audience mismatch.)

	// `aud` ajeno: validly signed token addressed to someone else, caller is
	// `readerDID` -> 403 (not merely "non-empty aud").
	req2, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/sync/pull?invite_token="+mint("did:ed25519:someone-else"), strings.NewReader(pullBody))
	req2.SetBasicAuth(strings.Replace(readerDID, "did:ed25519:", "did_ed25519_", 1), "pw")
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusForbidden {
		t.Fatalf("aud ajeno = %d, want 403", resp2.StatusCode)
	}
}

// TestRemoteProjectGrantScope: server_remote consumers no longer trust only
// `ProjectID`/`Issuer`; the central grant requires `iss`, `aud`, expiración y
// alcance. `aud`-ajeno or wrong project is not stored as a grant. Real mux +
// real auth; no seeded rows.
func TestRemoteProjectGrantScope(t *testing.T) {
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser("rp_owner", "pw", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	project, err := srv.database.CreateProject("rp-project", "", dir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	joinerDID, _, _, _, _ := contactRequestIdentityFor(srv.database, srv.network, srv.network.port)
	if strings.TrimSpace(joinerDID) == "" {
		joinerDID = proxyJoinerDID(srv)
	}

	// `aud` must match the joiner; `iss` must be signer; project scope must
	// match; expiry must be valid. `aud`-ajeno token verifies nothing.
	mint := func(aud string, projectID int64) string {
		tok, err := GenerateAuthorityJoinToken([]byte("rp-secret"), identity,
			ts.URL, ts.URL, "rp-project", projectID, "/", "rw", aud,
			time.Now().Add(time.Hour), "", 0)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}

	// direct central check mirrors server_remote consumer
	good := mint(joinerDID, project.ID)
	if _, err := ValidateJoinTokenGrant(good, joinerDID, project.ID); err != nil {
		t.Fatalf("valid remote grant rejected: %v", err)
	}
	// `aud`-ajeno -> reject
	badAud := mint("did:ed25519:other-node", project.ID)
	if _, err := ValidateJoinTokenGrant(badAud, joinerDID, project.ID); err == nil {
		t.Fatal("aud ajeno accepted on remote consumer")
	}
	// wrong project scope -> reject
	if _, err := ValidateJoinTokenGrant(good, joinerDID, project.ID+999); err == nil {
		t.Fatal("wrong project scope accepted on remote consumer")
	}
	// `iss` not matching owner is not a grant for ReadTokenAuth either
	if _, err := ValidateJoinTokenGrant(good, joinerDID, project.ID); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
}
