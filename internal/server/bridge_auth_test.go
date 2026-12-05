package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Coverage for 22.11-03/F-05: a mirror whose stored credentials the owner
// rejects (401) must back off quietly and surface an auth-needs-attention
// state — never ERROR-spam every BridgePullLoop tick — and a re-invite with
// fresh credentials must heal the row without manual DB edits.
//
// The bad-credentials shape reuses bridgePullMockOwner (bridge_test.go),
// which 401s anything but bridgeuser/secret: registering the remote row with
// a wrong password reproduces the field residual from BRIDGE-PULL-401-NOTE.md
// (`manifest fetch 401: {"error":"invalid credentials"}` every minute).

// logCapture is a slog.Handler that records every record for level asserts.
// The bridge loops are single-goroutine in these tests; the mutex is only
// belt-and-braces for the httptest server goroutines sharing the default.
type logCapture struct {
	mu      sync.Mutex
	records []slog.Record
}

func (l *logCapture) Enabled(_ context.Context, _ slog.Level) bool { return true }

func (l *logCapture) Handle(_ context.Context, r slog.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, r)
	return nil
}

func (l *logCapture) WithAttrs(_ []slog.Attr) slog.Handler { return l }
func (l *logCapture) WithGroup(_ string) slog.Handler      { return l }

// atOrAbove counts captured records at level or worse (Error counts Warn too
// when asked for Warn — callers ask for exactly one side each).
func (l *logCapture) atOrAbove(level slog.Level) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, r := range l.records {
		if r.Level >= level {
			n++
		}
	}
	return n
}

func (l *logCapture) atLevel(level slog.Level) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, r := range l.records {
		if r.Level == level {
			n++
		}
	}
	return n
}

func (l *logCapture) total() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.records)
}

// installLogCapture swaps the process-default slog handler for a recorder and
// restores it on test cleanup.
func installLogCapture(t *testing.T) *logCapture {
	t.Helper()
	prev := slog.Default()
	cap := &logCapture{}
	slog.SetDefault(slog.New(cap))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return cap
}

// seedBadCredsMirror registers a remote row pointing at the mock owner with a
// wrong password, so every manifest fetch 401s. Returns the db, the client
// driving the pull loop, and the remote row id (the F-04 row scope the 401
// state keys to).
func seedBadCredsMirror(t *testing.T, ts *httptest.Server) (*SyncClient, int64) {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	if err := d.AddRemoteProject(ts.URL, "owner-proj", 42, "/", "rw", "bridgeuser", "WRONG", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(ts.URL, 42)
	if err != nil {
		t.Fatal(err)
	}
	return &SyncClient{Database: d}, int64(rp.ID)
}

// TestBridgePullAuthBadCredentialsSurfaceAndQuiet is the F-05 tracer: one 401
// tick advances the row backoff, surfaces BridgeNeedsAuth, writes no bridge
// state, warns exactly once with zero ERRORs, and the following backed-off
// tick logs nothing at all.
func TestBridgePullAuthBadCredentialsSurfaceAndQuiet(t *testing.T) {
	ts, _ := bridgePullMockOwner(t)
	client, rowID := seedBadCredsMirror(t, ts)

	// Unit-level pin: the fetch error carries the 401 sentinel. Sentinel
	// aside, the message must never contain credential material.
	rp, err := client.Database.GetRemoteProjectByID(rowID)
	if err != nil {
		t.Fatal(err)
	}
	_, _, ferr := client.fetchOwnerManifest(rp)
	if !errors.Is(ferr, ErrBridgeUnauthorized) {
		t.Fatalf("fetch error should wrap ErrBridgeUnauthorized, got %v", ferr)
	}
	if strings.Contains(ferr.Error(), "WRONG") {
		t.Fatalf("fetch error leaks credential material: %v", ferr)
	}

	logs := installLogCapture(t)

	client.pullBridgeManifests()

	if !client.BridgeNeedsAuth(rowID) {
		t.Fatal("bad-creds row must surface auth-needs-attention state")
	}
	if !client.shouldBridgeBackoff(rowID) {
		t.Fatal("bad-creds row must back off after the 401")
	}
	if delay := client.bridgePullBackoff[rowID].delay; delay != time.Minute {
		t.Fatalf("first 401 should back off 1m, got %v", delay)
	}
	// A failed pull must not plant bridge state: there is nothing fresh to
	// serve, and the UI keeps showing Sin señal (presence never stamps).
	if _, err := client.Database.GetBridgeStateByRemote(rowID); err == nil {
		t.Fatal("failed pull must not write bridge state")
	}
	if n := logs.atOrAbove(slog.LevelError); n != 0 {
		t.Fatalf("401 path must not log ERROR, got %d error-or-worse records", n)
	}
	if n := logs.atLevel(slog.LevelWarn); n != 1 {
		t.Fatalf("401 transition should warn exactly once, got %d warns", n)
	}
	for _, r := range logs.records {
		if strings.Contains(r.Message, "WRONG") {
			t.Fatalf("log leaks credential material: %q", r.Message)
		}
	}

	// The next tick lands inside the backoff window: skipped silently, no new
	// records at all — this is the absence of per-minute spam.
	before := logs.total()
	client.pullBridgeManifests()
	if got := logs.total(); got != before {
		t.Fatalf("backed-off tick must stay quiet, records %d -> %d", before, got)
	}
	if !client.BridgeNeedsAuth(rowID) {
		t.Fatal("auth state must stand while the row keeps failing")
	}
}

// TestBridgePullAuthNon401StillErrors pins the non-fast path: a 500 keeps the
// generic ERROR behavior and never raises the auth flag.
func TestBridgePullAuthNon401StillErrors(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(ts.Close)

	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	if err := d.AddRemoteProject(ts.URL, "owner-down", 7, "/", "rw", "bridgeuser", "secret", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(ts.URL, 7)
	if err != nil {
		t.Fatal(err)
	}
	rowID := int64(rp.ID)

	logs := installLogCapture(t)
	client := &SyncClient{Database: d}
	client.pullBridgeManifests()

	if client.BridgeNeedsAuth(rowID) {
		t.Fatal("non-401 failure must not raise the auth flag")
	}
	if !client.shouldBridgeBackoff(rowID) {
		t.Fatal("non-401 failure must still advance the backoff")
	}
	if n := logs.atOrAbove(slog.LevelError); n != 1 {
		t.Fatalf("non-401 failure should log exactly one ERROR, got %d", n)
	}
}

// TestBridgePullAuthReregisterHeals proves the re-invite story end to end: the
// row 401s and flags, fresh credentials land through the
// UpdateRemoteProjectConnection funnel (what both accept paths call), the
// mirror is re-registered, and the row heals immediately — flag and backoff
// cleared — with the next tick succeeding and writing state.
func TestBridgePullAuthReregisterHeals(t *testing.T) {
	ts, manifest := bridgePullMockOwner(t)
	client, rowID := seedBadCredsMirror(t, ts)
	d := client.Database

	client.pullBridgeManifests()
	if !client.BridgeNeedsAuth(rowID) {
		t.Fatal("precondition: bad-creds row must flag before the heal")
	}

	// The re-invite stores fresh credentials on the existing row (the same
	// call handleAcceptShare and the POST reconnect path make).
	if err := d.UpdateRemoteProjectConnection(rowID, ts.URL, "owner-proj", "/", "rw", "bridgeuser", "secret", "", 0); err != nil {
		t.Fatal(err)
	}

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	local, err := d.CreateProject("espejo", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.RegisterBridgeMirror(rowID, local.ID); err != nil {
		t.Fatalf("re-register: %v", err)
	}

	// Healed without waiting out the backoff: no flag, no delay.
	if client.BridgeNeedsAuth(rowID) {
		t.Fatal("re-register with fresh credentials must clear the auth flag")
	}
	if client.shouldBridgeBackoff(rowID) {
		t.Fatal("re-register with fresh credentials must clear the backoff")
	}

	// The next tick authenticates and converges like any healthy row.
	client.pullBridgeManifests()
	if client.BridgeNeedsAuth(rowID) {
		t.Fatal("successful pull must not raise the auth flag")
	}
	state, err := d.GetBridgeStateByRemote(rowID)
	if err != nil {
		t.Fatalf("expected bridge state after the healed pull: %v", err)
	}
	if state.LastOwnerManifest != *manifest {
		t.Fatalf("owner manifest not updated after heal: got %s, want %s", state.LastOwnerManifest, *manifest)
	}
}


