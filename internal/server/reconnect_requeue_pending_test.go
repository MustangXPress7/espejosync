package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"espejosync/internal/sync"
)

// Server->owner pending transfer parking accumulates exponential retry backoff
// while the owner is away. When the owner reconnects (its first task on
// connecting is to check what the custodian left pending for transfer), the
// pending rows must be requeued as immediately due and re-attempted through
// the EXISTING single parking + single forward drain, without waiting out a
// stale next_retry_at and without any new endpoint, dialer or queue.
//
// Scenario-11 (TEST-3NODES paso 11), server mode, hosted-only custodian.
func TestReconnectRequeuesPendingServerToOwner(t *testing.T) {
	cust := bootReadinessServer(t)
	custOp, err := cust.database.CreateUser("cust_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = cust.database.SetSetting("operator_user_id", strconv.FormatInt(custOp.ID, 10))
	_ = cust.database.SetSetting("server_mode", "1")
	custMux := http.NewServeMux()
	if err := cust.registerRoutes(custMux); err != nil {
		t.Fatal(err)
	}
	custSrv := httptest.NewServer(custMux)
	defer custSrv.Close()
	custURL := custSrv.URL

	tree := t.TempDir()
	_ = os.WriteFile(filepath.Join(tree, "clip.mov"), []byte("base"), 0o644)
	projID := int64(424242)

	// Recording owner node (real HTTP, accepts /api/sync/push).
	var ownerPushes atomic.Int64
	ownerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		ownerPushes.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer ownerSrv.Close()

	// Custodian-issued sync credential for the server->owner hop + a separate
	// collaborator credential for the inbound push + the owner-pull trigger.
	syncUser, _ := cust.database.CreateUser("sync_owner", "syncpass", "user", 0)
	_ = cust.database.AddProjectMember(projID, syncUser.ID, "/", "rw")
	bindHostedProjectOwner(cust.database, projID, "did:ed25519:owner-scratch")
	if err := cust.database.AddRemoteProject(ownerSrv.URL, "hosted", projID, "/", "rw", "sync_owner", "syncpass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := cust.database.UpdateRemoteProjectLocalPath(1, tree); err != nil {
		t.Fatal(err)
	}
	hostedUser, hostedPass, err := ensureHostedSyncCredentials(cust.database, projID)
	if err != nil {
		t.Fatal(err)
	}
	if hu, _ := cust.database.GetUser(hostedUser); hu != nil {
		_ = cust.database.AddProjectMember(projID, hu.ID, "/", "rw")
	}

	// Collaborator pushes a change while the authority is away.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("project_id", strconv.FormatInt(projID, 10))
	_ = mw.WriteField("instance_id", "inst-collab")
	_ = mw.WriteField("instance_name", "Colaborador")
	ops, _ := json.Marshal([]sync.Op{{Type: "upload", Path: "nuevo.mp4", Size: 5}})
	_ = mw.WriteField("ops", string(ops))
	manifest := sync.Manifest{"nuevo.mp4": {Hash: "h", Size: 5, MTime: 1}, "clip.mov": {Hash: "x", Size: 4, MTime: 1}}
	_ = mw.WriteField("manifest", manifest.Marshal())
	part, _ := mw.CreateFormFile("nuevo.mp4", "nuevo.mp4")
	_, _ = part.Write([]byte("hola!"))
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, custURL+"/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.SetBasicAuth(hostedUser, hostedPass)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("collab push status=%d", resp.StatusCode)
	}

	// One server->owner pending transfer parked.
	var bridgeCount int
	_ = cust.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE source='bridge_queues' AND direction='to_authority' AND state='parked'`).Scan(&bridgeCount)
	if bridgeCount != 1 {
		t.Fatalf("parked bridge_queues/to_authority=%d, want 1", bridgeCount)
	}

	// Owner was offline: accumulated backoff pushed next_retry_at far out.
	future := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	if _, err := cust.database.Exec(`UPDATE parking SET next_retry_at=?, attempts=5 WHERE source='bridge_queues'`, future); err != nil {
		t.Fatal(err)
	}
	if due := cust.database.GetDueBridge(); len(due) != 0 {
		t.Fatalf("BEFORE reconnect: pending due=%d, want 0 (backoff accumulated while owner offline)", len(due))
	}

	// Owner reconnects: its first task on this project is a pull.
	start := time.Now()
	pullBody, _ := json.Marshal(map[string]interface{}{"project_id": projID, "since": ""})
	pullReq, _ := http.NewRequest(http.MethodPost, custURL+"/api/sync/pull", bytes.NewReader(pullBody))
	pullReq.Header.Set("Content-Type", "application/json")
	pullReq.SetBasicAuth("sync_owner", "syncpass")
	pullResp, err := http.DefaultClient.Do(pullReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = pullResp.Body.Close()
	if pullResp.StatusCode != http.StatusOK {
		t.Fatalf("owner pull status=%d", pullResp.StatusCode)
	}

	// Requeued as immediately due on reconnect: stale backoff cleared (only
	// next_retry_at; attempts stay auditable).
	var nextRetryAt string
	var attempts int
	_ = cust.database.QueryRow(`SELECT next_retry_at, attempts FROM parking WHERE source='bridge_queues'`).Scan(&nextRetryAt, &attempts)
	if nra, perr := time.Parse(time.RFC3339, nextRetryAt); perr == nil && nra.After(time.Now().Add(30*time.Second)) {
		t.Fatalf("AFTER reconnect: next_retry_at still stale %q (requeue did not clear backoff)", nextRetryAt)
	}
	if attempts != 5 {
		t.Fatalf("AFTER reconnect: attempts=%d, want 5 (kept auditable; only next_retry_at reset)", attempts)
	}

	// The async kick drains to the owner now, not after backoff+tick. Do not
	// assert on GetDueBridge here: the kicked drain may already have marked
	// the row delivered — owner receiving it IS the assertion.
	deadline := time.Now().Add(5 * time.Second)
	for ownerPushes.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if ownerPushes.Load() == 0 {
		t.Fatalf("owner did not receive pending server->owner transfer after reconnect; elapsed=%v", time.Since(start))
	}
	t.Logf("owner received pending server->owner transfer %v after reconnect", time.Since(start))
}
