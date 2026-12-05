package server

// CR-09-01 / 23.18 (23.18-16): there is no parallel delegation TTL any more.
// The parked token IS the grant and carries its own expiry, audience and
// authority signature. These tests replace the old injectable-clock / deferred
// delegation checks with negative-token checks through the real mux and Basic
// Auth: a tampered, expired, wrong-audience or wrong-project token is refused
// with 403 and parks zero rows.

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestDeferredInviteRejectsInvalidTokens locks the verification surface of the
// single grant: the Ed25519 signature, the expiry, the addressed DID and the
// project id are all mandatory. A row window never turns an invalid token into
// a parked invitation (INV-01/10/16).
func TestDeferredInviteRejectsInvalidTokens(t *testing.T) {
	r := bootCardInviteRig(t)

	valid, err := GenerateAuthorityJoinToken([]byte("authority-only-secret"), r.identity,
		r.custURL, r.custURL, r.project.Name, r.project.ID, "/", "rw",
		cardInviteRecipient, r.custodian.database.ParkingExpiry(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateJoinTokenByDID(valid); err != nil {
		t.Fatalf("fixture token is not a valid authority grant: %v", err)
	}

	// Corrupt a real byte of the Ed25519 signature, keeping the payload
	// untouched (flipping a base64 character can hit unused padding bits).
	parts := strings.Split(valid, ".")
	if len(parts) != 3 {
		t.Fatalf("fixture token has %d segments, want 3", len(parts))
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	sig[0] ^= 0x01
	tampered := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(sig)

	expired, err := GenerateAuthorityJoinToken([]byte("authority-only-secret"), r.identity,
		r.custURL, r.custURL, r.project.Name, r.project.ID, "/", "rw",
		cardInviteRecipient, time.Now().Add(-time.Minute), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	wrongAudience, err := GenerateAuthorityJoinToken([]byte("authority-only-secret"), r.identity,
		r.custURL, r.custURL, r.project.Name, r.project.ID, "/", "rw",
		"did_ed25519_another_collaborator", r.custodian.database.ParkingExpiry(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	wrongProject, err := GenerateAuthorityJoinToken([]byte("authority-only-secret"), r.identity,
		r.custURL, r.custURL, r.project.Name, r.project.ID+1, "/", "rw",
		cardInviteRecipient, r.custodian.database.ParkingExpiry(), "", 0)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name      string
		token     string
		recipient string
	}{
		{"tampered signature", tampered, cardInviteRecipient},
		{"expired token", expired, cardInviteRecipient},
		{"wrong audience", wrongAudience, cardInviteRecipient},
		{"wrong project", wrongProject, cardInviteRecipient},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.custMux.ServeHTTP(rec, invitePushRequest(t, r.project.ID, tc.token, tc.recipient,
				cardInviteSyncUser, cardInviteSyncPass))
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403: %s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), "invitación no válida o caducada") {
				t.Errorf("error body = %s, want the Spanish invitation error", rec.Body.String())
			}
			var rows int
			if err := r.custodian.database.QueryRow(
				`SELECT COUNT(*) FROM parking WHERE kind = 'project_invite'`).Scan(&rows); err != nil {
				t.Fatal(err)
			}
			if rows != 0 {
				t.Fatalf("invalid token parked %d rows, want 0", rows)
			}
		})
	}

	// The grant itself is still usable: the same token the negative cases
	// derived from parks exactly one row once presented without a defect.
	rec := httptest.NewRecorder()
	r.custMux.ServeHTTP(rec, invitePushRequest(t, r.project.ID, valid, cardInviteRecipient,
		cardInviteSyncUser, cardInviteSyncPass))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("valid grant status = %d, want 202: %s", rec.Code, rec.Body.String())
	}
	assertSingleParkedGrant(t, r.custodian.database, r.project.ID,
		r.identity.UserID, cardInviteRecipient, "")
}

// TestDeferredInviteGrantExpiryFollowsParkingWindow pins the single TTL: the
// signed token expires with the parking retention, so a late wake still has a
// valid grant without a second, separately aligned credential.
func TestDeferredInviteGrantExpiryFollowsParkingWindow(t *testing.T) {
	r := bootCardInviteRig(t)
	invite := r.invite(t, r.custURL)
	token, _ := invite["token"].(string)
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil {
		t.Fatalf("invite token is not an authority grant: %v", err)
	}
	var rowExpires string
	if err := r.custodian.database.QueryRow(
		`SELECT expires_at FROM parking WHERE kind = 'project_invite'`).Scan(&rowExpires); err != nil {
		t.Fatalf("parked row: %v", err)
	}
	grantExp, err := time.Parse(time.RFC3339, claims.ExpiresAt)
	if err != nil {
		t.Fatalf("grant expiry %q: %v", claims.ExpiresAt, err)
	}
	rowExp, err := time.Parse(time.RFC3339, strings.TrimSpace(rowExpires))
	if err != nil {
		t.Fatalf("parking expiry %q: %v", rowExpires, err)
	}
	if delta := grantExp.Sub(rowExp); delta > 2*time.Minute || delta < -2*time.Minute {
		t.Errorf("grant expiry %s drifted from parking retention %s (delta %s)", grantExp, rowExp, delta)
	}
	// A grant minted past its own exp is rejected by the verifier itself —
	// no injectable clock is needed.
	expired, err := GenerateAuthorityJoinToken([]byte("authority-only-secret"), r.identity,
		r.custURL, r.custURL, r.project.Name, r.project.ID, "/", "rw",
		cardInviteRecipient, time.Now().Add(-time.Second), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateJoinTokenByDID(expired); err == nil {
		t.Fatal("an expired authority grant must still be rejected")
	}
}
