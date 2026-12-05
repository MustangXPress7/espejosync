package server

import (
	"bytes"
	"database/sql"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"espejosync/internal/db"
)

// TestUnifiedQueueEndToEndAck is the production tracer slice: one change,
// one recipient, one ack. The worker transports via drainToRecipient, keeps the
// row as `delivered`, and only the recipient's confirmation removes it.
func TestUnifiedQueueEndToEndAck(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	originDID := "did:ed25519:origin"
	destDID := "did:ed25519:recipient"
	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	id, err := d.EnqueueChange(1, originDID, destDID, "hub", "change_delta", `{"project_id":1,"changes":[]}`, expiresAt)
	if err != nil {
		t.Fatal(err)
	}

	// The deliverer routes strictly to the enqueued dest_did and uses the real
	// transport function; an empty changes array short-circuits the network.
	w := NewInboxWorker(d, func(e db.InboxEntry) bool {
		if e.DestDID != destDID || e.ProjectID != 1 {
			return false
		}
		return drainToRecipient(d, nil, e)
	})
	w.interval = 20 * time.Millisecond
	w.Start()
	defer w.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var state string
		if err := d.QueryRow(`SELECT state FROM parking WHERE id = ?`, id).Scan(&state); err == nil && state == "delivered" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	var state string
	var count int
	if err := d.QueryRow(`SELECT state FROM parking WHERE id = ?`, id).Scan(&state); err != nil {
		t.Fatalf("delivered row disappeared: %v", err)
	}
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if state != "delivered" || count != 1 {
		t.Fatalf("after delivery state/count = %q/%d, want delivered/1", state, count)
	}

	// The row stays in transit with no ack until the recipient confirms.
	var ack sql.NullString
	if err := d.QueryRow(`SELECT ack_at FROM parking WHERE id = ?`, id).Scan(&ack); err != nil {
		t.Fatal(err)
	}
	if ack.Valid {
		t.Fatalf("ack_at set before recipient confirmation: %q", ack.String)
	}

	// Recipient pull/sync succeeded: ack is stamped and the row is removed.
	ackAt, err := d.AcknowledgeParkingRow(id, "pending_inbox")
	if err != nil {
		t.Fatalf("recipient ack: %v", err)
	}
	if ackAt == "" {
		t.Fatal("recipient ack returned an empty ack_at")
	}
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("row survived recipient ack: %d", count)
	}
}

func TestInboxWorkerProcessesQueuedEntry(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// Enqueue an entry that is immediately due and NOT expired (future expires_at).
	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	id, err := d.EnqueueInbox(1, "did:ed25519:x", "change_delta", `{"x":1}`, expiresAt)
	if err != nil {
		t.Fatal(err)
	}

	// Deliverer always succeeds -> entry is deleted on delivery.
	w := NewInboxWorker(d, func(e db.InboxEntry) bool { return true })
	w.interval = 50 * time.Millisecond
	w.Start()
	defer w.Stop()

	// Wait for the worker to tick (it ticks once immediately on Start).
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		es, _ := d.GetQueuedInbox(10)
		if len(es) == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	es, _ := d.GetQueuedInbox(10)
	if len(es) != 0 {
		t.Fatalf("expected entry %d to be delivered and deleted, still queued: %d", id, len(es))
	}
}

func TestInboxWorkerBackoffApplied(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// Enqueue an entry that is immediately due and NOT expired.
	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	id, err := d.EnqueueInbox(1, "did:ed25519:x", "change_delta", `{"x":1}`, expiresAt)
	if err != nil {
		t.Fatal(err)
	}

	// Deliverer always fails -> entry should be re-scheduled with backoff.
	w := NewInboxWorker(d, func(e db.InboxEntry) bool { return false })
	w.interval = 50 * time.Millisecond
	w.Start()
	defer w.Stop()

	// Wait for the worker to tick and re-schedule.
	time.Sleep(300 * time.Millisecond)

	// Verify attempts incremented and next_retry_at moved into the future.
	row := d.QueryRow(`SELECT attempts, next_retry_at FROM parking WHERE id = ?`, id)
	var attempts int
	var nextRetry string
	if err := row.Scan(&attempts, &nextRetry); err != nil {
		t.Fatalf("scan parking row: %v", err)
	}
	if attempts != 1 {
		t.Fatalf("expected attempts=1 after backoff, got %d", attempts)
	}
	nt, err := time.Parse(time.RFC3339, nextRetry)
	if err != nil {
		t.Fatalf("parse next_retry_at: %v", err)
	}
	if !nt.After(time.Now().UTC()) {
		t.Fatalf("expected next_retry_at in the future, got %s", nextRetry)
	}
}

func TestInboxWorkerExpiryMarksExpired(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// Enqueue an entry that is already expired (past expires_at).
	expiresAt := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	id, err := d.EnqueueInbox(1, "did:ed25519:x", "change_delta", `{"x":1}`, expiresAt)
	if err != nil {
		t.Fatal(err)
	}

	w := NewInboxWorker(d, func(e db.InboxEntry) bool { return true })
	w.interval = 50 * time.Millisecond
	w.Start()
	defer w.Stop()

	// Wait for the worker to tick and expire the entry.
	time.Sleep(300 * time.Millisecond)

	// Verify the entry is marked expired, not delivered.
	row := d.QueryRow(`SELECT state FROM parking WHERE id = ?`, id)
	var state string
	if err := row.Scan(&state); err != nil {
		t.Fatalf("scan parking row: %v", err)
	}
	if state != "expired" {
		t.Fatalf("expected state=expired, got %q", state)
	}
}

// assertNoContentDecisionState fails if the hub wrote a content-decision state
// to the parking queue. The hub transports; only the authority arbitrates
// (INV-01/02, D-08).
func assertNoContentDecisionState(t *testing.T, d *db.Database, projectID int64) {
	t.Helper()
	rows, err := d.Query(`SELECT state FROM parking WHERE project_id = ?`, projectID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var state string
		if err := rows.Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state == "approved" || state == "applied" {
			t.Fatalf("hub wrote content-decision state %q before the authority decided", state)
		}
	}
}

// TestAuthorityMediatedFlow closes A -> hub -> authority -> hub -> B over the
// real InboxWorker and real parking queue (D-05). The hub parks A's change,
// transports it only after the authority decides, and never emits an approval.
func TestAuthorityMediatedFlow(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	const projectID = int64(1)
	originA := "did:ed25519:A"
	authority := "did:ed25519:autoridad"
	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	payload := fmt.Sprintf(`{"project_id":%d,"member_did":%q,"changes":[]}`, projectID, authority)

	// Hop 1 — A -> hub. The hub parks the change addressed to the authority.
	id, err := d.EnqueueChange(projectID, originA, authority, "hub", "change_delta", payload, expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	stateOf := func() string {
		t.Helper()
		var s string
		if err := d.QueryRow(`SELECT state FROM parking WHERE id = ?`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := stateOf(); got != "parked" {
		t.Fatalf("hop 1 (A -> hub): state = %q, want parked", got)
	}

	// Hop 2 — hub -> authority. While the authority is offline the worker must
	// keep the row parked and must never write an approval.
	var mu sync.Mutex
	authorityDecided := false
	w := NewInboxWorker(d, func(e db.InboxEntry) bool {
		mu.Lock()
		defer mu.Unlock()
		if e.DestDID != authority {
			return false
		}
		return authorityDecided
	})
	w.interval = 20 * time.Millisecond
	w.Start()
	defer w.Stop()
	time.Sleep(120 * time.Millisecond)

	if got := stateOf(); got != "parked" {
		t.Fatalf("hop 2 (authority offline): state = %q, want parked", got)
	}
	var ack sql.NullString
	if err := d.QueryRow(`SELECT ack_at FROM parking WHERE id = ?`, id).Scan(&ack); err != nil {
		t.Fatal(err)
	}
	if ack.Valid {
		t.Fatal("hub stamped an ack before the authority decided")
	}
	assertNoContentDecisionState(t, d, projectID)

	// Hop 3 — authority decides; hub -> B hands off, then B confirms. Only the
	// recipient's ack removes the row (D-07).
	mu.Lock()
	authorityDecided = true
	mu.Unlock()
	if _, err := d.Exec(`UPDATE parking SET next_retry_at = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339), id); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if stateOf() == "delivered" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := stateOf(); got != "delivered" {
		t.Fatalf("hop 3 (hub -> B): state = %q, want delivered", got)
	}
	if _, err := d.AcknowledgeParkingRow(id, "pending_inbox"); err != nil {
		t.Fatalf("recipient ack: %v", err)
	}
	var count int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("row survived recipient ack: %d", count)
	}
}

// functionBody returns the source of the named function up to the next top-level
// func declaration, so tests can inspect code writes without counting comments.
func functionBody(src, signature string) string {
	start := strings.Index(src, signature)
	if start < 0 {
		return ""
	}
	rest := src[start:]
	if end := strings.Index(rest, "\nfunc "); end >= 0 {
		return rest[:end]
	}
	return rest
}

// TestHubNeverApproves proves drainToRecipient is pure transport: it writes no
// approval state, and the hub exposes no approval endpoint (T-23.15-04).
func TestHubNeverApproves(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	id, err := d.EnqueueChange(1, "did:ed25519:A", "did:ed25519:B", "hub", "change_delta",
		`{"project_id":1,"changes":[]}`, expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	var entry db.InboxEntry
	if err := d.QueryRow(`SELECT id, project_id, origin, dest_did, actor, kind, payload FROM parking WHERE id = ?`, id).Scan(
		&entry.ID, &entry.ProjectID, &entry.OriginDID, &entry.DestDID, &entry.Actor, &entry.Kind, &entry.Payload); err != nil {
		t.Fatal(err)
	}
	if !drainToRecipient(d, nil, entry) {
		t.Fatal("drainToRecipient should hand off an empty change set")
	}
	assertNoContentDecisionState(t, d, 1)

	// Source guard on the real transport function (not a comment count): no
	// approval-state write, and the change_delta dispatch calls only transport.
	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	body := functionBody(string(src), "func drainToRecipient")
	if body == "" {
		t.Fatal("drainToRecipient not found in server.go")
	}
	if strings.Contains(body, `"approved"`) || strings.Contains(body, `'approved'`) {
		t.Fatal("drainToRecipient contains an approval-state write")
	}
	// IN-01: locate the case clause in the parsed AST instead of slicing a
	// fixed 400-character window, which could silently false-green on a
	// reformat. Assert its body calls ONLY drainToRecipient — no approval path.
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "server.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		cc, ok := n.(*ast.CaseClause)
		if !ok {
			return true
		}
		for _, expr := range cc.List {
			lit, ok := expr.(*ast.BasicLit)
			if !ok || lit.Value != `"change_delta"` {
				continue
			}
			found = true
			calls := 0
			ast.Inspect(&ast.BlockStmt{List: cc.Body}, func(cn ast.Node) bool {
				call, ok := cn.(*ast.CallExpr)
				if !ok {
					return true
				}
				calls++
				if ident, ok := call.Fun.(*ast.Ident); !ok || ident.Name != "drainToRecipient" {
					t.Errorf("change_delta dispatch calls %s, want only drainToRecipient", fset.Position(call.Pos()))
				}
				return true
			})
			if calls != 1 {
				t.Errorf("change_delta dispatch has %d calls, want exactly 1", calls)
			}
		}
		return true
	})
	if !found {
		t.Fatal("change_delta case clause not found in server.go")
	}
}

// TestServerModeAutoApplyPostDecision pins Open Q6: the server-mode auto-apply
// branch is a post-decision mirror, not a hidden approval (INV-04). With no
// authority decision the row stays parked and the canonical tree is untouched.
func TestServerModeAutoApplyPostDecision(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "scene.prproj")
	if err := os.WriteFile(target, []byte("canonico\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}

	expiresAt := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	id, err := d.EnqueueChange(1, "did:ed25519:A", "did:ed25519:owner", "hub", "change_delta",
		`{"project_id":1,"changes":[{"type":"upload","path":"scene.prproj"}]}`, expiresAt)
	if err != nil {
		t.Fatal(err)
	}

	// No authority decision: the deliverer refuses, so the row stays parked and
	// the post-decision mirror never runs.
	w := NewInboxWorker(d, func(e db.InboxEntry) bool { return false })
	w.interval = 20 * time.Millisecond
	w.Start()
	defer w.Stop()
	time.Sleep(120 * time.Millisecond)

	var state string
	if err := d.QueryRow(`SELECT state FROM parking WHERE id = ?`, id).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "parked" {
		t.Fatalf("without an authority decision state = %q, want parked", state)
	}
	after, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, after) {
		t.Fatalf("canonical tree changed before the authority decision: %q -> %q", before, after)
	}
	assertNoContentDecisionState(t, d, 1)

	// The auto-apply branch itself is gated by IsServerMode in client_sync.go
	// and contains no approval write — it mirrors, it does not arbitrate.
	src, err := os.ReadFile("client_sync.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "if IsServerMode(c.Database)") {
		t.Fatal("client_sync.go no longer gates the mirror with IsServerMode")
	}
	body := functionBody(string(src), "func (c *SyncClient) PullChanges")
	if strings.Contains(body, `"approved"`) {
		t.Fatal("PullChanges writes an approval state; the hub must only mirror")
	}
}
