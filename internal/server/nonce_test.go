package server

// 24.3-02 (T-24.3-05/T-24.3-08): internal share-nonce table has a temporal
// window, uniqueness, and purge; no parallel credential. Purge removes expired
// nonces without touching live ones; a repeated nonce is rejected.

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"espejosync/internal/crypto"
)

func TestNonceTableWindowUniquenessAndPurge(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	now := time.Now()
	// Record a nonce with a short TTL.
	ok, err := d.ConsumeShareNonce("n1", "did:ed25519:alice", now, time.Minute)
	if err != nil || !ok {
		t.Fatalf("first consume: ok=%v err=%v", ok, err)
	}
	// Same (nonce, from_did) again -> repeat rejected.
	if ok, err := d.ConsumeShareNonce("n1", "did:ed25519:alice", now, time.Minute); err != nil || ok {
		t.Fatalf("repeat consume: ok=%v err=%v, want false", ok, err)
	}
	// Same nonce, different sender -> allowed (uniqueness is per sender).
	if ok, err := d.ConsumeShareNonce("n1", "did:ed25519:bob", now, time.Minute); err != nil || !ok {
		t.Fatalf("other sender same nonce: ok=%v err=%v", ok, err)
	}
	// A live nonce plus an expired one.
	if ok, _ := d.ConsumeShareNonce("live", "did:ed25519:alice", now, time.Hour); !ok {
		t.Fatal("live nonce not recorded")
	}
	if ok, _ := d.ConsumeShareNonce("expired", "did:ed25519:alice", now.Add(-2*time.Hour), time.Minute); !ok {
		t.Fatal("expired nonce not recorded")
	}

	before, err := d.ShareNonceCount()
	if err != nil {
		t.Fatal(err)
	}
	// Purge at a time when "expired" has elapsed but "n1"/"live" have not.
	removed, err := d.PurgeShareNonces(now)
	if err != nil {
		t.Fatal(err)
	}
	if removed < 1 {
		t.Fatalf("purge removed %d, want >=1 expired", removed)
	}
	after, _ := d.ShareNonceCount()
	if after >= before {
		t.Fatalf("count before=%d after=%d; expired not purged", before, after)
	}
	// "expired" row is gone; live rows remain. An expired nonce can be reused
	// after purge (it is no longer inside its window).
	if ok, err := d.ConsumeShareNonce("expired", "did:ed25519:alice", now, time.Hour); err != nil || !ok {
		t.Fatalf("expired nonce reuse after purge: ok=%v err=%v", ok, err)
	}
	// "live" is still present -> repeat rejected.
	if ok, _ := d.ConsumeShareNonce("live", "did:ed25519:alice", now, time.Hour); ok {
		t.Fatal("live nonce wrongly purged")
	}
}

func TestNonceRepeatedRejectedAndNotRecordedOnInvalidSignature(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	op, _ := d.CreateUser("op", "pass", "admin", 0)
	_ = d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10))
	_, srv, localDID := shareIncomingRig(t, d)
	sender, _ := crypto.GenerateIdentity()

	// Invalid signature (tampered) must NOT consume a nonce.
	p := projectSharePayload(localDID)
	bad := signedShareBodyNonce(t, sender, p, "must-not-record")
	bad[len(bad)-1] ^= 0x01
	if code := postShareIncoming(t, srv, bad); code != http.StatusUnauthorized {
		t.Fatalf("invalid sig: status=%d want 401", code)
	}
	if n, _ := d.ShareNonceCount(); n != 0 {
		t.Fatalf("nonce recorded on invalid signature: %d", n)
	}

	// Valid post records the nonce; repeat rejected.
	body := signedShareBodyNonce(t, sender, p, "record-once")
	if code := postShareIncoming(t, srv, body); code != http.StatusOK {
		t.Fatalf("valid: status=%d want 200", code)
	}
	if code := postShareIncoming(t, srv, body); code != http.StatusUnauthorized {
		t.Fatalf("repeated nonce: status=%d want 401", code)
	}
}
