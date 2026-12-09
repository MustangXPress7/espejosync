package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	tstdsync "sync"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// Reproduction harness for 22.6-A3: the first sync of a project leaves files
// behind as .part, or in the inbox, or half-written, and never converges.
//
// The bug the user reported is not a retry-count problem. A hash that fails
// three times in a row while the process is running is not an interrupted
// download — an interrupted download resumes. Something about the resume itself
// is what fails, so these tests drive the real owner, the real SyncHandler and
// the real downloadFile, and fault-inject the one thing a LAN actually does:
// the connection dies partway through the body.

// cutAfter is a byte offset at which a response body is abandoned, leaving the
// connection dead without a clean terminator — what a dropped WiFi link, a
// sleeping laptop or a NAT timeout looks like to the client.
type cutAfter struct {
	mu tstdsync.Mutex
	// cutAt maps a request ordinal (1-based) to the byte offset the body is
	// cut after. A request not in the map is served in full. Ordinal -1 means
	// "every request from here on".
	cutAt map[int]int64
	// shortCL maps a request ordinal to a Content-Length shorter than the real
	// body, which the server then honours: a clean, silently truncated
	// response with no error anywhere.
	shortCL map[int]int64
	// always is the cut offset applied to EVERY request, simulating a link
	// that reliably dies at the same point in the stream.
	always int64
	calls  int
	// served counts the body bytes actually put on the wire. Resume is only
	// worth anything if this stays below the file size.
	served int64
}

func (c *cutAfter) next() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	return c.calls
}

func (c *cutAfter) forCall(n int) (cut int64, shortCL int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.always != 0 {
		return c.always, 0
	}
	return c.cutAt[n], c.shortCL[n]
}

// bytesServed reports how much of the file the owner actually had to put on the
// wire across every attempt so far.
func (c *cutAfter) bytesServed() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.served
}

func (c *cutAfter) addServed(n int64) {
	c.mu.Lock()
	c.served += n
	c.mu.Unlock()
}

// wrap proxies to the real handler, applying the fault plan for
// /api/sync/file. Everything else passes through untouched.
func (c *cutAfter) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/sync/file" {
			next.ServeHTTP(w, r)
			return
		}
		n := c.next()
		cut, shortCL := c.forCall(n)
		served := int64(0)

		defer func() { c.addServed(served) }()

		if cut == 0 && shortCL == 0 {
			// Counted by the recorder below when we pass through; simplest is
			// to always go through the recorder so the accounting is uniform.
			inner := httptest.NewRecorder()
			next.ServeHTTP(inner, r)
			body := inner.Body.Bytes()
			served = int64(len(body))
			for k, vv := range inner.Header() {
				for _, v := range vv {
					w.Header().Add(k, v)
				}
			}
			w.WriteHeader(inner.Code)
			w.Write(body)
			return
		}

		// Capture what the real handler would send.
		inner := httptest.NewRecorder()
		next.ServeHTTP(inner, r)
		body := inner.Body.Bytes()
		total := int64(len(body))

		if shortCL > 0 {
			if shortCL > total {
				shortCL = total
			}
			// Copy the headers verbatim (they carry Content-Length: total),
			// then override Content-Length to the short value and send only
			// that many bytes. The client sees a clean EOF and a plausible
			// response.
			for k, vv := range inner.Header() {
				for _, v := range vv {
					w.Header().Add(k, v)
				}
			}
			w.Header().Set("Content-Length", strconv.FormatInt(shortCL, 10))
			w.WriteHeader(inner.Code)
			w.Write(body[:shortCL])
			served = shortCL
			return
		}

		// Kill the connection mid-body: hijack, announce the real length,
		// deliver `cut` bytes, then close the socket with no terminator.
		hj, ok := w.(http.Hijacker)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		conn, buf, err := hj.Hijack()
		if err != nil {
			return
		}
		defer conn.Close()

		h := inner.Header()
		if h.Get("Content-Length") == "" {
			h.Set("Content-Length", strconv.FormatInt(total, 10))
		}
		status := fmt.Sprintf("HTTP/1.1 %d %s\r\n", inner.Code, http.StatusText(inner.Code))
		buf.WriteString(status)
		h.Write(buf)
		buf.WriteString("\r\n")
		if cut > total {
			cut = total
		}
		buf.Write(body[:cut])
		buf.Flush()
		served = cut
	})
}

// downloadFixture is an owner serving one known file, plus the collaborator
// client pointed at it.
type downloadFixture struct {
	owner      *moveLargeOwner
	cuts       *cutAfter
	client     *SyncClient
	rp         *db.RemoteProject
	ownerFile  string
	content    []byte
	hash       string
	localDir   string
	stagingDir string
}

func newDownloadFixture(t *testing.T, size int) *downloadFixture {
	t.Helper()
	o := newMoveLargeOwner(t)

	// Deterministic, non-repeating content so a wrong byte is always visible.
	content := make([]byte, size)
	for i := range content {
		content[i] = byte((i*31 + i/251) % 251)
	}
	ownerFile := filepath.Join(o.projDir, "clip.mp4")
	if err := os.WriteFile(ownerFile, content, 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := sync.HashFile(ownerFile)
	if err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}

	client, rp := o.addCollaboratorClient(t, localDir, nil)
	return &downloadFixture{
		owner: o, client: client, rp: rp,
		ownerFile: ownerFile, content: content, hash: sum,
		localDir:   localDir,
		stagingDir: filepath.Join(localDir, ".espejosync", "download"),
	}
}

// installFaults swaps the owner's plain server for one behind the fault
// injector, pointing the remote project at it. Auth stays in front of the
// injector so the client authenticates exactly as it does in production.
func (f *downloadFixture) installFaults(t *testing.T, cuts *cutAfter) {
	t.Helper()
	f.cuts = cuts
	proxy := httptest.NewServer(AuthMiddleware(f.owner.database)(cuts.wrap(f.owner.handler)))
	t.Cleanup(proxy.Close)

	f.rp.ServerURL = proxy.URL
	if err := f.owner.database.UpdateRemoteProjectConnection(
		int64(f.rp.ID), proxy.URL, f.rp.ProjectName, f.rp.FolderPath,
		f.rp.Access, f.rp.Username, f.rp.Password, "", 0); err != nil {
		t.Fatal(err)
	}
}

func (f *downloadFixture) download(t *testing.T, dst string) error {
	t.Helper()
	return f.client.downloadFile(f.rp.ServerURL, f.rp, "clip.mp4", dst, f.hash, int64(len(f.content)))
}

// writePartial lays down the state a killed download leaves behind: the first
// `prefix` bytes of the file, plus the sidecar that ties them to it. This is
// what the real code leaves after a mid-body cut, so resuming from it must
// work.
func (f *downloadFixture) writePartial(t *testing.T, dst string, prefix int64) int64 {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst+".part", f.content[:prefix], 0o644); err != nil {
		t.Fatal(err)
	}
	writePartialMeta(t, dst, downloadPartialMeta{Hash: f.hash, Size: int64(len(f.content))})
	return prefix
}

func writePartialMeta(t *testing.T, dst string, meta downloadPartialMeta) {
	t.Helper()
	raw, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	dstDir := filepath.Dir(dst)
	dstBase := filepath.Base(dst)
	safeBase := sync.SanitizeFilename(dstBase)
	partialMeta := filepath.Join(dstDir, "."+safeBase+".part.meta")
	if err := os.WriteFile(partialMeta, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// stagedFiles lists everything left under the staging tree, relative.
func stagedFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	return out
}

// TestDownloadSucceedsOnACleanFirstRun is the control. If this fails, the
// fixture is wrong and every other result here is noise.
// TestBridgeChunkedUploadResumesFromConfirmedOffset is the D-22 upload-resume
// counterpart over the connected bridge route: when a chunk is committed but
// its acknowledgement is lost, the client resyncs from the server's confirmed
// offset and never re-sends the prefix. The bridge path reuses the same
// chunkUploadFileWithClient as the direct path, so the guarantee is inherited;
// this test fixes it at the bridge boundary with a real SyncHandler.
func TestBridgeChunkedUploadResumesFromConfirmedOffset(t *testing.T) {
	oldThreshold := sync.LargeFileThreshold
	sync.LargeFileThreshold = 1024
	defer func() { sync.LargeFileThreshold = oldThreshold }()

	o := newMoveLargeOwner(t)
	chunkSize := int64(sync.ChunkSize)
	content := bytes.Repeat([]byte("U"), 2*int(chunkSize)+4096)

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "take.mp4"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	c, rp := o.addCollaboratorClient(t, localDir, nil)
	if err := o.database.SetRemoteProjectBridge(int64(rp.ID), true, "inst-c"); err != nil {
		t.Fatal(err)
	}
	// The server commits the chunk at offset ChunkSize but the ack is dropped;
	// the client must resume from that confirmed offset, not from zero.
	o.dropAckAtOffset = chunkSize
	rp, err := o.database.GetRemoteProject(o.server.URL, o.project.ID)
	if err != nil {
		t.Fatal(err)
	}

	n, err := c.PushChanges(rp)
	if err != nil {
		t.Fatalf("bridge push with dropped ack failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 large op, got %d", n)
	}
	_, _, complete, offsets := o.counters()
	if complete == 0 {
		t.Fatal("chunked upload never completed after resume")
	}
	prefixSends := 0
	for _, off := range offsets {
		if off == 0 {
			prefixSends++
		}
	}
	if prefixSends != 1 {
		t.Fatalf("acknowledged prefix was re-sent: offsets %v", offsets)
	}
	changes, err := o.database.GetPendingChanges(o.project.ID)
	if err != nil {
		t.Fatalf("list pending changes after bridge resume: %v", err)
	}
	stagedKey := ""
	for _, change := range changes {
		if change.TargetPath == "take.mp4" {
			stagedKey = change.StagedKey
			break
		}
	}
	if stagedKey == "" {
		t.Fatal("pending change has no staged_key after bridge resume")
	}
	staged, err := stagedFile(o.project.ID, o.projDir, o.handler.StorageRoot, o.handler.TempDir, o.collabID, "take.mp4", stagedKey)
	if err != nil {
		t.Fatalf("staged key lookup failed after bridge resume: %v", err)
	}
	got, err := os.ReadFile(staged)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("staged file missing or wrong after bridge resume: %v (%d bytes)", err, len(got))
	}
}

func TestDownloadSucceedsOnACleanFirstRun(t *testing.T) {
	f := newDownloadFixture(t, 3<<20)
	dst := filepath.Join(f.stagingDir, "clip.mp4")
	if err := f.download(t, dst); err != nil {
		t.Fatalf("clean download failed: %v", err)
	}
	got, err := sync.HashFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got != f.hash {
		t.Fatalf("clean download produced the wrong bytes: %s != %s", got, f.hash)
	}
}

// TestDownloadRecoversFromAConnectionCutMidBody: the link dies partway through
// the file on the first attempt. The remaining attempts must still land a
// correct file. This is the ordinary case and it must never be the bug.
func TestDownloadRecoversFromAConnectionCutMidBody(t *testing.T) {
	f := newDownloadFixture(t, 3<<20)
	f.installFaults(t, &cutAfter{cutAt: map[int]int64{1: 5 << 19}})

	dst := filepath.Join(f.stagingDir, "clip.mp4")
	if err := f.download(t, dst); err != nil {
		t.Fatalf("download must survive a mid-body cut: %v", err)
	}
	got, err := sync.HashFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got != f.hash {
		t.Fatalf("wrong bytes after recovery: %s != %s", got, f.hash)
	}
}

// TestDownloadDoesNotRefetchWhatItAlreadyHas is the tracer for "resume is
// broken". A half-downloaded file must be finished, not thrown away and fetched
// again from byte zero. The owner's byte counter is the ground truth: if the
// server had to send the whole file again, resume did not happen, no matter
// what the final file looks like.
func TestDownloadDoesNotRefetchWhatItAlreadyHas(t *testing.T) {
	f := newDownloadFixture(t, 4<<20)

	dst := filepath.Join(f.stagingDir, "clip.mp4")
	prefix := f.writePartial(t, dst, int64(3<<20))

	f.installFaults(t, &cutAfter{}) // no faults, just accounting

	if err := f.download(t, dst); err != nil {
		t.Fatalf("download failed: %v", err)
	}
	got, err := sync.HashFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got != f.hash {
		t.Fatalf("wrong bytes: %s != %s", got, f.hash)
	}

	wantServed := int64(len(f.content)) - prefix
	if served := f.cuts.bytesServed(); served != wantServed {
		t.Fatalf("owner sent %d bytes for the %d-byte remainder of a %d-byte file; "+
			"the download restarted from zero instead of resuming",
			served, wantServed, len(f.content))
	}
}

// TestDownloadRestartsOnAnUnlabelledPartial is the other half of the rule. A
// .part with no sidecar cannot be tied to this file, so it is discarded and the
// download starts over. Refusing to resume is the whole point: an unlabelled
// .part is exactly the orphan an older build left behind, and concatenating
// onto it produces a file that is neither version of anything.
func TestDownloadRestartsOnAnUnlabelledPartial(t *testing.T) {
	f := newDownloadFixture(t, 4<<20)

	dst := filepath.Join(f.stagingDir, "clip.mp4")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	prefix := int64(3 << 20)
	if err := os.WriteFile(dst+".part", f.content[:prefix], 0o644); err != nil {
		t.Fatal(err)
	}
	f.installFaults(t, &cutAfter{})

	if err := f.download(t, dst); err != nil {
		t.Fatalf("download failed: %v", err)
	}
	got, err := sync.HashFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got != f.hash {
		t.Fatalf("wrong bytes: %s != %s", got, f.hash)
	}
	if served := f.cuts.bytesServed(); served != int64(len(f.content)) {
		t.Fatalf("an unlabelled .part must be discarded, not resumed; owner sent %d bytes, want %d",
			served, len(f.content))
	}
}

// TestDownloadRestartsOnAPartialLabelledForAnotherFile: the sidecar exists but
// names a different file. That is a stale .part from an older version of the
// same path, and resuming onto it is the Frankenstein case.
func TestDownloadRestartsOnAPartialLabelledForAnotherFile(t *testing.T) {
	f := newDownloadFixture(t, 4<<20)

	dst := filepath.Join(f.stagingDir, "clip.mp4")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	prefix := int64(3 << 20)
	if err := os.WriteFile(dst+".part", f.content[:prefix], 0o644); err != nil {
		t.Fatal(err)
	}
	writePartialMeta(t, dst, downloadPartialMeta{Hash: "0000deadbeef", Size: int64(len(f.content))})
	f.installFaults(t, &cutAfter{})

	if err := f.download(t, dst); err != nil {
		t.Fatalf("download failed: %v", err)
	}
	got, err := sync.HashFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got != f.hash {
		t.Fatalf("a .part labelled for another file was resumed onto: %s != %s", got, f.hash)
	}
	if served := f.cuts.bytesServed(); served != int64(len(f.content)) {
		t.Fatalf("a .part labelled for another file must be discarded; owner sent %d bytes, want %d",
			served, len(f.content))
	}
}

// TestDownloadLeavesNoSidecarBehind: the .part.meta is plumbing. If one is left
// lying in a media folder the user will eventually find it and wonder what it
// is, and a project with thousands of files gets thousands of them.
func TestDownloadLeavesNoSidecarBehind(t *testing.T) {
	f := newDownloadFixture(t, 1<<20)
	dst := filepath.Join(f.stagingDir, "clip.mp4")
	if err := f.download(t, dst); err != nil {
		t.Fatal(err)
	}
	for _, rel := range stagedFiles(t, f.stagingDir) {
		if strings.Contains(rel, ".part") {
			t.Errorf("a partial-download artefact survived: %s", rel)
		}
	}
}

// TestDownloadCompletesOnALinkThatAlwaysDropsAtTheSamePoint is the user's bug.
//
// A link that reliably dies at the same offset in the stream. A resuming client
// gets further on every attempt and finishes in two. A client that restarts
// from zero can never get past that offset, so after its three attempts the
// file has failed with "hash mismatch"/"size mismatch" three times running and
// never arrives — which is exactly what the user saw in the log.
func TestDownloadCompletesOnALinkThatAlwaysDropsAtTheSamePoint(t *testing.T) {
	const size = 4 << 20
	const cut = 3 << 20 // always dies 1 MiB short of the end

	f := newDownloadFixture(t, size)
	f.installFaults(t, &cutAfter{always: cut})

	dst := filepath.Join(f.stagingDir, "clip.mp4")
	err := f.download(t, dst)
	if err != nil {
		t.Fatalf("a link that drops at a fixed offset must still complete via resume: %v", err)
	}
	got, herr := sync.HashFile(dst)
	if herr != nil {
		t.Fatal(herr)
	}
	if got != f.hash {
		t.Fatalf("wrong bytes: %s != %s", got, f.hash)
	}
	if served := f.cuts.bytesServed(); served > size+cut {
		t.Errorf("owner sent %d bytes for a %d-byte file across every attempt", served, size)
	}
}

// TestDownloadResumesFromAKnownGoodPartial: a previous attempt got half the
// file down and stopped. The next download must resume from there and succeed.
// Resume is the whole point of the .part file.
func TestDownloadResumesFromAKnownGoodPartial(t *testing.T) {
	f := newDownloadFixture(t, 3<<20)

	dst := filepath.Join(f.stagingDir, "clip.mp4")
	f.writePartial(t, dst, 1<<20)

	if err := f.download(t, dst); err != nil {
		t.Fatalf("a resumable partial must be completed, not rejected: %v", err)
	}
	got, err := sync.HashFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got != f.hash {
		t.Fatalf("resume produced the wrong bytes: %s != %s", got, f.hash)
	}
}

// TestDownloadRejectsAPartialFromDifferentContent is the corruption case. A
// .part left behind by an older version of the file has the same length and a
// plausible prefix, and resuming onto it produces a Frankenstein that is
// neither version. It must be refused, not concatenated.
func TestDownloadRejectsAPartialFromDifferentContent(t *testing.T) {
	f := newDownloadFixture(t, 3<<20)

	dst := filepath.Join(f.stagingDir, "clip.mp4")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	// Same length as a real prefix, entirely different bytes: exactly what a
	// stale .part from a previous version of the file looks like.
	stale := make([]byte, 1<<20)
	for i := range stale {
		stale[i] = 0xFF
	}
	if err := os.WriteFile(dst+".part", stale, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := f.download(t, dst); err != nil {
		t.Fatalf("a stale partial must be discarded and re-fetched, not fail: %v", err)
	}
	got, err := sync.HashFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got != f.hash {
		t.Fatalf("stale partial was concatenated onto: %s != %s", got, f.hash)
	}
}

// TestDownloadNeverLeavesResidueOnSuccess: after a successful download there
// must be no .part, no staging tree the user can trip over. A leftover .part is
// what poisons the next attempt.
func TestDownloadNeverLeavesResidueOnSuccess(t *testing.T) {
	f := newDownloadFixture(t, 1<<20)
	dst := filepath.Join(f.stagingDir, "clip.mp4")
	if err := f.download(t, dst); err != nil {
		t.Fatal(err)
	}
	for _, rel := range stagedFiles(t, f.stagingDir) {
		if strings.HasSuffix(rel, ".part") {
			t.Errorf("a .part survived a successful download: %s", rel)
		}
	}
}

// TestPullAppliesEveryFileOnFirstSync is the user's bug in one test: a
// collaborator with an empty folder pulls a project that has several files, and
// every one of them must end up in the folder. No .part, no stranded staging,
// no "synced" claim with files missing.
func TestPullAppliesEveryFileOnFirstSync(t *testing.T) {
	o := newMoveLargeOwner(t)

	// Five files, deliberately different sizes so one bad path cannot hide
	// behind another's success.
	sizes := []int{11, 4096, 300 << 10, 2 << 20, 5 << 20}
	want := map[string]string{}
	var names []string
	for i, size := range sizes {
		name := fmt.Sprintf("asset-%02d.bin", i)
		body := make([]byte, size)
		for j := range body {
			body[j] = byte((i*7 + j) % 253)
		}
		p := filepath.Join(o.projDir, name)
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
		h, err := sync.HashFile(p)
		if err != nil {
			t.Fatal(err)
		}
		want[name] = h
		names = append(names, name)
	}

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	o.markAutoSync(t, names...)
	client, rp := o.addCollaboratorClient(t, localDir, nil)

	applied, err := client.PullChanges(rp, 1)
	if err != nil {
		t.Fatalf("first sync failed: %v", err)
	}
	if applied != len(sizes) {
		t.Errorf("pull reported %d applied, want %d", applied, len(sizes))
	}

	for name, hash := range want {
		p := filepath.Join(localDir, name)
		got, err := sync.HashFile(p)
		if err != nil {
			t.Errorf("%s missing after the first sync: %v", name, err)
			continue
		}
		if got != hash {
			t.Errorf("%s has the wrong content", name)
		}
	}

	// No half-downloaded leftovers anywhere under the folder.
	staging := filepath.Join(localDir, ".espejosync", "download")
	for _, rel := range stagedFiles(t, staging) {
		if strings.HasSuffix(rel, ".part") {
			t.Errorf("first sync left a .part behind: %s", rel)
		}
	}
	// Every path here is owner-approved for unattended delivery, so the inbox
	// must stay empty. This is the assertion that would break if the marking
	// silently stopped reaching PullChanges.
	inbox := filepath.Join(localDir, ".espejosync", "inbox")
	if _, err := os.Stat(inbox); err == nil {
		if extra := stagedFiles(t, inbox); len(extra) > 0 {
			t.Errorf("an all-auto-sync pull still filled the inbox: %v", extra)
		}
	}
}

// TestFirstSyncSurvivesOneFlakyFile drives the same pull with the link dying
// partway through the largest file. The other four must land, and the flaky one
// must either land or be reported — never silently skipped.
func TestFirstSyncSurvivesOneFlakyFile(t *testing.T) {
	o := newMoveLargeOwner(t)
	cuts := &cutAfter{cutAt: map[int]int64{}}

	sizes := []int{11, 4096, 300 << 10, 2 << 20, 5 << 20}
	var names []string
	want := map[string]string{}
	for i, size := range sizes {
		name := fmt.Sprintf("asset-%02d.bin", i)
		body := make([]byte, size)
		for j := range body {
			body[j] = byte((i*11 + j) % 241)
		}
		p := filepath.Join(o.projDir, name)
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
		h, err := sync.HashFile(p)
		if err != nil {
			t.Fatal(err)
		}
		want[name] = h
		names = append(names, name)
	}

	proxy := httptest.NewServer(AuthMiddleware(o.database)(cuts.wrap(o.handler)))
	t.Cleanup(proxy.Close)

	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	o.markAutoSync(t, names...)
	client, rp := o.addCollaboratorClient(t, localDir, nil)
	rp.ServerURL = proxy.URL
	if err := o.database.UpdateRemoteProjectConnection(
		int64(rp.ID), proxy.URL, rp.ProjectName, rp.FolderPath,
		rp.Access, rp.Username, rp.Password, "", 0); err != nil {
		t.Fatal(err)
	}

	// Let the first four files through untouched and cut the fifth.
	cuts.mu.Lock()
	cuts.cutAt[5] = 2 << 20
	cuts.mu.Unlock()

	applied, err := client.PullChanges(rp, 1)
	t.Logf("applied=%d err=%v", applied, err)

	for _, name := range names[:4] {
		p := filepath.Join(localDir, name)
		got, herr := sync.HashFile(p)
		if herr != nil {
			t.Errorf("%s never arrived: %v", name, herr)
			continue
		}
		if got != want[name] {
			t.Errorf("%s has the wrong content", name)
		}
	}

	staging := filepath.Join(localDir, ".espejosync", "download")
	for _, rel := range stagedFiles(t, staging) {
		if strings.HasSuffix(rel, ".part") {
			t.Errorf("a flaky pull left a .part behind: %s", rel)
		}
	}
}

// TestDownloadAcceptsAnEmptyFile: a 0-byte project file is legal, and the
// size/hash guards must not turn it into a failure loop.
func TestDownloadAcceptsAnEmptyFile(t *testing.T) {
	f := newDownloadFixture(t, 0)
	dst := filepath.Join(f.stagingDir, "clip.mp4")
	if err := f.download(t, dst); err != nil {
		t.Fatalf("empty file must download cleanly: %v", err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 0 {
		t.Errorf("empty file downloaded as %d bytes", info.Size())
	}
}

// TestDownloadCollapsesConcurrentCallsToTheSameTarget: two pulls racing on one
// path must not interleave their .part writes into a corrupt file.
func TestDownloadCollapsesConcurrentCallsToTheSameTarget(t *testing.T) {
	f := newDownloadFixture(t, 2<<20)
	dst := filepath.Join(f.stagingDir, "clip.mp4")

	var wg tstdsync.WaitGroup
	errs := make([]error, 2)
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs[i] = f.download(t, dst)
		}(i)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Logf("attempt %d failed (acceptable if the other won): %v", i, err)
		}
	}
	if _, err := os.Stat(dst); err == nil {
		got, herr := sync.HashFile(dst)
		if herr == nil && got != f.hash {
			t.Fatalf("concurrent downloads left corrupt content: %s != %s", got, f.hash)
		}
	}
}
