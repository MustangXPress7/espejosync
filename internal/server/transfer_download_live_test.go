package server

// 24.15-11 (S3, servidofeo custodian): hosted pull downloads are the
// custodian-visible "bajando" during a served pull, but handleFile only
// reported AFTER http.ServeContent finished streaming each file — so on
// the custodian UI a large download showed nothing at any moment until
// the file completed. This test blocks the response writer mid-stream
// and requires a live download report (real written bytes, < total)
// while the handler is still streaming. The final post-completion
// report/TTL behaviour is pinned separately by
// TestDownloadReportObservableAfterHandlerReturn and must not regress.

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

type blockingResponseWriter struct {
	header  http.Header
	mu      sync.Mutex
	code    int
	started chan struct{}
	release <-chan struct{}
	once    sync.Once
	writes  int
	written int64
}

func (w *blockingResponseWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *blockingResponseWriter) WriteHeader(code int) {
	w.mu.Lock()
	w.code = code
	w.mu.Unlock()
}

func (w *blockingResponseWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.writes++
	second := w.writes == 2
	w.mu.Unlock()
	if second {
		// First chunk already crossed (and, post-fix, was reported);
		// block the stream here so the test can poll mid-download.
		w.once.Do(func() { close(w.started) })
		<-w.release
	}
	w.mu.Lock()
	w.written += int64(len(p))
	w.mu.Unlock()
	return len(p), nil
}

func TestDownloadReportsLiveDuringStreaming(t *testing.T) {
	h, d, project, collabID := setupUploadFixture(t)
	_ = addResolvedRpFixture(t, d, project.ID)
	reportID := project.ID
	mux, cookieVal := receiverStatusMux(t)
	defer clearTransferComposite(reportID, "sync", "download", "")

	content := bytes.Repeat([]byte("0123456789abcdef"), 512<<10) // 8 MiB: many ServeContent writes
	projDir := filepath.Join(h.StorageRoot, "proj")
	if err := os.WriteFile(filepath.Join(projDir, "big.mov"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	bw := &blockingResponseWriter{started: started, release: release}
	target := "/api/sync/file?project_id=" + strconv.FormatInt(project.ID, 10) + "&path=big.mov"
	req := reqWithUser("GET", target, "", collabID, "")
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.handleFile(bw, req)
	}()

	select {
	case <-started:
	case <-time.After(15 * time.Second):
		close(release)
		t.Fatal("download never started streaming")
	}

	// Mid-stream: the custodian poll for this project must already read
	// an active download with real (partial) bytes.
	st := receiverGetStatus(t, mux, cookieVal, "pull", reportID)
	if !st.Active || st.Direction != "download" {
		close(release)
		t.Fatalf("pull/status mid-download = %+v, want active download while streaming", st)
	}
	if st.Bytes <= 0 || st.Bytes >= int64(len(content)) {
		close(release)
		t.Fatalf("pull/status mid-download bytes=%d total=%d, want 0 < bytes < total", st.Bytes, st.Total)
	}
	if st.Total != int64(len(content)) {
		close(release)
		t.Fatalf("pull/status mid-download total=%d, want %d", st.Total, len(content))
	}

	close(release)
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("download did not finish after writer release")
	}

	// Post-completion report remains observable (TTL), as pinned by the
	// existing download test.
	st = receiverGetStatus(t, mux, cookieVal, "pull", reportID)
	if !st.Active || st.Bytes != int64(len(content)) {
		t.Fatalf("pull/status after download = %+v, want active bytes %d", st, len(content))
	}
	_ = bw.written
}
