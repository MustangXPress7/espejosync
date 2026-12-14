package server

// 24.15-11 (S1, debug Z4): multipart push progress must be reported while
// the HTTP request body is actually being transmitted, not while the body
// is copied into the in-memory buffer before the request exists. With the
// buffer-copy reporting, the panel already shows bytes==total (100%,
// frozen speed) before any network byte moves, and nothing reports during
// the real transmission.

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestMultipartPushProgressReportsDuringWireTransmission(t *testing.T) {
	_, d, project, _ := setupUploadFixture(t)

	partialSeen := make(chan struct{})
	releaseBody := make(chan struct{})
	var once sync.Once
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/sync/push" {
			http.NotFound(w, r)
			return
		}
		buf := make([]byte, 8192)
		if _, err := io.ReadFull(r.Body, buf); err != nil {
			t.Logf("stub partial read: %v", err)
		}
		once.Do(func() { close(partialSeen) })
		<-releaseBody
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"count": 1, "change_ids": []int{1}})
	}))
	defer stub.Close()

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := bytes.Repeat([]byte("0123456789abcdef"), 1<<20) // 16 MiB, multipart (<64 MiB chunk threshold)
	if err := os.WriteFile(filepath.Join(localDir, "clip.mp4"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject(stub.URL, "media", project.ID, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, localDir); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(stub.URL, project.ID)
	if err != nil || rp == nil {
		t.Fatalf("remote project fixture: rp=%v err=%v", rp, err)
	}

	type progressEvent struct{ sent, total int64 }
	var mu sync.Mutex
	var reports []progressEvent
	client := &SyncClient{
		Database: d,
		OnProgress: func(rpID int64, phase, transport string, sent, total int64) {
			mu.Lock()
			reports = append(reports, progressEvent{sent, total})
			mu.Unlock()
		},
	}

	type pushResult struct {
		n   int
		err error
	}
	done := make(chan pushResult, 1)
	go func() {
		n, perr := client.PushChanges(rp)
		done <- pushResult{n, perr}
	}()

	// The receiver has taken the first bytes and is now blocked: the HTTP
	// body is genuinely mid-transmission.
	select {
	case <-partialSeen:
	case <-time.After(15 * time.Second):
		close(releaseBody)
		t.Fatal("stub never received the first body bytes")
	}

	mu.Lock()
	snapshot := append([]progressEvent(nil), reports...)
	mu.Unlock()

	releaseBody <- struct{}{} // unblock exactly one attempt; retries (if any) read freely below via closed guard
	// NOTE: releaseBody is not closed so a retry handler would block; DoWithRetry
	// only retries on error, and the unblocked attempt answers 200.

	var midWire, atTotal int
	for _, r := range snapshot {
		if r.total > 0 && r.sent > 0 && r.sent < r.total {
			midWire++
		}
		if r.total > 0 && r.sent >= r.total {
			atTotal++
		}
	}
	if midWire == 0 {
		close(releaseBody)
		t.Fatalf("no partial progress report during wire transmission (snapshot=%d reports, first=%v): multipart progress must track the HTTP body, not the pre-request buffer copy", len(snapshot), func() any {
			if len(snapshot) > 0 {
				return snapshot[0]
			}
			return nil
		}())
	}
	if atTotal > 0 {
		t.Fatalf("%d progress reports already at total while receiver is blocked mid-body: bytes==total before the network sends (buffer-copy reporting)", atTotal)
	}

	select {
	case res := <-done:
		if res.err != nil || res.n != 1 {
			t.Fatalf("push: n=%d err=%v, want 1/nil", res.n, res.err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("push did not finish after body release")
	}

	mu.Lock()
	finalReports := append([]progressEvent(nil), reports...)
	mu.Unlock()
	reachedTotal := false
	for _, r := range finalReports {
		if r.total > 0 && r.sent >= r.total {
			reachedTotal = true
		}
	}
	if !reachedTotal {
		t.Fatalf("no progress report reached total after completion (%d reports)", len(finalReports))
	}
}
