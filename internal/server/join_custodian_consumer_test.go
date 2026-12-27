package server

// 23.18-15 (G-23.18-1, consumer half): with the authority down, the offline
// accept must persist the custodian's signed URL / Tailcat identity / port in
// remote_projects. The legacy share.TcAddr belongs to the dead owner and must
// never become the remote project's dial address. Everything here goes through
// registerRoutes, the real gate cookie and real syncAuth — no direct handler
// call, no injected user-id context and no hand-seeded remote row.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func TestOfflineAcceptStoresSignedCustodianIdentity(t *testing.T) {
	r := bootCardInviteRig(t)

	// Authority and custodian are different nodes with different identities.
	custodianIdent, err := NewIdentityHandler(r.custodian.database).GetOrCreateIdentity()
	if err != nil || custodianIdent == nil {
		t.Fatalf("custodian identity: %v", err)
	}
	if strings.EqualFold(custodianIdent.UserID, r.identity.UserID) {
		t.Fatal("authority and custodian identities must differ for this regression")
	}

	// The expected triple comes from the production hosting row written by
	// AddRemoteProject, not from a literal in the assertion.
	hosted, err := r.owner.database.GetRemoteProjectByProjectID(r.project.ID)
	if err != nil || hosted == nil {
		t.Fatalf("hosting row: %v", err)
	}
	wantURL, wantTcAddr, wantTcPort := hosted.ServerURL, hosted.TailcatAddr, hosted.TailcatPort
	if strings.TrimSpace(wantURL) == "" || strings.TrimSpace(wantTcAddr) == "" || wantTcPort == 0 {
		t.Fatalf("hosting row has no custodian triple: url=%q tc=%q port=%d", wantURL, wantTcAddr, wantTcPort)
	}

	// The invite is minted by the authority through its real mux and parked in
	// the custodian by the authenticated push-to-server hop (syncAuth).
	invite := r.invite(t, wantURL)
	if invite["parked"] != true {
		t.Fatalf("invite response = %+v, want parked=true", invite)
	}
	grant, _ := invite["token"].(string)
	grantClaims, err := ValidateJoinTokenByDID(grant)
	if err != nil || grantClaims == nil {
		t.Fatalf("parked grant does not verify: %v", err)
	}
	if grantClaims.CustodianURL != wantURL || grantClaims.CustodianTcAddr != wantTcAddr || grantClaims.CustodianTcPort != wantTcPort {
		t.Fatalf("parked grant triple = %q/%q/%d, want %q/%q/%d",
			grantClaims.CustodianURL, grantClaims.CustodianTcAddr, grantClaims.CustodianTcPort,
			wantURL, wantTcAddr, wantTcPort)
	}

	// The owner is down. Its own Tailcat identity is deliberately distinct
	// from the custodian's: the legacy share.TcAddr must not survive into the
	// remote row. The grant carries the signed custodian triple explicitly.
	const deadAuthorityURL = "http://127.0.0.1:1"
	const deadOwnerTcAddr = "tcpDeadOwnerConsumer.espejosync"
	const deadOwnerTcPort = 7777
	acceptToken, err := GenerateAuthorityJoinTokenForCustodian([]byte("authority-only-join-secret"),
		r.identity, deadAuthorityURL, wantURL, wantTcAddr, wantTcPort,
		r.project.Name, r.project.ID, "/", "rw", custodianIdent.UserID, r.custodian.database.ParkingExpiry(), "")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ValidateJoinTokenByDID(acceptToken)
	if err != nil || claims == nil {
		t.Fatalf("accept grant does not verify: %v", err)
	}
	if !strings.EqualFold(claims.Issuer, r.identity.UserID) ||
		!strings.EqualFold(claims.Audience, custodianIdent.UserID) ||
		claims.ProjectID != r.project.ID {
		t.Fatalf("accept grant claims = iss %q aud %q project %d", claims.Issuer, claims.Audience, claims.ProjectID)
	}
	if claims.CustodianURL != wantURL || claims.CustodianTcAddr != wantTcAddr || claims.CustodianTcPort != wantTcPort {
		t.Fatalf("accept grant triple = %q/%q/%d, want the custodian's", claims.CustodianURL, claims.CustodianTcAddr, claims.CustodianTcPort)
	}
	// A tampered signature must not unlock the custodian triple: the offline
	// verifier stays mandatory (the mux-level auth gates are pinned by
	// TestTokenReadAuth in the same targeted suite).
	parts := strings.Split(acceptToken, ".")
	if len(parts) != 3 || parts[2] == "" {
		t.Fatalf("accept grant is not a three-segment signed token")
	}
	flip := byte('A')
	if parts[2][0] == 'A' {
		flip = 'B'
	}
	tampered := parts[0] + "." + parts[1] + "." + string(flip) + parts[2][1:]
	if _, err := ValidateJoinTokenByDID(tampered); err == nil {
		t.Error("tampered authority signature was accepted by the offline verifier")
	}

	share, err := r.custodian.database.CreateIncomingShare(acceptToken, "Autoridad", deadAuthorityURL,
		r.project.ID, r.project.Name, "/", "rw", time.Now().Add(30*time.Minute), deadOwnerTcAddr, deadOwnerTcPort, r.identity.UserID)
	if err != nil {
		t.Fatal(err)
	}

	// Fail every live dial immediately; the offline verifier must redeem the
	// token locally. The pull is stubbed so no real bytes are fetched.
	r.custodian.network.testDialContext = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("autoridad apagada")
	}
	pulled := make(chan struct{}, 1)
	r.custodian.network.testPullChanges = func(*db.RemoteProject, int64) (int, error) {
		pulled <- struct{}{}
		return 1, nil
	}

	acceptBody, _ := json.Marshal(map[string]interface{}{
		"share_id":   share.ID,
		"local_path": mustAcceptDir(t, "join-custodian-consumer"),
	})
	req := httptest.NewRequest(http.MethodPost, "/api/network/shares/accept", bytes.NewReader(acceptBody))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: r.custCookie})
	rec := httptest.NewRecorder()
	r.custMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("offline accept status = %d, body = %s", rec.Code, rec.Body.String())
	}
	select {
	case <-pulled:
	case <-time.After(5 * time.Second):
		t.Fatal("first pull was not scheduled")
	}

	rp, err := r.custodian.database.GetRemoteProjectByProjectID(r.project.ID)
	if err != nil || rp == nil {
		t.Fatalf("remote row after accept: %v", err)
	}
	if rp.ServerURL != wantURL {
		t.Errorf("remote server_url = %q, want the custodian %q", rp.ServerURL, wantURL)
	}
	if rp.TailcatAddr != wantTcAddr {
		t.Errorf("remote tailcat_addr = %q, want the custodian %q (dead owner %q must not be stored)", rp.TailcatAddr, wantTcAddr, deadOwnerTcAddr)
	}
	if rp.TailcatPort != wantTcPort {
		t.Errorf("remote tailcat_port = %d, want the custodian %d", rp.TailcatPort, wantTcPort)
	}
	if rp.TailcatAddr == deadOwnerTcAddr || rp.TailcatPort == deadOwnerTcPort {
		t.Errorf("remote row carries the dead owner's Tailcat identity: %q/%d", rp.TailcatAddr, rp.TailcatPort)
	}
	if !strings.Contains(rec.Body.String(), r.identity.UserID) {
		t.Errorf("accept response lost the verified authority DID %q: %s", r.identity.UserID, rec.Body.String())
	}
}
