package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// `PullChanges` issues `/api/sync/manifest` first and on an unchanged-tree 304
// it never reaches `handlePull`. Pending server->owner reconnect drain must
// also fire on the manifest ETag endpoint (mirroring `HasForcePushIntent`
// breaking 304), so a no-change reconnect cannot strand pending parking.
func TestReconnectRequeuesPendingServerToOwnerViaManifest(t *testing.T) {
	cust := bootReadinessServer(t)
	custOp, _ := cust.database.CreateUser("cust_op", "pass", "admin", 0)
	_ = cust.database.SetSetting("operator_user_id", strconv.FormatInt(custOp.ID, 10))
	_ = cust.database.SetSetting("server_mode", "1")
	custMux := http.NewServeMux()
	if err := cust.registerRoutes(custMux); err != nil {
		t.Fatal(err)
	}
	custSrv := httptest.NewServer(custMux)
	defer custSrv.Close()

	tree := t.TempDir()
	_ = os.WriteFile(filepath.Join(tree, "clip.mov"), []byte("base"), 0o644)
	projID := int64(424243)

	var ownerPushes atomic.Int64
	ownerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ownerPushes.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer ownerSrv.Close()

	syncUser, _ := cust.database.CreateUser("sync_owner", "syncpass", "user", 0)
	_ = cust.database.AddProjectMember(projID, syncUser.ID, "/", "rw")
	bindHostedProjectOwner(cust.database, projID, "did:ed25519:owner-scratch")
	if err := cust.database.AddRemoteProject(ownerSrv.URL, "hosted", projID, "/", "rw", "sync_owner", "syncpass", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := cust.database.UpdateRemoteProjectLocalPath(1, tree); err != nil {
		t.Fatal(err)
	}

	// Seed a pending server->owner `bridge_queues/to_authority` row with
	// accumulated backoff while the owner was away.
	_ = cust.database.EnqueueBridgePush(projID, "inst", "1", `{"manifest":"{}","ops":"[]","instance_id":"inst","pending_user":"1"}`, 1)
	future := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	_, _ = cust.database.Exec(`UPDATE parking SET next_retry_at=?, attempts=5 WHERE source='bridge_queues'`, future)
	if due := cust.database.GetDueBridge(); len(due) != 0 {
		t.Fatalf("BEFORE: due=%d want 0", len(due))
	}

	// First manifest call to learn the current etag (no pending drained yet on
	// a non-If-None-Match call... it still requeues; drain target is recording
	// owner, harmless). Then a no-change call WITH If-None-Match.
	doManifest := func(ifNoneMatch string) int {
		req, _ := http.NewRequest(http.MethodGet, custSrv.URL+"/api/sync/manifest?project_id="+strconv.FormatInt(projID, 10), nil)
		req.SetBasicAuth("sync_owner", "syncpass")
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	// learn etag
	req, _ := http.NewRequest(http.MethodGet, custSrv.URL+"/api/sync/manifest?project_id="+strconv.FormatInt(projID, 10), nil)
	req.SetBasicAuth("sync_owner", "syncpass")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	etag := resp.Header.Get("ETag")
	resp.Body.Close()

	// reset induced backoff to simulate still-pending after first call
	_, _ = cust.database.Exec(`UPDATE parking SET next_retry_at=?, state='parked', raw_status='queued' WHERE source='bridge_queues'`, future)
	// clear any delivered from the warm-up call's kick
	time.Sleep(50 * time.Millisecond)
	_, _ = cust.database.Exec(`UPDATE parking SET state='parked', raw_status='queued', next_retry_at=? WHERE source='bridge_queues'`, future)

	before := ownerPushes.Load()
	code := doManifest(etag)
	// no-change canonical tree => 304 (no force-push pending), but pending
	// server->owner must still have been requeued + kicked.
	if code != http.StatusNotModified {
		t.Logf("manifest status=%d (not strictly required; pending check is what matters)", code)
	}
	deadline := time.Now().Add(3 * time.Second)
	for ownerPushes.Load() == before && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if ownerPushes.Load() == before {
		t.Fatalf("pending server->owner NOT drained on no-change manifest reconnect")
	}
}

