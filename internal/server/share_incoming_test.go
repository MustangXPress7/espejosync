package server

// 24.3-02 (C-07 / D-24.3-01): POST /api/network/share-incoming is no longer a
// public unverified path. Every incoming invitation is a canonical payload
// signed with the sender's existing Ed25519 identity, verified in
// internal/crypto BEFORE anything is persisted:
//
//   - no signature / foreign key / one byte altered / old ts / repeated nonce -> 401, zero rows;
//   - from_did is derived from the verified signature, never a declared field;
//   - to_did must equal the local identity;
//   - D-0.2.0: an accepted (verified) connection hosts its projects even when
//     the declared server_url is unknown; unknown senders still land pending;
//   - a self-addressed share is rejected before any row is written;
//   - no auto-host without a verified contact;
//   - no new credential; no unsigned compatibility path.
//
// Tests run through a REAL http mux + real signature; nothing calls the handler
// directly and no rows are seeded to simulate production.

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

// signedShareBody builds a canonical signed share-incoming body for sender.
func signedShareBody(t *testing.T, sender *crypto.Identity, p crypto.SignedPayload) []byte {
	t.Helper()
	return signedShareBodyNonce(t, sender, p, "nonce-"+strconv.FormatInt(time.Now().UnixNano(), 10))
}

func signedShareBodyNonce(t *testing.T, sender *crypto.Identity, p crypto.SignedPayload, nonce string) []byte {
	t.Helper()
	if sender == nil {
		t.Fatal("nil sender")
	}
	p.FromDID = sender.UserID
	if strings.TrimSpace(p.TS) == "" {
		p.TS = time.Now().UTC().Format(time.RFC3339Nano)
	}
	p.Nonce = nonce
	env, err := crypto.SignPayload(p, sender.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// shareIncomingRig wires a real mux + server for share-incoming.
func shareIncomingRig(t *testing.T, d *db.Database) (*NetworkHandler, *httptest.Server, string) {
	t.Helper()
	h := newTestNetworkHandler(t, d)
	h.port = 9091
	local, err := NewIdentityHandler(d).GetOrCreateIdentity()
	if err != nil || local == nil {
		t.Fatalf("local identity: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/network/share-incoming", http.HandlerFunc(h.handleShareIncoming))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return h, srv, local.UserID
}

func postShareIncoming(t *testing.T, srv *httptest.Server, body []byte) int {
	t.Helper()
	resp, err := http.Post(srv.URL+"/api/network/share-incoming", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func ed25519SignRaw(id *crypto.Identity, payload []byte) []byte {
	return ed25519.Sign(id.PrivateKey, payload)
}

func countIncomingShares(t *testing.T, d *db.Database) int {
	t.Helper()
	shares, err := d.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	return len(shares)
}

func projectSharePayload(toDID string) crypto.SignedPayload {
	return crypto.SignedPayload{
		ToDID:       toDID,
		Token:       "join-token",
		ServerURL:   "http://127.0.0.1:9091",
		ProjectID:   42,
		ProjectName: "Proyecto",
		FolderPath:  "/",
		Access:      "rw",
		ExpiresAt:   time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		FromName:    "Alicia",
	}
}

// Bug 3: a node must not accept a share signed by itself and addressed to
// itself. Before the guard this created an unnamed contact that resolved to
// this same node ("the server registers itself as owner"). The rejection is
// before nonce persistence, so no share, contact or nonce row is left behind.
func TestShareIncomingRejectsSelfAddressedShare(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	_, srv, localDID := shareIncomingRig(t, d)
	ident, err := NewIdentityHandler(d).GetOrCreateIdentity()
	if err != nil || ident == nil {
		t.Fatalf("local identity: %v", err)
	}
	if !strings.EqualFold(ident.UserID, localDID) {
		t.Fatalf("rig DID %q != identity DID %q", localDID, ident.UserID)
	}
	p := projectSharePayload(localDID)
	p.FromName = "" // the self-contact appeared unnamed in Conexiones
	if code := postShareIncoming(t, srv, signedShareBody(t, ident, p)); code != http.StatusUnauthorized {
		t.Fatalf("self-addressed share = %d, want 401", code)
	}
	if n := countIncomingShares(t, d); n != 0 {
		t.Fatalf("self-addressed share stored %d share rows, want 0", n)
	}
	var contacts int
	if err := d.QueryRow(`SELECT COUNT(*) FROM contacts`).Scan(&contacts); err != nil {
		t.Fatal(err)
	}
	if contacts != 0 {
		t.Fatalf("self-addressed share created %d contact rows, want 0", contacts)
	}
}

// Tracer (Task 1): a single signed POST by the real mux verifies signature,
// derives from_did, checks to_did, enforces ts window + nonce uniqueness,
// persists the row pending, and does NOT auto-host in this slice.
func TestShareIncomingSignedHappyPath(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	op, err := d.CreateUser("op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	_, srv, localDID := shareIncomingRig(t, d)
	sender, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}

	nonce := "tracer-nonce-1"
	body := signedShareBodyNonce(t, sender, projectSharePayload(localDID), nonce)
	if code := postShareIncoming(t, srv, body); code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}

	shares, err := d.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	var found *db.IncomingShare
	for i := range shares {
		if shares[i].ProjectID == 42 {
			found = &shares[i]
		}
	}
	if found == nil {
		t.Fatal("signed invitation not persisted")
	}
	if found.Status != "pending" {
		t.Fatalf("status = %q, want pending", found.Status)
	}
	if found.FromDID != sender.UserID {
		t.Fatalf("from_did = %q, want verified signer %q", found.FromDID, sender.UserID)
	}
	// Nonce recorded for anti-replay.
	if n, err := d.ShareNonceCount(); err != nil || n < 1 {
		t.Fatalf("nonce table not populated: n=%d err=%v", n, err)
	}
	// No auto-host in this slice.
	if rows, _ := d.ListRemoteProjects(); len(rows) != 0 {
		t.Fatalf("auto-host not expected; remote_projects=%d", len(rows))
	}
}

// Task 2: the five cryptographic rejection cases -> 401 and zero rows.
func TestShareIncomingRejectsUnsignedForeignKeyTamperedStaleTsRepeatedNonce(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	op, _ := d.CreateUser("op", "pass", "admin", 0)
	_ = d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10))
	_, srv, localDID := shareIncomingRig(t, d)
	sender, _ := crypto.GenerateIdentity()

	before := countIncomingShares(t, d)

	// 1. no signature at all
	if code := postShareIncoming(t, srv, []byte(`{"token":"x","server_url":"http://x","project_id":1,"project_name":"P"}`)); code != http.StatusUnauthorized {
		t.Fatalf("no signature: status = %d, want 401", code)
	}
	// 2. foreign key: payload claims sender DID but signed with a different key
	foreign, _ := crypto.GenerateIdentity()
	p := projectSharePayload(localDID)
	p.FromDID = sender.UserID
	p.TS = time.Now().UTC().Format(time.RFC3339Nano)
	p.Nonce = "foreign-key-nonce"
	payloadBytes, _ := crypto.CanonicalSignedPayload(p)
	sig := ed25519SignRaw(foreign, payloadBytes)
	envBody, _ := json.Marshal(crypto.SignedEnvelope{
		Payload:   base64.RawURLEncoding.EncodeToString(payloadBytes),
		Signature: base64.RawURLEncoding.EncodeToString(sig),
	})
	if code := postShareIncoming(t, srv, envBody); code != http.StatusUnauthorized {
		t.Fatalf("foreign key: status = %d, want 401", code)
	}
	// 3. one byte altered in the signed payload
	env, err := crypto.SignPayload(p, sender.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.RawURLEncoding.DecodeString(env.Payload)
	if len(raw) == 0 {
		t.Fatal("empty payload")
	}
	// flip a byte inside the payload; re-encode; keep original signature
	raw[0] ^= 0x01
	tampered, _ := json.Marshal(crypto.SignedEnvelope{Payload: base64.RawURLEncoding.EncodeToString(raw), Signature: env.Signature})
	if code := postShareIncoming(t, srv, tampered); code != http.StatusUnauthorized {
		t.Fatalf("altered byte: status = %d, want 401", code)
	}
	// 4. ts outside window (stale)
	stale := projectSharePayload(localDID)
	stale.TS = time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	if code := postShareIncoming(t, srv, signedShareBodyNonce(t, sender, stale, "stale-nonce")); code != http.StatusUnauthorized {
		t.Fatalf("stale ts: status = %d, want 401", code)
	}
	// 4b. ts future-dated outside window
	future := projectSharePayload(localDID)
	future.TS = time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
	if code := postShareIncoming(t, srv, signedShareBodyNonce(t, sender, future, "future-nonce")); code != http.StatusUnauthorized {
		t.Fatalf("future ts: status = %d, want 401", code)
	}
	// 5. repeated nonce: first accepted, second rejected, still exactly one row added
	rep := projectSharePayload(localDID)
	rep.ProjectID = 4242
	rep.ProjectName = "Replay"
	b1 := signedShareBodyNonce(t, sender, rep, "repeat-nonce")
	if code := postShareIncoming(t, srv, b1); code != http.StatusOK {
		t.Fatalf("first repeated-nonce post: status = %d, want 200", code)
	}
	if code := postShareIncoming(t, srv, b1); code != http.StatusUnauthorized {
		t.Fatalf("repeated nonce: status = %d, want 401", code)
	}

	if got := countIncomingShares(t, d); got != before+1 {
		t.Fatalf("rows = %d, want %d (only the one valid share added; rejections create no rows)", got, before+1)
	}
}

// to_did must equal local identity.
func TestShareIncomingRejectsWrongToDID(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	op, _ := d.CreateUser("op", "pass", "admin", 0)
	_ = d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10))
	_, srv, _ := shareIncomingRig(t, d)
	sender, _ := crypto.GenerateIdentity()
	before := countIncomingShares(t, d)
	p := projectSharePayload("did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA") // not local
	if code := postShareIncoming(t, srv, signedShareBody(t, sender, p)); code != http.StatusUnauthorized {
		t.Fatalf("wrong to_did: status = %d, want 401", code)
	}
	if countIncomingShares(t, d) != before {
		t.Fatal("wrong to_did created a row")
	}
}

// from_did declared distinct from the signer is ignored; the verified DID prevails.
func TestShareIncomingFromDIDDerivedFromSignature(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	op, _ := d.CreateUser("op", "pass", "admin", 0)
	_ = d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10))
	_, srv, localDID := shareIncomingRig(t, d)
	sender, _ := crypto.GenerateIdentity()
	other, _ := crypto.GenerateIdentity()

	p := projectSharePayload(localDID)
	p.ProjectID = 77
	p.ProjectName = "DeclaredLie"
	p.FromDID = sender.UserID
	p.TS = time.Now().UTC().Format(time.RFC3339Nano)
	p.Nonce = "declared-lie-nonce"
	// Build a validly signed body, then inject a separate declared from_did lie.
	env, _ := crypto.SignPayload(p, sender.PrivateKey)
	wire, _ := json.Marshal(map[string]interface{}{
		"payload":   env.Payload,
		"signature": env.Signature,
		"from_did":  other.UserID, // declared, not signed, must be ignored
	})
	if code := postShareIncoming(t, srv, wire); code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	shares, _ := d.ListIncomingShares()
	for _, s := range shares {
		if s.ProjectID == 77 {
			if s.FromDID != sender.UserID {
				t.Fatalf("from_did = %q, want verified signer %q (declared ignored)", s.FromDID, sender.UserID)
			}
			return
		}
	}
	t.Fatal("row not found")
}

// D-0.2.0: a verified contact may declare any server_url and still get its
// project hosted, but the transport is pinned to the address on file. The
// trap must receive zero requests: no signed token and no download go to a
// sender-chosen URL (24.3 SSRF guard preserved).
func TestShareIncomingVerifiedContactUsesKnownAddress(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	op, _ := d.CreateUser("op", "pass", "admin", 0)
	_ = d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10))
	_ = d.SetSetting("server_mode", "1")
	_ = d.SetSetting("server_data_dir", t.TempDir())

	_, srv, localDID := shareIncomingRig(t, d)
	sender, _ := crypto.GenerateIdentity()

	// Trap server: any outgoing request here increments the counter.
	var trapHits int32
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&trapHits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer trap.Close()

	// Sender is a verified contact whose known address is a real URL, NOT the trap.
	known := "http://127.0.0.1:9091"
	if _, err := d.UpsertContactByDID(op.ID, sender.UserID, "Alicia", "", known); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactVerified(op.ID, sender.UserID); err != nil {
		t.Fatal(err)
	}

	p := projectSharePayload(localDID)
	p.ProjectID = 99
	p.ProjectName = "Trampa"
	p.ServerURL = trap.URL // chosen by sender; not a known address of the verified contact
	if code := postShareIncoming(t, srv, signedShareBody(t, sender, p)); code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (pending stored)", code)
	}
	// allow any background hosting hop to fire
	time.Sleep(700 * time.Millisecond)

	if got := atomic.LoadInt32(&trapHits); got != 0 {
		t.Fatalf("trap server received %d requests, want 0 (transport must use the known address)", got)
	}
	var share *db.IncomingShare
	shares, _ := d.ListIncomingShares()
	for i := range shares {
		if shares[i].ProjectID == 99 {
			share = &shares[i]
		}
	}
	if share == nil {
		t.Fatal("row not stored")
	}
	if share.FromURL != known {
		t.Fatalf("stored from_url = %q, want verified contact address %q", share.FromURL, known)
	}
}

// server_url conocido + contacto verificado: flujo normal; sin regresión de la conexión mutua.
func TestShareIncomingServerURLKnownCorroborated(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	op, _ := d.CreateUser("op", "pass", "admin", 0)
	_ = d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10))
	_, srv, localDID := shareIncomingRig(t, d)
	sender, _ := crypto.GenerateIdentity()

	known := "http://authority.example:9091"
	if _, err := d.UpsertContactByDID(op.ID, sender.UserID, "Alicia", "", known); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactVerified(op.ID, sender.UserID); err != nil {
		t.Fatal(err)
	}
	p := projectSharePayload(localDID)
	p.ProjectID = 100
	p.ServerURL = known + "/" // trailing slash tolerated
	if code := postShareIncoming(t, srv, signedShareBody(t, sender, p)); code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if countIncomingShares(t, d) < 1 {
		t.Fatal("known server_url not stored")
	}
}

// No auto-host without a verified contact, even with a valid signature.
func TestShareIncomingNoAutoHostUnknownSender(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	op, _ := d.CreateUser("op", "pass", "admin", 0)
	_ = d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10))
	_ = d.SetSetting("server_mode", "1")
	_ = d.SetSetting("server_data_dir", t.TempDir())
	_, srv, localDID := shareIncomingRig(t, d)
	sender, _ := crypto.GenerateIdentity() // unknown DID, not a contact

	p := projectSharePayload(localDID)
	p.ProjectID = 55
	p.ServerURL = "http://127.0.0.1:9091"
	if code := postShareIncoming(t, srv, signedShareBody(t, sender, p)); code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (pending)", code)
	}
	time.Sleep(500 * time.Millisecond)
	if rows, _ := d.ListRemoteProjects(); len(rows) != 0 {
		t.Fatalf("unknown sender auto-hosted; remote_projects=%d", len(rows))
	}
}

// INV-09: the mutual two-node connection flow stays green with the new guard.
func TestShareIncomingMutualConnection(t *testing.T) {
	TestContactRequestHTTPFlow(t)
}
