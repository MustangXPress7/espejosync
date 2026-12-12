package server

// 24.9-02 / D-24.9-03 — direct-mode Tailcat reproduction (diagnosis, RED).
//
// Two clean in-process nodes on one LAN: A is owner/custodian with its HTTP
// service on 9595, B is a collaborator. The remote project is created through
// the REAL production mint helper (GenerateAuthorityJoinTokenForCustodian,
// the single mint used by all four invite entries) and REAL redemption
// (preview-join + POST /api/remote-projects over B's mux with a real gate
// cookie). No remote_projects row is hand-seeded for the flow and the
// redemption never calls a handler directly.
//
// With the LAN dead, the single Dial(node) must reach A through the signed
// Tailcat identity. This test reproduces the reported "tailcat tunnel fallback
// exhausted" / "context deadline exceeded": the cached tunnel client's first
// dial times out (cold/stale peer) and dialTailcat short-circuits on
// isUnreachableIdentity WITHOUT retrying with the freshly evicted client, even
// though the confirmed contract is evict-on-timeout -> retry-once-fresh ->
// errTunnelExhausted on genuine failure. The test is RED on the unfixed code.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"espejosync/internal/db"

	"github.com/tailscale/tailcat"
)

const (
	reproOwnerTcAddr = "tc://repro-owner-24.9-02?wire=signed"
	reproOwnerPort   = 9595
	reproLANHost     = "192.0.2.10" // TEST-NET-1: IP literal, LAN-unreachable
)

func TestTailcatDirectModeTwoNodeRepro(t *testing.T) {
	// ---- Node A: owner / custodian, direct mode, HTTP service on 9595 ----
	owner := bootReadinessServer(t)
	ownerOp, err := owner.database.CreateUser("repro24902_owner_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.database.SetSetting("operator_user_id", strconv.FormatInt(ownerOp.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if err := owner.database.SetSetting("lan_invite_host", reproLANHost); err != nil {
		t.Fatal(err)
	}
	owner.network.port = reproOwnerPort
	owner.joinAccept.Port = reproOwnerPort
	// Fake a RUNNING tailcat identity so the mint embeds tc_addr/tc_port without
	// requiring DERP or internet (the tunnel transport is mocked below).
	owner.network.tailcat = &tailcatManager{h: owner.network, addr: reproOwnerTcAddr, running: true}

	tree := t.TempDir()
	if err := os.WriteFile(filepath.Join(tree, "clip.mov"), []byte("two-node-tailcat-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	project, err := owner.database.CreateProject("repro-24.9-02", "", tree, ownerOp.ID)
	if err != nil {
		t.Fatal(err)
	}

	// ---- Node B: collaborator, clean DB, real identity, real mux + gate ----
	collab := bootReadinessServer(t)
	collabOp, err := collab.database.CreateUser("repro24902_collab_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := collab.database.SetSetting("operator_user_id", strconv.FormatInt(collabOp.ID, 10)); err != nil {
		t.Fatal(err)
	}
	collabIdent, err := NewIdentityHandler(collab.database).GetOrCreateIdentity()
	if err != nil || collabIdent == nil {
		t.Fatalf("collaborator identity: %v", err)
	}
	collabMux := http.NewServeMux()
	if err := collab.registerRoutes(collabMux); err != nil {
		t.Fatal(err)
	}
	collabCookie, err := collab.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	wantServerURL := fmt.Sprintf("http://%s:%d", reproLANHost, reproOwnerPort)

	// 1. REAL production mint. The single mint helper used by all four invite
	// entries (GenerateAuthorityJoinTokenForCustodian) signs the custodian
	// triple with A's authority identity. The /api/network/share entry is not
	// usable from a clean two-node LAN rig: its mutual-custodian guard rejects
	// a node with no accepted custodian connection (403), a baseline failure
	// recorded in 24.9-RESEARCH.md — so the harness calls the same production
	// mint helper directly and keeps REDEMPTION over the real mux.
	ownerIdent, err := NewIdentityHandler(owner.database).GetOrCreateIdentity()
	if err != nil || ownerIdent == nil {
		t.Fatalf("authority identity: %v", err)
	}
	token, err := GenerateAuthorityJoinTokenForCustodian(
		owner.joinAccept.JoinSecret, ownerIdent,
		wantServerURL, wantServerURL, reproOwnerTcAddr, reproOwnerPort,
		project.Name, project.ID, "/", "rw", collabIdent.UserID,
		time.Now().Add(24*time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.Split(token, ".")) != 3 {
		t.Fatalf("production mint produced no signed token: segments=%d", len(strings.Split(token, ".")))
	}
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil {
		t.Fatalf("signed grant does not verify: %v", err)
	}
	if claims.TcAddr != reproOwnerTcAddr || claims.TcPort != reproOwnerPort {
		t.Fatalf("signed tc_addr/tc_port = %q/%d, want %q/%d",
			claims.TcAddr, claims.TcPort, reproOwnerTcAddr, reproOwnerPort)
	}

	// 2. REAL redemption over B's mux with B's real gate cookie.
	// An immediately-refusing authority URL keeps the offline preview fast;
	// the signed custodian claim still supplies the real LAN server_url.
	preview := postMuxJSON(t, collabMux, "/api/remote-projects/preview-join", map[string]interface{}{
		"token": token, "server_url": "http://127.0.0.1:1",
	}, collabCookie)
	if preview.Code != http.StatusOK {
		t.Fatalf("preview-join status = %d, body = %s", preview.Code, preview.Body.String())
	}
	var joined struct {
		ProjectID  int64  `json:"project_id"`
		ServerURL  string `json:"server_url"`
		FolderPath string `json:"folder_path"`
		Access     string `json:"access"`
		TcAddr     string `json:"tc_addr"`
		TcPort     int    `json:"tc_port"`
	}
	if err := json.NewDecoder(preview.Body).Decode(&joined); err != nil {
		t.Fatal(err)
	}
	save := postMuxJSON(t, collabMux, "/api/remote-projects", map[string]interface{}{
		"server_url":   joined.ServerURL,
		"project_id":   joined.ProjectID,
		"project_name": project.Name,
		"folder_path":  joined.FolderPath,
		"access":       joined.Access,
		"tailcat_addr": joined.TcAddr,
		"tailcat_port": joined.TcPort,
		"token":        token,
	}, collabCookie)
	if save.Code != http.StatusCreated {
		t.Fatalf("remote-project registration status = %d, body = %s", save.Code, save.Body.String())
	}
	var saved struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(save.Body).Decode(&saved); err != nil || saved.ID == 0 {
		t.Fatalf("registration returned no id: %v", err)
	}
	rp, err := collab.database.GetRemoteProjectByID(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rp.TailcatAddr == "" || rp.TailcatPort != reproOwnerPort {
		t.Fatalf("persisted tailcat = %q/%d, want signed %q/%d",
			rp.TailcatAddr, rp.TailcatPort, reproOwnerTcAddr, reproOwnerPort)
	}
	if tailcatDialPort(rp) != reproOwnerPort {
		t.Fatalf("tailcatDialPort = %d, want signed %d (never server_url vhost port)",
			tailcatDialPort(rp), reproOwnerPort)
	}

	// 3. Owner's local HTTP service, reachable only through the tunnel forward.
	ownerHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("owner-served-via-tunnel"))
	}))
	defer ownerHTTP.Close()
	forwardAddr := strings.TrimPrefix(ownerHTTP.URL, "http://")

	// 4. Collaborator client: LAN dead; tunnel emulates ServedTCPPorts + the
	// cold-cached-client timeout followed by a successful fresh-client retry.
	client := &SyncClient{Database: collab.database}
	client.directDial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return nil, fmt.Errorf("LAN unavailable: %s", addr)
	}
	var mu sync.Mutex
	dialed := []string{}
	client.tailcatDialIdentity = func(addr string, port uint16) {
		mu.Lock()
		defer mu.Unlock()
		dialed = append(dialed, fmt.Sprintf("%s:%d", addr, port))
	}
	attempts := 0
	client.tailcatDial = func(ctx context.Context, _ *tailcat.Client, port uint16) (net.Conn, error) {
		mu.Lock()
		attempts++
		n := attempts
		mu.Unlock()
		if port != reproOwnerPort {
			return nil, fmt.Errorf("ServedTCPPorts rejects %d (owner serves %d)", port, reproOwnerPort)
		}
		if n == 1 {
			// Cold/stale cached client dialing a dead peer: timeout.
			return nil, context.DeadlineExceeded
		}
		// Fresh client after eviction: tunnel forward reaches the owner.
		return (&net.Dialer{}).DialContext(ctx, "tcp", forwardAddr)
	}

	// 5. ONE Dial(node) — real HTTP request through the tunnel fallback.
	httpClient := client.Dial(rp, false)
	resp, err := httpClient.Get(wantServerURL + "/health")
	if err != nil {
		// RED on unfixed code: isUnreachableIdentity short-circuits to
		// errTunnelExhausted after one timed-out attempt, no fresh retry.
		t.Fatalf("pull over Tailcat did not survive cold cached client: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("tunneled response = %d, want 200", resp.StatusCode)
	}

	mu.Lock()
	defer mu.Unlock()
	if attempts != 2 {
		t.Fatalf("tunnel attempts = %d, want 2 (evict + retry fresh on timeout)", attempts)
	}
	for _, d := range dialed {
		want := fmt.Sprintf("%s:%d", reproOwnerTcAddr, reproOwnerPort)
		if d != want {
			t.Errorf("dialed identity = %q, want the signed custodian %q", d, want)
		}
	}
}

// TestTailcatDialPortSignedInviteWinsOverServerURL pins port selection: the
// signed tc_port (RemoteProject.TailcatPort) is used when > 0, the embedded
// Tailcat server's HTTP port (9091) is the default when unset, and the
// server_url vhost port is NEVER used (it differs from the owner's HTTP port).
func TestTailcatDialPortSignedInviteWinsOverServerURL(t *testing.T) {
	tests := []struct {
		name string
		rp   *db.RemoteProject
		want uint16
	}{
		{"signed tc_port wins", &db.RemoteProject{TailcatPort: 9595, ServerURL: "http://192.0.2.10:8080"}, 9595},
		{"unset falls back to 9091, not server_url port", &db.RemoteProject{TailcatPort: 0, ServerURL: "http://192.0.2.10:8080"}, 9091},
		{"nil remote project defaults to 9091", nil, 9091},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tailcatDialPort(tt.rp); got != tt.want {
				t.Fatalf("tailcatDialPort = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestIsUnreachableIdentityTimeoutVsOther pins the narrow discriminator: a
// deadline/timeout means the single Tailcat identity is unreachable (retry
// once fresh, then errTunnelExhausted); any other dial error keeps the
// legitimate fresh-client retry path.
func TestIsUnreachableIdentityTimeoutVsOther(t *testing.T) {
	if !isUnreachableIdentity(context.DeadlineExceeded) {
		t.Error("context.DeadlineExceeded should be unreachable-identity")
	}
	if !isUnreachableIdentity(&net.OpError{Op: "dial", Err: context.DeadlineExceeded}) {
		t.Error("net.Error wrapping DeadlineExceeded should be unreachable-identity")
	}
	if isUnreachableIdentity(errors.New("stale tunnel peer")) {
		t.Error("a plain dial error is not an unreachable identity")
	}
	if isUnreachableIdentity(nil) {
		t.Error("nil is not an unreachable identity")
	}
}

// TestReplaceTailcatClientEvictsCached pins that eviction installs a fresh
// client so later requests reuse the recovered tunnel instead of the dead peer.
func TestReplaceTailcatClientEvictsCached(t *testing.T) {
	c := &SyncClient{}
	addr := "tc://evict-me?wire=signed"
	cached := c.tailcatClientFor(addr)
	fresh := c.replaceTailcatClient(addr)
	if fresh == cached {
		t.Fatal("replaceTailcatClient returned the same cached client")
	}
	c.tailcatMu.Lock()
	current := c.tailcatClients[addr]
	c.tailcatMu.Unlock()
	if current != fresh {
		t.Fatal("replaceTailcatClient did not install the fresh client in the cache")
	}
}

// TestDialFallsBackToTailcatWhenDirectProbeFails pins that an IP-literal
// ServerURL whose direct probe fails takes the tunnel fallback: dialTailcat
// is invoked with the signed port, and a genuine tailcat failure surfaces as
// errTunnelExhausted.
func TestDialFallsBackToTailcatWhenDirectProbeFails(t *testing.T) {
	c := &SyncClient{}
	rp := &db.RemoteProject{
		ServerURL:   fmt.Sprintf("http://%s:%d", reproLANHost, reproOwnerPort),
		TailcatAddr: reproOwnerTcAddr,
		TailcatPort: reproOwnerPort,
	}
	c.directDial = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("LAN dead: " + reproLANHost)
	}
	var tailcatCalled bool
	c.tailcatDial = func(context.Context, *tailcat.Client, uint16) (net.Conn, error) {
		tailcatCalled = true
		return nil, context.DeadlineExceeded
	}

	transport := c.Dial(rp, false).Transport.(*http.Transport)
	_, err := transport.DialContext(context.Background(), "tcp", reproLANHost+":"+strconv.Itoa(reproOwnerPort))
	if !tailcatCalled {
		t.Fatal("dialTailcat was not invoked after the direct probe failed")
	}
	if !errors.Is(err, errTunnelExhausted) {
		t.Fatalf("dial error = %v, want errTunnelExhausted (genuine tunnel failure)", err)
	}
}
