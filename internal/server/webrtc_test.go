package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// loopbackWebRTC configures Pion for in-process transfers: loopback host
// candidates, no mDNS obfuscation, UDP4 only and zero acceptance waits.
func loopbackWebRTC(t *testing.T) {
	t.Helper()
	old := webrtcSettingHook
	webrtcSettingHook = func(se *webrtc.SettingEngine) {
		se.SetIncludeLoopbackCandidate(true)
		se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
		se.SetHostAcceptanceMinWait(0)
		se.SetSrflxAcceptanceMinWait(0)
		se.SetRelayAcceptanceMinWait(0)
		se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	}
	t.Cleanup(func() { webrtcSettingHook = old })
}

func TestWebRTCTransferLoopback(t *testing.T) {
	loopbackWebRTC(t)
	h, d, project, collabID := setupUploadFixture(t)

	content := bytes.Repeat([]byte("P2O"), 500) // 1500 B
	spec := SendSpec{
		Path:         "media/clip.bin",
		Size:         int64(len(content)),
		SHA256:       shaHex(content),
		InstanceID:   "instA",
		InstanceName: "PC-Collab",
	}

	ownerMux := http.NewServeMux()
	ownerMux.HandleFunc("/api/transport/offer", func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), UserIDKey, collabID)
		h.handleTransportOffer(w, r.WithContext(ctx))
	})
	srv := httptest.NewServer(ownerMux)
	defer srv.Close()

	rp := &db.RemoteProject{ServerURL: srv.URL, ProjectID: project.ID, Username: "collab", Password: "pass"}

	tr := newWebRTCTransport(&SyncClient{})
	err := tr.Send(context.Background(), rp, spec, bytes.NewReader(content), nil)
	if err != nil {
		t.Fatalf("webrtc send failed: %v", err)
	}

	changes, err := d.GetPendingChanges(project.ID)
	if err != nil || len(changes) != 1 {
		t.Fatalf("expected 1 pending change, got %d (%v)", len(changes), err)
	}
	if changes[0].StagedKey == "" {
		t.Fatal("pending change has no staged_key")
	}
	projectDir := filepath.Join(h.StorageRoot, "proj")
	staged, err := stagedFile(project.ID, projectDir, h.StorageRoot, h.TempDir, collabID, "media/clip.bin", changes[0].StagedKey)
	if err != nil {
		t.Fatalf("staged key lookup failed after WebRTC transfer: %v", err)
	}
	got, err := os.ReadFile(staged)
	if err != nil {
		t.Fatalf("staged file missing after WebRTC transfer: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("staged content mismatch (%d bytes vs %d)", len(got), len(content))
	}
	if changes[0].SourceInstance != "instA" {
		t.Fatalf("pending source instance = %q", changes[0].SourceInstance)
	}
}

func TestLargeFileUsesHTTPChunkTransport(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	d := newTestDB(t)
	defer d.Close()

	localDir := filepath.Join(t.TempDir(), "local")
	os.MkdirAll(filepath.Join(localDir, "media"), 0o755)
	big := bytes.Repeat([]byte("W"), 3000)
	os.WriteFile(filepath.Join(localDir, "media", "big.mp4"), big, 0o644)
	small := []byte("small file")
	os.WriteFile(filepath.Join(localDir, "small.txt"), small, 0o644)

	content := map[string][]byte{"media/big.mp4": big, "small.txt": small}
	owner := newFakeOwner(content)
	offerCalls := 0
	// The main push path now sends large files through the resumable HTTP chunk
	// protocol directly (sendLargeFileWithClient). No WebRTC signaling is
	// attempted, so this endpoint must never be called.
	owner.mux.HandleFunc("/api/transport/offer", func(w http.ResponseWriter, r *http.Request) {
		offerCalls++
		http.Error(w, `{"error":"no p2p here"}`, http.StatusServiceUnavailable)
	})
	server := httptest.NewServer(owner.mux)
	defer server.Close()

	d.AddRemoteProject(server.URL, "proj", 42, "/", "rw", "collab", "pass", "", 0)
	d.UpdateRemoteProjectLocalPath(1, localDir)
	rp, err := d.GetRemoteProject(server.URL, 42)
	if err != nil {
		t.Fatal(err)
	}

	c := &SyncClient{Database: d} // no transport_mode setting → auto
	n, err := c.PushChanges(rp)
	if err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 ops pushed, got %d", n)
	}
	if offerCalls != 0 {
		t.Fatalf("expected no WebRTC signaling attempts (HTTP chunk transport), got %d", offerCalls)
	}
	if !owner.completeOK {
		t.Fatal("HTTP chunked upload never completed")
	}
	if got := owner.sessions["up-media/big.mp4"]; got == nil || !bytes.Equal(got.Bytes(), big) {
		t.Fatalf("fallback upload delivered wrong content (%d bytes)", len(got.Bytes()))
	}
}

func TestTransportModeHTTPSkipsWebRTC(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	d := newTestDB(t)
	defer d.Close()
	d.SetSetting("transport_mode", "http")

	localDir := filepath.Join(t.TempDir(), "local")
	os.MkdirAll(localDir, 0o755)
	big := bytes.Repeat([]byte("H"), 3000)
	os.WriteFile(filepath.Join(localDir, "big.bin"), big, 0o644)

	owner := newFakeOwner(map[string][]byte{"big.bin": big})
	owner.mux.HandleFunc("/api/transport/offer", func(w http.ResponseWriter, r *http.Request) {
		t.Error("signaling attempted while transport_mode=http")
	})
	server := httptest.NewServer(owner.mux)
	defer server.Close()

	d.AddRemoteProject(server.URL, "proj", 42, "/", "rw", "collab", "pass", "", 0)
	d.UpdateRemoteProjectLocalPath(1, localDir)
	rp, _ := d.GetRemoteProject(server.URL, 42)

	c := &SyncClient{Database: d}
	if _, err := c.PushChanges(rp); err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if !owner.completeOK {
		t.Fatal("chunked upload never completed")
	}
}

func TestUploadSessionSweepDropsIdle(t *testing.T) {
	h, _, _, _ := setupUploadFixture(t)

	uploadMu.Lock()
	uploads["old-session"] = &uploadSession{ID: "old-session", CreatedAt: time.Now().Add(-48 * time.Hour)}
	uploads["fresh-session"] = &uploadSession{ID: "fresh-session", CreatedAt: time.Now()}
	uploadMu.Unlock()

	h.sweepStaleUploads()

	uploadMu.Lock()
	_, oldGone := uploads["old-session"]
	_, freshKept := uploads["fresh-session"]
	delete(uploads, "fresh-session") // don't leak into other tests
	uploadMu.Unlock()

	if oldGone {
		t.Fatal("stale session was not swept")
	}
	if !freshKept {
		t.Fatal("fresh session was wrongly swept")
	}
}
