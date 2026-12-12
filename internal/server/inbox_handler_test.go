package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

// pushToServerRig seeds an owner, a local project, the matching
// remote_projects row, an approved collaborator member and a valid owner
// delegation, then builds a push-to-server request carrying N changes.
type pushToServerRig struct {
	Database   *db.Database
	Request    *http.Request
	ProjectID  int64
	ProjectName string
}

func newPushToServerRig(t *testing.T, projectName string, changes []map[string]interface{}) *pushToServerRig {
	t.Helper()
	d := newTestDB(t)

	ownerUser, err := d.CreateUser("owner_cr02", "pass123", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject(projectName, "", "", ownerUser.ID)
	if err != nil {
		t.Fatal(err)
	}

	owner, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	bindHostedProjectOwner(d, proj.ID, owner.UserID)

	const collab = "collab_cr02"
	if _, err := d.CreateUser(collab, "pass123", "user", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://hub.test", projectName, proj.ID, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProjectMember(proj.ID, nil, collab, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	aud := crypto.DelegationAudienceForProject(proj.ID)
	delegation, err := crypto.CreateDelegation(owner.UserID, aud, "send,receive", 15*time.Minute, owner.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}

	body, err := json.Marshal(map[string]interface{}{
		"project_id": proj.ID,
		"member_did": collab,
		"kind":       "change_delta",
		"changes":    changes,
		"delegation": delegation,
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/sync/push-to-server", strings.NewReader(string(body)))
	// syncAuth normally populates these from Basic Auth; set them directly so
	// the handler sees the authenticated caller when invoked without the mux.
	req = req.WithContext(context.WithValue(req.Context(), UserKey, collab))
	req = req.WithContext(context.WithValue(req.Context(), UserIDKey, ownerUser.ID))

	return &pushToServerRig{Database: d, Request: req, ProjectID: proj.ID, ProjectName: projectName}
}

// captureReport installs the test hook and returns the last captured
// TransferState, failing if ReportTransferDetailed never fired.
func captureReport(t *testing.T) func() TransferState {
	t.Helper()
	var mu sync.Mutex
	var st TransferState
	var got bool
	testHookReportTransferDetailed = func(s TransferState) {
		mu.Lock()
		st = s
		got = true
		mu.Unlock()
	}
	t.Cleanup(func() { testHookReportTransferDetailed = nil })
	return func() TransferState {
		mu.Lock()
		defer mu.Unlock()
		if !got {
			t.Fatal("ReportTransferDetailed was not called")
		}
		return st
	}
}

// TestPushToServerReportsZeroBytesNotChangeCount is the CR-02 regression test:
// handlePushToServer must report 0 bytes (not the change count) to
// ReportTransferDetailed for a push-to-server (inbox) request, because a parked
// change has no verified byte boundary yet (INV-12 / transfer.go contract: no
// fabricated bytes).
func TestPushToServerReportsZeroBytesNotChangeCount(t *testing.T) {
	// N changes (> 0): the bug reported int64(N) as bytes (CR-02).
	changes := []map[string]interface{}{
		{"type": "upload", "path": "video_01.mp4", "size": 1_000_000},
		{"type": "upload", "path": "video_02.mp4", "size": 2_000_000},
		{"type": "delete", "path": "old.bin"},
	}
	rig := newPushToServerRig(t, "Proyecto Transfer", changes)
	defer rig.Database.Close()

	getReport := captureReport(t)
	h := &InboxHandler{Database: rig.Database}
	rec := httptest.NewRecorder()
	h.handlePushToServer(rec, rig.Request)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("push-to-server = %d, want 202: %s", rec.Code, rec.Body.String())
	}

	st := getReport()
	if st.Phase != "push" {
		t.Errorf("phase=%q, want push", st.Phase)
	}
	if st.Direction != "push" {
		t.Errorf("direction=%q, want push", st.Direction)
	}
	if st.Source != "inbox" {
		t.Errorf("source=%q, want inbox", st.Source)
	}
	if st.Bytes != 0 {
		t.Errorf("bytes=%d, want 0 (change count %d is not a byte count)", st.Bytes, len(changes))
	}
	if st.Total != 0 {
		t.Errorf("total=%d, want 0 (no verified byte boundary yet)", st.Total)
	}
	if st.ProjectName != rig.ProjectName {
		t.Errorf("project_name=%q, want %q", st.ProjectName, rig.ProjectName)
	}
	if st.ID != strconv.FormatInt(rig.ProjectID, 10) {
		t.Errorf("id=%q, want %q", st.ID, strconv.FormatInt(rig.ProjectID, 10))
	}
	if st.Kind != "transfer" {
		t.Errorf("kind=%q, want transfer", st.Kind)
	}
	if st.SessionID != "" {
		t.Errorf("session_id=%q, want empty", st.SessionID)
	}
	if st.RealAck {
		t.Errorf("real_ack=%v, want false (parked; authority applies at review)", st.RealAck)
	}
}

// TestPushToServerReportsProjectMetadata verifies the project metadata
// (name and id) is still passed through to ReportTransferDetailed when the
// byte count is honest zero, and that N changes never become N bytes.
func TestPushToServerReportsProjectMetadata(t *testing.T) {
	changes := []map[string]interface{}{
		{"type": "upload", "path": "clip_a.mp4", "size": 42},
		{"type": "move", "path": "clip_b.mp4"},
		{"type": "delete", "path": "clip_c.mp4"},
		{"type": "upload", "path": "clip_d.mp4", "size": 7},
		{"type": "move", "path": "clip_e.mp4"},
	}
	rig := newPushToServerRig(t, "Otro Proyecto", changes)
	defer rig.Database.Close()

	getReport := captureReport(t)
	h := &InboxHandler{Database: rig.Database}
	rec := httptest.NewRecorder()
	h.handlePushToServer(rec, rig.Request)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("push-to-server = %d, want 202: %s", rec.Code, rec.Body.String())
	}

	st := getReport()
	if st.Bytes != 0 {
		t.Errorf("bytes=%d, want 0 (%d changes are not bytes)", st.Bytes, len(changes))
	}
	if st.Total != 0 {
		t.Errorf("total=%d, want 0", st.Total)
	}
	if st.ProjectName != rig.ProjectName {
		t.Errorf("project_name=%q, want %q", st.ProjectName, rig.ProjectName)
	}
	if st.ID != strconv.FormatInt(rig.ProjectID, 10) {
		t.Errorf("id=%q, want %q", st.ID, strconv.FormatInt(rig.ProjectID, 10))
	}
	if st.Phase != "push" || st.Direction != "push" || st.Source != "inbox" {
		t.Errorf("phase=%q direction=%q source=%q, want push/push/inbox", st.Phase, st.Direction, st.Source)
	}
}
