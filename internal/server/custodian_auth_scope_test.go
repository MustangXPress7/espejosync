package server

// WR-09-02 / T-23.18-22 (plan 23.18-12): the authenticated owner-to-custodian
// hop may carry Basic Auth and the authority-signed invitation token ONLY to
// the server URL validated against remote_projects. A LAN peer advertised by
// the contact is a witness: it must never see either. Everything below goes
// through registerRoutes with the real gate cookie and syncAuth — no context
// injection and no direct handler call — so a 401/404 cannot hide.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

const (
	custodianScopeRecipient = "did_ed25519_cardinvite_scope"
	custodianScopeSyncUser  = "scope_sync"
	custodianScopeSyncPass  = "scope-sync-pass"
)

// custodianScopeRig wires an authority and a real custodian with stored sync
// credentials, recording every authenticated push the custodian receives.
type custodianScopeRig struct {
	owner       *Server
	custodian   *Server
	ownerMux    http.Handler
	custMux     http.Handler
	custURL     string
	ownerCookie string
	project     *db.Project
	identity    *crypto.Identity

	mu         sync.Mutex
	custAuths  []string
	custBodies []string
}

func bootCustodianScopeRig(t *testing.T) *custodianScopeRig {
	t.Helper()
	owner := bootReadinessServer(t)
	ownerUser, err := owner.database.CreateUser("scope_owner", "pass", "admin", 0)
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
	project, err := owner.database.CreateProject("cardscope", "", t.TempDir(), ownerUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := NewIdentityHandler(owner.database).GetOrCreateIdentity()
	if err != nil || identity == nil {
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
	op, err := custodian.database.CreateUser("scope_cust_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := custodian.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if _, err := custodian.database.CreateUser(custodianScopeSyncUser, custodianScopeSyncPass, "user", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := custodian.database.CreateUser(custodianScopeRecipient, "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	// Bind the authority DID with the same helper and the same project id a
	// real accept uses. No hand-seeded member row: a first invite is admitted
	// by its own signed token (CR-01/INV-10).
	bindHostedProjectOwner(custodian.database, project.ID, identity.UserID)
	custMux := http.NewServeMux()
	if err := custodian.registerRoutes(custMux); err != nil {
		t.Fatal(err)
	}

	rig := &custodianScopeRig{
		owner: owner, custodian: custodian, ownerMux: ownerMux, custMux: custMux,
		ownerCookie: ownerCookie, project: project, identity: identity,
	}
	custServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/sync/push-to-server" {
			raw, _ := io.ReadAll(r.Body)
			rig.mu.Lock()
			rig.custAuths = append(rig.custAuths, r.Header.Get("Authorization"))
			rig.custBodies = append(rig.custBodies, string(raw))
			rig.mu.Unlock()
			r.Body = io.NopCloser(bytes.NewReader(raw))
		}
		custMux.ServeHTTP(w, r)
	}))
	t.Cleanup(custServer.Close)
	rig.custURL = custServer.URL

	// The owner already holds the custodian's sync credentials: the invitation
	// has a legitimate target to validate before any Basic Auth is attached.
	// The Tailcat identity is part of the signed custodian triple (G-23.18-1).
	if err := owner.database.AddRemoteProject(custServer.URL, project.Name, project.ID,
		"/", "rw", custodianScopeSyncUser, custodianScopeSyncPass, "tcpCustodianScope.example", 9595); err != nil {
		t.Fatal(err)
	}
	return rig
}

// scopeWitness stands in for the contact-controlled LAN peer. It records any
// request that reaches it, especially an Authorization header or a signed body.
type scopeWitness struct {
	srv    *httptest.Server
	port   int
	mu     sync.Mutex
	auths  []string
	bodies []string
}

func newScopeWitness(t *testing.T) *scopeWitness {
	t.Helper()
	w := &scopeWitness{}
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.mu.Lock()
		w.auths = append(w.auths, r.Header.Get("Authorization"))
		w.bodies = append(w.bodies, string(raw))
		w.mu.Unlock()
		rw.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(w.srv.Close)
	u, err := url.Parse(w.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	w.port = atoiTestPort(t, u.Port())
	return w
}

func (w *scopeWitness) snapshot() ([]string, []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.auths...), append([]string(nil), w.bodies...)
}

// inviteWithWitness announces the REAL custodian server_url but points
// peer_ip/peer_port at the contact-controlled witness. peerPostTargets would
// therefore hand both addresses to the authenticated hop.
func (r *custodianScopeRig) inviteWithWitness(t *testing.T, witness *scopeWitness, serverURL string) map[string]interface{} {
	t.Helper()
	body := map[string]interface{}{
		"project_id":      r.project.ID,
		"user_id":         0,
		"folder_path":     "/",
		"access":          "rw",
		"joiner_did":      custodianScopeRecipient,
		"card_invite":     true,
		"peer_server_url": serverURL,
		"peer_ip":         "127.0.0.1",
		"peer_port":       witness.port,
	}
	rec := postMuxJSON(t, r.ownerMux, "/api/projects/members", body, r.ownerCookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("card invite status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (r *custodianScopeRig) custodianSnapshot() ([]string, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.custAuths...), append([]string(nil), r.custBodies...)
}

// TestCustodianAuthScopedToVerifiedTarget is the WR-09-02 regression. The
// contact advertises a legitimate custodian server_url alongside a peer_ip it
// controls. Only the validated custodian may see Basic Auth and the signed
// signed token; the witness must see zero requests.
func TestCustodianAuthScopedToVerifiedTarget(t *testing.T) {
	r := bootCustodianScopeRig(t)
	witness := newScopeWitness(t)

	invite := r.inviteWithWitness(t, witness, r.custURL)
	if invite["parked"] != true || invite["delivered"] != true {
		t.Fatalf("invite = %+v, want parked=true delivered=true", invite)
	}

	auths, bodies := witness.snapshot()
	if len(auths) != 0 || len(bodies) != 0 {
		t.Fatalf("unverified LAN peer received %d Authorization headers and %d bodies: auth=%v body=%v",
			len(auths), len(bodies), auths, bodies)
	}

	custAuths, custBodies := r.custodianSnapshot()
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(custodianScopeSyncUser+":"+custodianScopeSyncPass))
	if len(custAuths) != 1 || custAuths[0] != wantAuth {
		t.Fatalf("custodian Authorization = %v, want exactly one %q", custAuths, wantAuth)
	}
	if len(custBodies) != 1 || !strings.Contains(custBodies[0], `"token"`) {
		t.Fatalf("custodian bodies = %v, want one body carrying the signed token", custBodies)
	}

	grant, claims := assertSingleParkedGrant(t, r.custodian.database, r.project.ID,
		r.identity.UserID, custodianScopeRecipient, custBodies[0])
	if grant == "" {
		t.Fatal("no authority grant was parked")
	}
	if claims.CustodianURL != r.custURL {
		t.Errorf("signed custodian_url = %q, want %q", claims.CustodianURL, r.custURL)
	}
}

// syncCapture is a concurrency-safe slog writer used to prove the fallback
// path never logs the credential pair or the signed invitation.
type syncCapture struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncCapture) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncCapture) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// TestDeferredCardInviteUnverifiedPeerURLStillDeliversToVerifiedCustodian
// pins the hosted-elsewhere contract: when the contact advertises an
// unverified/bogus peer_server_url, the authenticated hop must NOT go to that
// peer and must NOT leak credentials there. Instead it resolves the project's
// real custodian from the signed claims / verified remote_projects row and
// delivers the invite there. Security invariants preserved: witness untouched,
// no credential/signed-body leak to witness, auth only to verified custodian.
func TestDeferredCardInviteUnverifiedPeerURLStillDeliversToVerifiedCustodian(t *testing.T) {
	r := bootCustodianScopeRig(t)
	witness := newScopeWitness(t)

	capture := &syncCapture{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(capture, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	const unregisteredCustodian = "http://127.0.0.1:1"
	invite := r.inviteWithWitness(t, witness, unregisteredCustodian)

	// Delivery succeeds to the real verified custodian (not the bogus peer URL).
	if invite["delivered"] != true || invite["parked"] != true {
		t.Fatalf("invite = %+v, want delivered=true parked=true (real custodian)", invite)
	}
	if token, _ := invite["token"].(string); token == "" {
		t.Error("response must include signed token")
	}

	// The unverified witness must never receive auth or body.
	auths, bodies := witness.snapshot()
	if len(auths) != 0 || len(bodies) != 0 {
		t.Fatalf("unverified peer received %d Authorization headers and %d bodies: auth=%v body=%v",
			len(auths), len(bodies), auths, bodies)
	}
	// The verified custodian receives exactly one authenticated push.
	custAuths, custBodies := r.custodianSnapshot()
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(custodianScopeSyncUser+":"+custodianScopeSyncPass))
	if len(custAuths) != 1 || custAuths[0] != wantAuth {
		t.Fatalf("custodian Authorization = %v, want exactly one %q", custAuths, wantAuth)
	}
	if len(custBodies) != 1 || !strings.Contains(custBodies[0], `"token"`) {
		t.Fatalf("custodian bodies = %v, want one body carrying the signed token", custBodies)
	}

	raw, err := json.Marshal(invite)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{custodianScopeSyncUser, custodianScopeSyncPass} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("owner response leaked %q: %s", secret, raw)
		}
	}
	logs := capture.String()
	for _, secret := range []string{custodianScopeSyncUser, custodianScopeSyncPass} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs leaked %q: %s", secret, logs)
		}
	}

	var rows int
	if err := r.custodian.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'project_invite'`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("parked rows = %d, want 1 (delivered to real custodian)", rows)
	}
}
