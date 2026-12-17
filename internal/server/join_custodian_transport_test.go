package server

// 23.18-16 (G-23.18-1, route half): the sync client dials ONE identity — the
// custodian named by the signed invite — and fails fast when that single
// identity is unreachable. LAN is a route to that identity, never a second
// destination, and a timeout must not burn a second 12s tunnel attempt against
// the dead authority (INV-03/INV-14).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"

	"github.com/tailscale/tailcat"
)

const (
	custodianTransportAddr = "tc://custodian-transport.example?wire=signed"
	authorityTransportAddr = "tc://dead-authority-transport.example?wire=owner"
	custodianTransportPort = 9091

	hostedTransportSyncUser = "hosted_transport_sync"
	hostedTransportSyncPass = "syncpass"
	hostedTransportDeadURL  = "http://127.0.0.1:1"
)

// transportTimeoutError is the net.Error with Timeout()==true that a dead
// tunnel peer produces, distinct from a stale-cache dial error.
type transportTimeoutError struct{ msg string }

func (e transportTimeoutError) Error() string   { return e.msg }
func (e transportTimeoutError) Timeout() bool   { return true }
func (e transportTimeoutError) Temporary() bool { return true }

func TestCustodianIdentitySingleDialer(t *testing.T) {
	const serverURL = "https://custodian.example.com"

	t.Run("identidad inalcanzada falla en un solo intento", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			err  error
		}{
			{"deadline excedido", context.DeadlineExceeded},
			{"net error con timeout", transportTimeoutError{msg: "tunnel dial timed out"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := &SyncClient{}
				rp := &db.RemoteProject{
					ServerURL:   serverURL,
					TailcatAddr: custodianTransportAddr,
					TailcatPort: custodianTransportPort,
				}
				var dialed []string
				c.tailcatDialIdentity = func(addr string, port uint16) {
					dialed = append(dialed, fmt.Sprintf("%s:%d", addr, port))
				}
				attempts := 0
				c.tailcatDial = func(context.Context, *tailcat.Client, uint16) (net.Conn, error) {
					attempts++
					return nil, tc.err
				}
				transport := c.clientFor(rp, false).Transport.(*http.Transport)

				start := time.Now()
				_, err := transport.DialContext(context.Background(), "tcp", "custodian.example.com:443")
				elapsed := time.Since(start)

				if !errors.Is(err, errTunnelExhausted) {
					t.Fatalf("dial error = %v, want errTunnelExhausted", err)
				}
				if attempts != 2 {
					t.Errorf("tunnel attempts = %d, want 2 (evict cached client + one fresh retry on unreachable identity)", attempts)
				}
				want := fmt.Sprintf("%s:%d", custodianTransportAddr, custodianTransportPort)
				if len(dialed) != 2 || dialed[0] != want || dialed[1] != want {
					t.Errorf("dialed identities = %v, want exactly [%s, %s] (cached eviction + fresh retry of the same identity)", dialed, want, want)
				}
				if elapsed >= 2*time.Second {
					t.Errorf("unreachable identity took %v, want well below the 2x12s retry window", elapsed)
				}
			})
		}
	})

	t.Run("identidad de la autoridad nunca se diala", func(t *testing.T) {
		c := &SyncClient{}
		rp := &db.RemoteProject{
			ServerURL:   serverURL,
			TailcatAddr: custodianTransportAddr,
			TailcatPort: custodianTransportPort,
		}
		// The signed invitation data also mentions the authority's identity,
		// but it is NOT the remote row's dial address.
		invite := map[string]string{
			"custodian_tc_addr": custodianTransportAddr,
			"tc_addr":           authorityTransportAddr, // legacy owner identity
		}
		var dialed []string
		c.tailcatDialIdentity = func(addr string, port uint16) {
			dialed = append(dialed, fmt.Sprintf("%s:%d", addr, port))
		}
		attempts := 0
		c.tailcatDial = func(context.Context, *tailcat.Client, uint16) (net.Conn, error) {
			attempts++
			clientConn, _ := net.Pipe()
			return clientConn, nil
		}
		transport := c.clientFor(rp, false).Transport.(*http.Transport)
		conn, err := transport.DialContext(context.Background(), "tcp", "custodian.example.com:443")
		if err != nil {
			t.Fatalf("custodian dial failed: %v", err)
		}
		defer conn.Close()

		if attempts != 1 {
			t.Errorf("tunnel attempts = %d, want 1", attempts)
		}
		if len(dialed) != 1 {
			t.Fatalf("dialed identities = %v, want exactly one", dialed)
		}
		if !strings.Contains(dialed[0], invite["custodian_tc_addr"]) {
			t.Errorf("dialed identity = %q, want the custodian %q", dialed[0], invite["custodian_tc_addr"])
		}
		if strings.Contains(strings.Join(dialed, ","), invite["tc_addr"]) {
			t.Errorf("dialed the dead authority identity %q: %v", invite["tc_addr"], dialed)
		}
	})
}

// hostedTransportRig is the two-node replay rig: an authority that mints the
// invite and a custodian that owns the canonical tree and serves it while the
// authority is down. Every hop below goes through registerRoutes, the real
// gate cookie and real Basic Auth / ReadTokenAuth — no direct handler call and
// no injected user context (PRODUCT "Lectura 24/7", INV-03/14/16).
type hostedTransportRig struct {
	owner       *Server
	ownerMux    http.Handler
	ownerSrv    *httptest.Server
	ownerCookie string
	custodian   *Server
	custMux     http.Handler
	custSrv     *httptest.Server
	custURL     string
	custCookie  string
	project     *db.Project
	other       *db.Project
	ownerIdent  *crypto.Identity
	custIdent   *crypto.Identity
	content     []byte
	bearerPull  *atomic.Bool
	bearerFile  *atomic.Bool
}

func bootHostedTransportRig(t *testing.T) *hostedTransportRig {
	t.Helper()

	custodian := bootReadinessServer(t)
	custOp, err := custodian.database.CreateUser("hosted_transport_cust_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := custodian.database.SetSetting("operator_user_id", strconv.FormatInt(custOp.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if _, err := custodian.database.CreateUser(hostedTransportSyncUser, hostedTransportSyncPass, "user", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := custodian.database.CreateUser("did_ed25519_ht_collab", "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	custIdent, err := NewIdentityHandler(custodian.database).GetOrCreateIdentity()
	if err != nil || custIdent == nil {
		t.Fatalf("custodian identity: %v", err)
	}
	custMux := http.NewServeMux()
	if err := custodian.registerRoutes(custMux); err != nil {
		t.Fatal(err)
	}
	bearerPull, bearerFile := &atomic.Bool{}, &atomic.Bool{}
	// The observing wrapper only records that the real middleware saw the
	// Bearer header; it never replaces the pull handler or its auth chain.
	custSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/sync/pull" && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			bearerPull.Store(true)
		}
		if r.URL.Path == "/api/sync/file" && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			bearerFile.Store(true)
		}
		custMux.ServeHTTP(w, r)
	}))
	t.Cleanup(custSrv.Close)

	tree := t.TempDir()
	content := []byte("hosted-invite-owner-offline-custodian-bytes-2026-11-28\n" + strings.Repeat("clip-frame-", 96))
	if err := os.WriteFile(filepath.Join(tree, "clip.mov"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	project, err := custodian.database.CreateProject("hosted-transport", "", tree, custOp.ID)
	if err != nil {
		t.Fatal(err)
	}
	otherTree := t.TempDir()
	if err := os.WriteFile(filepath.Join(otherTree, "secret.mov"), []byte("other-project-secret-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	other, err := custodian.database.CreateProject("hosted-transport-other", "", otherTree, custOp.ID)
	if err != nil {
		t.Fatal(err)
	}
	custCookie, err := custodian.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	owner := bootReadinessServer(t)
	ownerUser, err := owner.database.CreateUser("hosted_transport_owner", "pass", "admin", 0)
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
	ownerIdent, err := NewIdentityHandler(owner.database).GetOrCreateIdentity()
	if err != nil || ownerIdent == nil {
		t.Fatalf("authority identity: %v", err)
	}
	// Both databases are fresh: the authority's project and the custodian's
	// canonical copy share the id the invite and the hosted row name.
	ownerProject, err := owner.database.CreateProject(project.Name, "", t.TempDir(), ownerUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ownerProject.ID != project.ID {
		t.Fatalf("authority project id %d != custodian canonical project id %d", ownerProject.ID, project.ID)
	}
	// Align the global project identity: the custodian hosts this owner's
	// project, so the canonical copy carries the owner's global id (the one
	// the signed invite/token will name).
	ownerGID, gerr := owner.database.GlobalIDForProject(ownerProject.ID)
	if gerr != nil || strings.TrimSpace(ownerGID) == "" {
		t.Fatalf("owner project global id: %v", gerr)
	}
	if _, err := custodian.database.Exec(`UPDATE projects SET global_id = ? WHERE id = ?`, ownerGID, project.ID); err != nil {
		t.Fatal(err)
	}
	ownerMux := http.NewServeMux()
	if err := owner.registerRoutes(ownerMux); err != nil {
		t.Fatal(err)
	}
	ownerSrv := httptest.NewServer(ownerMux)
	t.Cleanup(ownerSrv.Close)
	ownerCookie, err := owner.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	// The production host path writes the custodian triple into the authority's
	// remote_projects row; no assertion uses a hand-seeded signed address.
	if err := owner.database.AddRemoteProject(custSrv.URL, project.Name, project.ID, "/", "rw",
		hostedTransportSyncUser, hostedTransportSyncPass, custodianTransportAddr, custodianTransportPort); err != nil {
		t.Fatal(err)
	}
	seedAcceptedCustodian(t, owner.database, ownerUser.ID, custIdent.UserID, custSrv.URL)
	bindHostedProjectOwner(custodian.database, project.ID, ownerIdent.UserID)
	if gid, gerr := owner.database.GlobalIDForProject(ownerProject.ID); gerr == nil && strings.TrimSpace(gid) != "" {
		bindHostedProjectOwner(custodian.database, project.ID, ownerIdent.UserID, gid)
	}

	return &hostedTransportRig{
		owner: owner, ownerMux: ownerMux, ownerSrv: ownerSrv, ownerCookie: ownerCookie,
		custodian: custodian, custMux: custMux, custSrv: custSrv, custURL: custSrv.URL,
		custCookie: custCookie, project: project, other: other,
		ownerIdent: ownerIdent, custIdent: custIdent, content: content,
		bearerPull: bearerPull, bearerFile: bearerFile,
	}
}

func TestHostedInviteOwnerOfflineDownloadsCustodianBytes(t *testing.T) {
	rig := bootHostedTransportRig(t)
	if strings.EqualFold(rig.ownerIdent.UserID, rig.custIdent.UserID) {
		t.Fatal("authority and custodian must have distinct Ed25519 identities")
	}
	wantURL, wantTcAddr, wantTcPort := custodianTripleFromRow(t, rig.owner.database, rig.project.ID)

	// 1. The invite is minted by the PRODUCTION entry over the authority's real
	// HTTP mux with its real gate cookie — no helper call with empty claims.
	mintBody, _ := json.Marshal(map[string]interface{}{
		"project_id": rig.project.ID, "folder_path": "/", "access": "rw",
		"peer_server_url": rig.custURL, "joiner_did": rig.custIdent.UserID,
	})
	mintReq, err := http.NewRequest(http.MethodPost, rig.ownerSrv.URL+"/api/network/share", bytes.NewReader(mintBody))
	if err != nil {
		t.Fatal(err)
	}
	mintReq.Header.Set("Content-Type", "application/json")
	mintReq.AddCookie(&http.Cookie{Name: gateCookieName, Value: rig.ownerCookie})
	mintResp, err := http.DefaultClient.Do(mintReq)
	if err != nil {
		t.Fatal(err)
	}
	mintData, err := io.ReadAll(mintResp.Body)
	mintResp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if mintResp.StatusCode != http.StatusOK {
		t.Fatalf("mint status = %d, body = %s", mintResp.StatusCode, mintData)
	}
	var minted map[string]interface{}
	if err := json.Unmarshal(mintData, &minted); err != nil {
		t.Fatal(err)
	}
	token, _ := minted["token"].(string)
	if token == "" || len(strings.Split(token, ".")) != 3 {
		t.Fatalf("production mint produced no signed token: %s", mintData)
	}
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil {
		t.Fatalf("minted grant does not verify: %v", err)
	}
	if !strings.EqualFold(strings.TrimSuffix(claims.CustodianURL, "/"), strings.TrimSuffix(wantURL, "/")) ||
		claims.CustodianTcAddr != wantTcAddr || claims.CustodianTcPort != wantTcPort {
		t.Fatalf("minted triple = %q/%q/%d, want host row %q/%q/%d",
			claims.CustodianURL, claims.CustodianTcAddr, claims.CustodianTcPort, wantURL, wantTcAddr, wantTcPort)
	}
	if !strings.EqualFold(claims.Audience, rig.custIdent.UserID) {
		t.Fatalf("minted audience = %q, want the accepting custodian %q", claims.Audience, rig.custIdent.UserID)
	}

	// 2. Park it in the custodian through the real syncAuth-protected hop.
	pushRec := httptest.NewRecorder()
	rig.custMux.ServeHTTP(pushRec, invitePushRequest(t, rig.project.ID, token, rig.custIdent.UserID,
		hostedTransportSyncUser, hostedTransportSyncPass))
	if pushRec.Code < 200 || pushRec.Code >= 300 {
		t.Fatalf("push-to-server status = %d, body = %s", pushRec.Code, pushRec.Body.String())
	}
	if rows := parkedInviteCount(t, rig.custodian.database); rows != 1 {
		t.Fatalf("parked project_invite rows = %d, want 1", rows)
	}

	// 3. The authority is gone BEFORE the collaborator accepts.
	rig.ownerSrv.Close()
	share, err := rig.custodian.database.CreateIncomingShare(token, "Autoridad", hostedTransportDeadURL,
		rig.project.ID, rig.project.Name, "/", "rw", time.Now().Add(30*time.Minute), "", 0, rig.ownerIdent.UserID)
	if err != nil {
		t.Fatal(err)
	}

	// 4. Install the Task-1 single-dialer fake: it records every identity the
	// tunnel actually dials, without changing production routing.
	sc := rig.custodian.syncClient
	if sc == nil {
		t.Fatal("custodian has no sync client")
	}
	var tunnelDials []string
	fakeAttempts := 0
	sc.tailcatDialIdentity = func(addr string, port uint16) {
		tunnelDials = append(tunnelDials, fmt.Sprintf("%s:%d", addr, port))
	}
	sc.tailcatDial = func(context.Context, *tailcat.Client, uint16) (net.Conn, error) {
		fakeAttempts++
		clientConn, _ := net.Pipe()
		return clientConn, nil
	}

	acceptBody, _ := json.Marshal(map[string]interface{}{
		"share_id": share.ID, "local_path": mustAcceptDir(t, "hosted-transport-owner-offline"),
	})
	acceptReq := httptest.NewRequest(http.MethodPost, "/api/network/shares/accept", bytes.NewReader(acceptBody))
	acceptReq.Header.Set("Content-Type", "application/json")
	acceptReq.AddCookie(&http.Cookie{Name: gateCookieName, Value: rig.custCookie})
	acceptRec := httptest.NewRecorder()
	rig.custMux.ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("offline accept status = %d, body = %s", acceptRec.Code, acceptRec.Body.String())
	}

	// 5. The accept persisted the signed custodian triple, not the dead owner.
	rp, err := rig.custodian.database.GetRemoteProjectByProjectID(rig.project.ID)
	if err != nil || rp == nil {
		t.Fatalf("remote row after offline accept: %v", err)
	}
	if !strings.EqualFold(strings.TrimSuffix(rp.ServerURL, "/"), strings.TrimSuffix(wantURL, "/")) ||
		rp.TailcatAddr != wantTcAddr || int(rp.TailcatPort) != wantTcPort {
		t.Errorf("remote triple = %q/%q/%d, want custodian %q/%q/%d",
			rp.ServerURL, rp.TailcatAddr, rp.TailcatPort, wantURL, wantTcAddr, wantTcPort)
	}
	if rp.TailcatAddr == authorityTransportAddr {
		t.Errorf("remote row dials the dead authority identity %q", authorityTransportAddr)
	}
	stored, err := rig.custodian.database.GetRemoteProjectInviteToken(int64(rp.ID))
	if err != nil || stored != token {
		t.Errorf("stored read credential = %q (err %v), want the production mint %q", stored, err, token)
	}

	// 6. The persisted triple drives ONE tunnel dial to the custodian, never to
	// the dead authority, and a dead tunnel fails fast instead of two 12s tries.
	tunnelDials, fakeAttempts = nil, 0
	tunnelRP := *rp
	tunnelRP.ServerURL = "https://custodian-tunnel.example.com" // hostname → tunnel is authoritative
	dialStart := time.Now()
	dialTransport := sc.clientFor(&tunnelRP, false).Transport.(*http.Transport)
	_, err = dialTransport.DialContext(context.Background(), "tcp", "custodian-tunnel.example.com:443")
	dialElapsed := time.Since(dialStart)
	if err != nil {
		t.Fatalf("single custodian dial failed: %v", err)
	}
	if fakeAttempts != 1 {
		t.Errorf("tunnel attempts = %d, want 1", fakeAttempts)
	}
	if len(tunnelDials) != 1 || !strings.Contains(tunnelDials[0], wantTcAddr) {
		t.Errorf("dialed identities = %v, want exactly the custodian %q", tunnelDials, wantTcAddr)
	}
	if strings.Contains(strings.Join(tunnelDials, ","), authorityTransportAddr) {
		t.Errorf("dialed the dead authority identity %q: %v", authorityTransportAddr, tunnelDials)
	}
	if dialElapsed >= 2*time.Second {
		t.Errorf("single custodian dial took %v, want well below the two-attempt window", dialElapsed)
	}

	// 7. Bearer pull through the real mux: the canonical bytes, one project only.
	bearer := func(tok string) func(*http.Request) {
		return func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+tok) }
	}
	do := func(method, path string, body io.Reader, auth func(*http.Request)) (int, []byte) {
		t.Helper()
		req, err := http.NewRequest(method, rig.custURL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		if auth != nil {
			auth(req)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, data
	}
	pid := strconv.FormatInt(rig.project.ID, 10)
	status, data := do(http.MethodPost, "/api/sync/pull",
		strings.NewReader(`{"project_id":`+pid+`,"since":""}`), bearer(token))
	if status != http.StatusOK {
		t.Fatalf("Bearer pull = %d: %s", status, data)
	}
	var pulled struct {
		Manifest string `json:"manifest"`
		Ops      []struct {
			Type string `json:"type"`
			Path string `json:"path"`
			Size int64  `json:"size"`
		} `json:"ops"`
	}
	if err := json.Unmarshal(data, &pulled); err != nil {
		t.Fatalf("decode pull: %v (%s)", err, data)
	}
	sum := sha256.Sum256(rig.content)
	wantHash := hex.EncodeToString(sum[:])
	var entries map[string]struct {
		Hash string `json:"h"`
		Size int64  `json:"s"`
	}
	if err := json.Unmarshal([]byte(pulled.Manifest), &entries); err != nil {
		t.Fatalf("decode manifest: %v (%s)", err, pulled.Manifest)
	}
	entry, ok := entries["clip.mov"]
	if !ok || entry.Hash != wantHash || entry.Size != int64(len(rig.content)) {
		t.Fatalf("manifest entry = %+v (present=%v), want sha256=%s size=%d", entry, ok, wantHash, len(rig.content))
	}
	opFound := false
	for _, op := range pulled.Ops {
		if op.Type == "upload" && op.Path == "clip.mov" && op.Size == int64(len(rig.content)) {
			opFound = true
		}
	}
	if !opFound {
		t.Fatalf("pull ops do not include the canonical clip.mov: %s", data)
	}
	status, data = do(http.MethodGet,
		"/api/sync/file?project_id="+pid+"&path=clip.mov", nil, bearer(token))
	if status != http.StatusOK || !bytes.Equal(data, rig.content) {
		t.Fatalf("Bearer file download = %d, bytes = %q, want %q", status, data, rig.content)
	}
	if !rig.bearerPull.Load() || !rig.bearerFile.Load() {
		t.Error("Bearer header never reached the real mux on the pull/file routes")
	}

	// A read token is scoped to the ONE project named in it (INV-16).
	otherPID := strconv.FormatInt(rig.other.ID, 10)
	status, data = do(http.MethodPost, "/api/sync/pull",
		strings.NewReader(`{"project_id":`+otherPID+`,"since":""}`), bearer(token))
	if status != http.StatusForbidden {
		t.Errorf("cross-project pull = %d, want 403: %s", status, data)
	}
	status, data = do(http.MethodGet,
		"/api/sync/file?project_id="+otherPID+"&path=secret.mov", nil, bearer(token))
	if status == http.StatusOK || bytes.Contains(data, []byte("other-project-secret-bytes")) {
		t.Errorf("cross-project file = %d, leaked bytes = %q", status, data)
	}
}
