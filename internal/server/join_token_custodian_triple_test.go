package server

// G-23.18-1 contractual half (23.18-14): the authority-signed invitation must
// name the CUSTODIAN with three verifiable values — HTTP URL, Tailcat identity
// and exact TCP port — never the authority that minted it. The HMAC segment for
// the live /api/project/join endpoint and the Ed25519 authorship check stay
// intact; there is no second token or parallel credential.

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

const (
	custodianTripleAddr      = "tc://custodian-triple.example?wire=invite"
	custodianTriplePort      = 9595
	custodianTripleUser      = "triple_sync"
	custodianTriplePass      = "syncpass"
	custodianTripleRecipient = "did:ed25519:triple_collab"
	custodianTripleCollab    = "triple_collab"
)

type custodianTripleRig struct {
	owner       *Server
	ownerMux    http.Handler
	ownerCookie string
	custodian   *Server
	custMux     http.Handler
	custURL     string
	project     *db.Project
	ownerIdent  *crypto.Identity
	custIdent   *crypto.Identity
	ownerTcAddr string
	ownerID     int64
}

// bootCustodianTripleRig boots an authority and a 24/7 custodian with distinct
// Ed25519 identities. The hosting row is written through the real production
// writer (AddRemoteProject); the test never seeds a signed address by hand.
func bootCustodianTripleRig(t *testing.T, tcAddr string, tcPort int) *custodianTripleRig {
	t.Helper()
	owner := bootReadinessServer(t)
	ownerUser, err := owner.database.CreateUser("triple_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"operator_user_id": strconv.FormatInt(ownerUser.ID, 10),
		"lan_invite_host":  "127.0.0.1",
	} {
		if err := owner.database.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	project, err := owner.database.CreateProject("triple", "", t.TempDir(), ownerUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	ownerIdent, err := NewIdentityHandler(owner.database).GetOrCreateIdentity()
	if err != nil || ownerIdent == nil {
		t.Fatalf("owner identity: %v", err)
	}
	ownerMux := http.NewServeMux()
	if err := owner.registerRoutes(ownerMux); err != nil {
		t.Fatal(err)
	}
	ownerCookie, err := owner.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	custodian := bootReadinessServer(t)
	custIdent, err := NewIdentityHandler(custodian.database).GetOrCreateIdentity()
	if err != nil || custIdent == nil {
		t.Fatalf("custodian identity: %v", err)
	}
	if _, err := custodian.database.CreateUser(custodianTripleUser, custodianTriplePass, "user", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := custodian.database.CreateUser(custodianTripleCollab, "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	bindHostedProjectOwner(custodian.database, project.ID, ownerIdent.UserID)
	custMux := http.NewServeMux()
	if err := custodian.registerRoutes(custMux); err != nil {
		t.Fatal(err)
	}
	custServer := httptest.NewServer(custMux)
	t.Cleanup(custServer.Close)

	// The real host path writes this remote_projects row; the signed invite
	// must read its triple instead of the authority's own Tailcat identity.
	if err := owner.database.AddRemoteProject(custServer.URL, project.Name, project.ID,
		"/", "rw", custodianTripleUser, custodianTriplePass, tcAddr, tcPort); err != nil {
		t.Fatal(err)
	}
	// Hosting entry-point admission guard (D-27/D-29): a verified server contact.
	seedAcceptedCustodian(t, owner.database, ownerUser.ID, custIdent.UserID, custServer.URL)

	return &custodianTripleRig{
		owner:       owner,
		ownerMux:    ownerMux,
		ownerCookie: ownerCookie,
		custodian:   custodian,
		custMux:     custMux,
		custURL:     custServer.URL,
		project:     project,
		ownerIdent:  ownerIdent,
		custIdent:   custIdent,
		ownerTcAddr: owner.network.TailcatAddrForInvite(),
		ownerID:     ownerUser.ID,
	}
}

// signedJoinFields decodes the first segment generically so the regression
// compiles before the dedicated claims exist (RED phase of the tracer task).
func signedJoinFields(t *testing.T, token string) map[string]interface{} {
	t.Helper()
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) < 2 {
		t.Fatalf("token has %d segments, want at least 2", len(parts))
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]interface{}{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

// custodianTripleFromRow reads the expected address from the row the real host
// path wrote. Assertions must never use a hand-seeded literal.
func custodianTripleFromRow(t *testing.T, database *db.Database, projectID int64) (string, string, int) {
	t.Helper()
	rp, err := database.GetRemoteProjectByProjectID(projectID)
	if err != nil || rp == nil {
		t.Fatalf("hosting row for project %d: %v", projectID, err)
	}
	return rp.ServerURL, rp.TailcatAddr, int(rp.TailcatPort)
}

// TestJoinTokenSignsCustodianTriple is the real-mux trace: the invite minted
// from Conexiones carries the custodian triple and keeps the HMAC segment.
func TestJoinTokenSignsCustodianTriple(t *testing.T) {
	rig := bootCustodianTripleRig(t, custodianTripleAddr, custodianTriplePort)
	if strings.EqualFold(rig.ownerIdent.UserID, rig.custIdent.UserID) {
		t.Fatal("rig must use two distinct Ed25519 identities")
	}
	wantURL, wantTc, wantPort := custodianTripleFromRow(t, rig.owner.database, rig.project.ID)

	rec := postMuxJSON(t, rig.ownerMux, "/api/network/share", map[string]interface{}{
		"project_id":      rig.project.ID,
		"card_invite":     true,
		"joiner_did":      rig.custIdent.UserID,
		"folder_path":     "/",
		"access":          "rw",
		"peer_server_url": rig.custURL,
	}, rig.ownerCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("share status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	token, _ := out["token"].(string)
	if token == "" {
		t.Fatalf("share response carries no token: %s", rec.Body.String())
	}
	if parts := strings.Split(token, "."); len(parts) != 3 {
		t.Fatalf("token segments = %d, want 3 (HMAC + Ed25519)", len(parts))
	}

	// Verifiable by the holder without the authority's join_secret.
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil {
		t.Fatalf("token is not an authority-signed grant: %v", err)
	}
	fields := signedJoinFields(t, token)
	if got, _ := fields["custodian_url"].(string); !strings.EqualFold(strings.TrimSuffix(got, "/"), strings.TrimSuffix(wantURL, "/")) {
		t.Errorf("signed custodian_url = %q, want hosted custodian row %q", got, wantURL)
	}
	if got, _ := fields["custodian_tc_addr"].(string); got != wantTc {
		t.Errorf("signed custodian_tc_addr = %q, want custodian row %q", got, wantTc)
	}
	if got, _ := fields["custodian_tc_port"].(float64); int(got) != wantPort {
		t.Errorf("signed custodian_tc_port = %v, want %d", got, wantPort)
	}
	if claims.TcAddr != wantTc {
		t.Errorf("signed tc_addr = %q, want custodian row %q", claims.TcAddr, wantTc)
	}
	if claims.TcPort != wantPort {
		t.Errorf("signed tc_port = %d, want %d", claims.TcPort, wantPort)
	}
	// The authority's DID and Tailcat identity are the issuer/local identity,
	// never the signed destination of a hosted invite.
	if strings.Contains(claims.TcAddr, rig.ownerIdent.UserID) || strings.Contains(claims.CustodianURL, rig.ownerIdent.UserID) {
		t.Errorf("authority DID %q leaked into the signed destination: %+v", rig.ownerIdent.UserID, claims)
	}
	if rig.ownerTcAddr != "" && (claims.TcAddr == rig.ownerTcAddr || claims.CustodianTcAddr == rig.ownerTcAddr) {
		t.Errorf("authority Tailcat identity %q was signed as the destination: %+v", rig.ownerTcAddr, claims)
	}

	// The live join endpoint still validates the HMAC segment.
	if _, err := ValidateJoinToken(rig.owner.joinSecret, token); err != nil {
		t.Fatalf("HMAC segment does not validate with the authority join_secret: %v", err)
	}
}

// tokenFromMintResponse extracts the signed token from any of the four mint
// responses; an http.Error JSON body simply yields an empty token.
func tokenFromMintResponse(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("mint response is not JSON (status %d): %s", rec.Code, rec.Body.String())
	}
	token, _ := out["token"].(string)
	return token
}

func custodianClaims(t *testing.T, token string) (string, string, int) {
	t.Helper()
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil {
		t.Fatalf("token is not an authority-signed grant: %v", err)
	}
	fields := signedJoinFields(t, token)
	addr, _ := fields["custodian_tc_addr"].(string)
	port, _ := fields["custodian_tc_port"].(float64)
	return claims.CustodianURL, addr, int(port)
}

// TestMintSitesSignCustodianTriple freezes all four production invite entries
// over the real mux and real gate cookie: they must sign the very same
// custodian triple read from the hosting row, compared as claims not text.
func TestMintSitesSignCustodianTriple(t *testing.T) {
	rig := bootCustodianTripleRig(t, custodianTripleAddr, custodianTriplePort)
	wantURL, wantTc, wantPort := custodianTripleFromRow(t, rig.owner.database, rig.project.ID)

	mints := []struct {
		name string
		path string
		body map[string]interface{}
	}{
		{
			name: "principal de Conexiones (handleShare)",
			path: "/api/network/share",
			body: map[string]interface{}{"project_id": rig.project.ID, "folder_path": "/", "access": "rw", "peer_server_url": rig.custURL},
		},
		{
			name: "tarjeta cross-machine (handleAddCrossMachine)",
			path: "/api/projects/members",
			body: map[string]interface{}{"project_id": rig.project.ID, "user_id": 0, "folder_path": "/", "access": "rw",
				"joiner_did": custodianTripleRecipient, "card_invite": true, "peer_server_url": rig.custURL},
		},
		{
			name: "tarjeta degradada (refuseDegradedCardInvite)",
			path: "/api/projects/members",
			body: map[string]interface{}{"project_id": rig.project.ID, "user_id": 0, "folder_path": "/", "access": "rw",
				"joiner_did": custodianTripleRecipient, "card_invite": true},
		},
		{
			name: "enlace manual (ProjectInviteHandler)",
			path: "/api/projects/invites",
			body: map[string]interface{}{"project_id": rig.project.ID, "folder_path": "/", "access": "rw",
				"joiner_did": custodianTripleRecipient, "expires_days": 7},
		},
	}

	seen := map[string]bool{}
	for _, mint := range mints {
		t.Run(mint.name, func(t *testing.T) {
			rec := postMuxJSON(t, rig.ownerMux, mint.path, mint.body, rig.ownerCookie)
			if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
				t.Fatalf("mint status = %d, body = %s", rec.Code, rec.Body.String())
			}
			token := tokenFromMintResponse(t, rec)
			if token == "" {
				t.Fatalf("no token minted: %s", rec.Body.String())
			}
			url, addr, port := custodianClaims(t, token)
			if !strings.EqualFold(strings.TrimSuffix(url, "/"), strings.TrimSuffix(wantURL, "/")) {
				t.Errorf("custodian_url = %q, want row %q", url, wantURL)
			}
			if addr != wantTc || port != wantPort {
				t.Errorf("custodian triple = (%q, %d), want row (%q, %d)", addr, port, wantTc, wantPort)
			}
			if strings.Contains(addr, rig.ownerIdent.UserID) || strings.Contains(url, rig.ownerIdent.UserID) {
				t.Errorf("authority DID %q signed as destination", rig.ownerIdent.UserID)
			}
			if _, err := ValidateJoinToken(rig.owner.joinSecret, token); err != nil {
				t.Errorf("HMAC segment lost: %v", err)
			}
			seen[url+"|"+addr+"|"+strconv.Itoa(port)] = true
		})
	}
	if len(seen) != 1 {
		t.Fatalf("four mints produced %d distinct custodian triples, want 1", len(seen))
	}
}

func parkedInviteCount(t *testing.T, database *db.Database) int {
	t.Helper()
	var rows int
	if err := database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'project_invite'`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

// TestHostedInviteWithoutCustodianIdentityParksUrlOnly proves the predicate is
// "live hosting row on a DISTINCT node", not an empty triple: a hosted project
// with no custodian Tailcat identity still mints and parks an invite addressed
// to the signed custodian URL. Tailcat is a transport preference, not a
// precondition for deferred delivery (INV-12/14); the no-row and self-hosted
// cases keep the historical local behaviour.
func TestHostedInviteWithoutCustodianIdentityParksUrlOnly(t *testing.T) {
	t.Run("alojado sin identidad Tailcat minta y aparca con la URL del custodio", func(t *testing.T) {
		rig := bootCustodianTripleRig(t, "", 0)
		mints := []struct {
			name string
			path string
			body map[string]interface{}
		}{
			{"share", "/api/network/share", map[string]interface{}{"project_id": rig.project.ID, "folder_path": "/", "access": "rw", "peer_server_url": rig.custURL}},
			{"cross-machine", "/api/projects/members", map[string]interface{}{"project_id": rig.project.ID, "user_id": 0, "folder_path": "/", "access": "rw", "joiner_did": custodianTripleRecipient, "card_invite": true, "peer_server_url": rig.custURL}},
			{"degradada", "/api/projects/members", map[string]interface{}{"project_id": rig.project.ID, "user_id": 0, "folder_path": "/", "access": "rw", "joiner_did": custodianTripleRecipient, "card_invite": true}},
			{"manual", "/api/projects/invites", map[string]interface{}{"project_id": rig.project.ID, "folder_path": "/", "access": "rw", "joiner_did": custodianTripleRecipient}},
		}
		for _, mint := range mints {
			rec := postMuxJSON(t, rig.ownerMux, mint.path, mint.body, rig.ownerCookie)
			if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
				t.Errorf("%s: status = %d, want 200/201; body = %s", mint.name, rec.Code, rec.Body.String())
				continue
			}
			token := tokenFromMintResponse(t, rec)
			if token == "" {
				t.Errorf("%s: URL-only hosted invite must still mint: %s", mint.name, rec.Body.String())
				continue
			}
			url, addr, port := custodianClaims(t, token)
			if !strings.EqualFold(strings.TrimSuffix(url, "/"), strings.TrimSuffix(rig.custURL, "/")) {
				t.Errorf("%s: custodian_url = %q, want hosting row %q", mint.name, url, rig.custURL)
			}
			if addr != "" || port != 0 {
				t.Errorf("%s: signed custodian Tailcat = (%q, %d), want URL-only empty", mint.name, addr, port)
			}
			if strings.Contains(url, rig.ownerIdent.UserID) {
				t.Errorf("%s: authority DID %q signed as destination", mint.name, rig.ownerIdent.UserID)
			}
			if _, err := ValidateJoinToken(rig.owner.joinSecret, token); err != nil {
				t.Errorf("%s: HMAC segment lost: %v", mint.name, err)
			}
		}
		if rows := parkedInviteCount(t, rig.custodian.database); rows == 0 {
			t.Error("URL-only hosted invite must be parked in the custodian, got 0 rows")
		}
	})

	t.Run("sin fila de alojamiento minta con comportamiento local", func(t *testing.T) {
		rig := bootCustodianTripleRig(t, custodianTripleAddr, custodianTriplePort)
		if _, err := rig.owner.database.Exec(`DELETE FROM remote_projects WHERE project_id = ?`, rig.project.ID); err != nil {
			t.Fatal(err)
		}
		rec := postMuxJSON(t, rig.ownerMux, "/api/network/share", map[string]interface{}{
			"project_id": rig.project.ID, "folder_path": "/", "access": "rw", "peer_server_url": rig.custURL,
		}, rig.ownerCookie)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		token := tokenFromMintResponse(t, rec)
		if token == "" {
			t.Fatalf("local project must still mint: %s", rec.Body.String())
		}
		url, addr, _ := custodianClaims(t, token)
		if addr != rig.ownerTcAddr {
			t.Errorf("local tc_addr = %q, want this node %q", addr, rig.ownerTcAddr)
		}
		if strings.Contains(url, custodianTripleAddr) {
			t.Errorf("local invite named the custodian row: %q", url)
		}
	})

	t.Run("auto-alojado minta sin disparar fail-closed", func(t *testing.T) {
		rig := bootCustodianTripleRig(t, custodianTripleAddr, custodianTriplePort)
		if _, err := rig.owner.database.Exec(`DELETE FROM remote_projects WHERE project_id = ?`, rig.project.ID); err != nil {
			t.Fatal(err)
		}
		// Learn this node's own invite URL from a real local mint, then point a
		// hosting row back at it — still no Tailcat identity, as self-hosted.
		local := postMuxJSON(t, rig.ownerMux, "/api/network/share", map[string]interface{}{
			"project_id": rig.project.ID, "folder_path": "/", "access": "rw", "peer_server_url": rig.custURL,
		}, rig.ownerCookie)
		if local.Code != http.StatusOK {
			t.Fatalf("local probe status = %d, body = %s", local.Code, local.Body.String())
		}
		var probe map[string]interface{}
		if err := json.Unmarshal(local.Body.Bytes(), &probe); err != nil {
			t.Fatal(err)
		}
		ownURL, _ := probe["server_url"].(string)
		if ownURL == "" {
			t.Fatalf("local probe carried no server_url: %s", local.Body.String())
		}
		if err := rig.owner.database.AddRemoteProject(ownURL, rig.project.Name, rig.project.ID,
			"/", "rw", custodianTripleUser, custodianTriplePass, "", 0); err != nil {
			t.Fatal(err)
		}
		rec := postMuxJSON(t, rig.ownerMux, "/api/network/share", map[string]interface{}{
			"project_id": rig.project.ID, "folder_path": "/", "access": "rw", "peer_server_url": rig.custURL,
		}, rig.ownerCookie)
		if rec.Code != http.StatusOK {
			t.Fatalf("self-hosted status = %d, body = %s", rec.Code, rec.Body.String())
		}
		token := tokenFromMintResponse(t, rec)
		if token == "" {
			t.Fatalf("self-hosted project must still mint: %s", rec.Body.String())
		}
		url, addr, _ := custodianClaims(t, token)
		if !strings.EqualFold(strings.TrimSuffix(url, "/"), strings.TrimSuffix(ownURL, "/")) {
			t.Errorf("self-hosted custodian_url = %q, want own %q", url, ownURL)
		}
		if addr != rig.ownerTcAddr {
			t.Errorf("self-hosted tc_addr = %q, want this node %q", addr, rig.ownerTcAddr)
		}
	})
}
