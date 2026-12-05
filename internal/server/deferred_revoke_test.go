package server

// Phase 23.18 plan 03: when the owner revokes a hosted copy while the
// collaborator sleeps, the custodian stops serving rows for that project and
// parks a hosted_copy_revoked notice in the same queue. The collaborator pulls
// it through the existing sync paths and sees it in the single pending panel.
// No new endpoint, modal or approval surface is introduced (INV-05/06/18).

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func TestRevokedProjectSkipsWorkerDelivery(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	const revokedProject int64 = 77101
	const activeProject int64 = 77102
	if err := d.AddRemoteProject("http://owner.example", "Revoked", revokedProject, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://owner.example", revokedProject)
	if err != nil || rp == nil {
		t.Fatalf("revoked remote project setup: %v", err)
	}
	if err := d.RevokeRemoteProject(int64(rp.ID)); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://owner.example", "Active", activeProject, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		in   db.InboxEntry
		want bool
	}{
		{"client change to revoked project is skipped", db.InboxEntry{Kind: "change_delta", ProjectID: revokedProject, DestDID: "did:ed25519:collab"}, true},
		{"invite to revoked project is skipped", db.InboxEntry{Kind: "project_invite", ProjectID: revokedProject, DestDID: "did:ed25519:collab"}, true},
		{"hub delete command still executes", db.InboxEntry{Kind: "delete_hosted_copy", ProjectID: revokedProject, DestDID: "hub", Actor: "owner"}, false},
		{"revoke notice itself stays parked", db.InboxEntry{Kind: "hosted_copy_revoked", ProjectID: revokedProject, DestDID: "did:ed25519:collab"}, false},
		{"active project is still served", db.InboxEntry{Kind: "change_delta", ProjectID: activeProject, DestDID: "did:ed25519:collab"}, false},
		{"global row has no project to revoke", db.InboxEntry{Kind: "contact_request", ProjectID: 0}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := skipRevokedProjectDelivery(d, tc.in); got != tc.want {
				t.Fatalf("skipRevokedProjectDelivery = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHostedDeleteParksRevokedNotice(t *testing.T) {
	srv, opID, _, dataRoot := capacityTestServer(t)
	project := mustHostedProject(t, srv.database, opID, dataRoot, "hosted-revoke")

	const collabDID = "did_ed25519_revoke_collab"
	if err := srv.database.AddRemoteProjectMember(project.ID, nil, collabDID, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	// The owner's own DID must never receive its own revoke notice.
	const ownerDID = "did:ed25519:owner"
	if err := srv.database.AddRemoteProjectMember(project.ID, nil, ownerDID, "owner", "approved"); err != nil {
		t.Fatal(err)
	}

	payload, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"owner_id":   opID,
		"owner_did":  ownerDID,
	})
	id, err := srv.database.EnqueueChange(project.ID, ownerDID, "hub", "owner", "delete_hosted_copy", string(payload), timeFuture())
	if err != nil {
		t.Fatal(err)
	}
	entry := db.InboxEntry{ID: id, ProjectID: project.ID, Kind: "delete_hosted_copy", Payload: string(payload), DestDID: "hub", Actor: "owner"}
	if !drainHostedDelete(srv.database, entry) {
		t.Fatal("hub executor refused a valid delete_hosted_copy command")
	}

	// The delete is still executed exactly once: the hosted remote row is
	// purged and the queued command is consumed; no second delete runs.
	if rp, _ := srv.database.GetRemoteProjectByProjectID(project.ID); rp != nil {
		t.Fatal("hosted remote project row survived the delete")
	}
	var commands int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'delete_hosted_copy' AND project_id = ?`, project.ID).Scan(&commands); err != nil {
		t.Fatal(err)
	}
	if commands != 0 {
		t.Fatalf("delete_hosted_copy rows after execution = %d, want 0", commands)
	}

	// One additional notice, addressed to the collaborator DID only, with no
	// file path or absolute path in the payload (T-23.18-06).
	var notices []db.InboxEntry
	rows, err := srv.database.Query(`SELECT id, project_id, origin, kind, payload, dest_did, origin_did, actor FROM parking WHERE kind = 'hosted_copy_revoked'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var e db.InboxEntry
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.MemberDID, &e.Kind, &e.Payload, &e.DestDID, &e.OriginDID, &e.Actor); err != nil {
			t.Fatal(err)
		}
		notices = append(notices, e)
	}
	rows.Close()
	if len(notices) != 1 {
		t.Fatalf("hosted_copy_revoked notices = %d, want 1: %+v", len(notices), notices)
	}
	n := notices[0]
	if n.ProjectID != 0 {
		t.Errorf("notice project_id = %d, want 0 (DID-addressed global row)", n.ProjectID)
	}
	if n.MemberDID != collabDID {
		t.Errorf("notice recipient = %q, want %q", n.MemberDID, collabDID)
	}
	if !strings.Contains(n.Payload, `"reason":"hosted_copy_revoked"`) {
		t.Errorf("notice payload lacks the revoke reason: %s", n.Payload)
	}
	if strings.Contains(n.Payload, dataRoot) || strings.Contains(n.Payload, "clip.txt") {
		t.Errorf("notice payload leaked content or an absolute path: %s", n.Payload)
	}
}

func TestHostedCopyRevokedNoticeServedAndImported(t *testing.T) {
	custodian := newTestServerWithWiring(t)
	custMux := http.NewServeMux()
	if err := custodian.registerRoutes(custMux); err != nil {
		t.Fatal(err)
	}
	custCookie, err := custodian.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"project_id": 77103,
		"owner_did":  "did:ed25519:owner",
		"reason":     "hosted_copy_revoked",
	})
	expires := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
	if _, err := custodian.database.EnqueueInboxReceived(0, "did:ed25519:collab", "hosted_copy_revoked", string(payload), expires); err != nil {
		t.Fatal(err)
	}

	fetch := httptest.NewRequest(http.MethodGet, "/api/sync/inbox?all=1", nil)
	fetch.AddCookie(&http.Cookie{Name: gateCookieName, Value: custCookie})
	fetched := httptest.NewRecorder()
	custMux.ServeHTTP(fetched, fetch)
	if fetched.Code != http.StatusOK {
		t.Fatalf("custodian inbox fetch = %d, want 200: %s", fetched.Code, fetched.Body.String())
	}
	var entries []db.InboxEntry
	if err := json.NewDecoder(fetched.Body).Decode(&entries); err != nil {
		t.Fatalf("decode custodian inbox: %v", err)
	}
	served := false
	for _, e := range entries {
		if e.Kind == "hosted_copy_revoked" && strings.Contains(e.Payload, "hosted_copy_revoked") {
			served = true
		}
	}
	if !served {
		t.Fatalf("custodian did not serve the parked revoke notice: %+v", entries)
	}

	collab := newTestServerWithWiring(t)
	client := &SyncClient{Database: collab.database}
	if n := client.ImportDeferredInboxEntries(entries); n != 1 {
		t.Fatalf("ImportDeferredInboxEntries imported %d rows, want 1", n)
	}
	// Token-less payloads dedupe by payload hash, so a repeated pull cannot
	// resurrect the notice after the recipient acks it.
	if n := client.ImportDeferredInboxEntries(entries); n != 0 {
		t.Fatalf("repeat import added %d rows, want 0", n)
	}

	collMux := http.NewServeMux()
	if err := collab.registerRoutes(collMux); err != nil {
		t.Fatal(err)
	}
	collCookie, err := collab.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	panel := httptest.NewRequest(http.MethodGet, "/api/sync/inbox?all=1", nil)
	panel.AddCookie(&http.Cookie{Name: gateCookieName, Value: collCookie})
	panelRec := httptest.NewRecorder()
	collMux.ServeHTTP(panelRec, panel)
	if panelRec.Code != http.StatusOK {
		t.Fatalf("collaborator pending panel = %d, want 200: %s", panelRec.Code, panelRec.Body.String())
	}
	var local []db.InboxEntry
	if err := json.NewDecoder(panelRec.Body).Decode(&local); err != nil {
		t.Fatalf("decode collaborator inbox: %v", err)
	}
	found := 0
	for _, e := range local {
		if e.Kind == "hosted_copy_revoked" {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("collaborator pending panel served %d revoke notices, want 1: %+v", found, local)
	}
}

func TestHostedCopyRevokedNoticeServedInPull(t *testing.T) {
	// WR-05: exercise the production route table and syncAuth Basic Auth. A
	// direct handlePull rig with injected context values cannot catch a 401
	// or 404 regression, which is exactly the failure this test must expose.
	srv := newTestServerWithWiring(t)
	d := srv.database

	owner, err := d.CreateUser("revoke_owner_pull", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("revoke-pull", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Usernames must satisfy ^[a-zA-Z0-9_-]{1,32}$, so the DID keeps its
	// underscore form (the same convention as the plan 06 pull harness).
	const recipientDID = "did_ed25519_revoke_collab_pull"
	collab, err := d.CreateUser(recipientDID, "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	// The notice still carries only the three documented fields: no path,
	// no content and no credential (T-23.18-06).
	payload, _ := json.Marshal(map[string]interface{}{
		"project_id": proj.ID,
		"owner_did":  "did:ed25519:owner",
		"reason":     "hosted_copy_revoked",
	})
	expires := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
	if _, err := d.EnqueueInboxReceived(0, recipientDID, "hosted_copy_revoked", string(payload), expires); err != nil {
		t.Fatal(err)
	}
	// A notice for another DID must not leak into this collaborator's pull.
	other, _ := json.Marshal(map[string]interface{}{
		"project_id": proj.ID,
		"owner_did":  "did:ed25519:owner",
		"reason":     "hosted_copy_revoked",
	})
	if _, err := d.EnqueueInboxReceived(0, "did_ed25519_other_revoke", "hosted_copy_revoked", string(other), expires); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]interface{}{"project_id": proj.ID})
	req := httptest.NewRequest(http.MethodPost, "/api/sync/pull", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(recipientDID, "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull status = %d (body: %s)", rec.Code, rec.Body.String())
	}
	var out struct {
		DeferredInbox []db.InboxEntry `json:"deferred_inbox"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode pull: %v", err)
	}
	found := 0
	for _, e := range out.DeferredInbox {
		if e.Kind != "hosted_copy_revoked" {
			t.Errorf("unexpected deferred row in pull: %+v", e)
			continue
		}
		found++
		if !strings.EqualFold(e.MemberDID, recipientDID) && !strings.EqualFold(e.OriginDID, recipientDID) {
			t.Errorf("revoke notice recipient = %q/%q, want %q only", e.MemberDID, e.OriginDID, recipientDID)
		}
		if strings.Contains(e.Payload, "clip.txt") || strings.Contains(e.Payload, "C:\\") || strings.Contains(e.Payload, "/Users/") {
			t.Errorf("notice payload leaked a path: %s", e.Payload)
		}
		var fields map[string]interface{}
		if err := json.Unmarshal([]byte(e.Payload), &fields); err != nil {
			t.Fatalf("decode notice payload: %v", err)
		}
		if len(fields) != 3 {
			t.Errorf("notice payload has %d fields, want exactly 3: %s", len(fields), e.Payload)
		}
		for _, key := range []string{"project_id", "owner_did", "reason"} {
			if _, ok := fields[key]; !ok {
				t.Errorf("notice payload lacks %q: %s", key, e.Payload)
			}
		}
	}
	if found != 1 {
		t.Fatalf("pull served %d revoke notices, want 1 (DID-scoped only): %+v", found, out.DeferredInbox)
	}
}

// WR-03 (T-23.18-12): an unreadable revocation status is not proof of an
// active grant. A closed DB makes ListRemoteProjects fail; the worker must
// treat the row as a terminal skip instead of handing it to a possibly
// revoked recipient. The two hub-exempt kinds and projectless global rows
// keep their existing behaviour.
func TestRevokedProjectSkipsWorkerDeliveryOnReadError(t *testing.T) {
	d := newTestDB(t)
	d.Close() // force the revocation lookup to fail

	entry := db.InboxEntry{Kind: "change_delta", ProjectID: 77104, DestDID: "did:ed25519:collab"}
	if !skipRevokedProjectDelivery(d, entry) {
		t.Fatal("skipRevokedProjectDelivery = false on a revocation read error, want true (fail closed)")
	}
	for _, kind := range []string{"delete_hosted_copy", "hosted_copy_revoked"} {
		entry.Kind = kind
		if skipRevokedProjectDelivery(d, entry) {
			t.Fatalf("%s was skipped despite its revocation-guard exemption", kind)
		}
	}
	entry.Kind = "contact_request"
	entry.ProjectID = 0
	if skipRevokedProjectDelivery(d, entry) {
		t.Fatal("a projectless global row was skipped; there is no project to revoke")
	}
}

// WR-04 (T-23.18-13): a lost revoke notice must reschedule the worker, and
// the retry must not repeat the destructive delete. A SQL trigger fails the
// notice INSERT once; after it is dropped the second drain must finish the
// notification while leaving a recreated hosted file on disk untouched.
func TestDeferredRevokeNoticeFailureRetriesWithoutRepeatDelete(t *testing.T) {
	srv, opID, _, dataRoot := capacityTestServer(t)
	project := mustHostedProject(t, srv.database, opID, dataRoot, "hosted-revoke-retry")

	const collabDID = "did_ed25519_revoke_retry_collab"
	if err := srv.database.AddRemoteProjectMember(project.ID, nil, collabDID, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"project_id": project.ID,
		"owner_id":   opID,
		"owner_did":  "did:ed25519:owner",
	})
	entry := db.InboxEntry{
		ID:        991,
		ProjectID: project.ID,
		Kind:      "delete_hosted_copy",
		Payload:   string(payload),
		DestDID:   "hub",
		Actor:     "owner",
		MemberDID: collabDID,
	}

	if _, err := srv.database.Exec(`CREATE TRIGGER fail_revoke_notice BEFORE INSERT ON parking WHEN NEW.kind = 'hosted_copy_revoked' BEGIN SELECT RAISE(ABORT, 'forced notice failure'); END`); err != nil {
		t.Fatal(err)
	}
	if drainHostedDelete(srv.database, entry) {
		t.Fatal("drainHostedDelete returned true with a failed notice enqueue; the worker would lose the revoke signal")
	}
	if _, err := srv.database.Exec(`DROP TRIGGER fail_revoke_notice`); err != nil {
		t.Fatal(err)
	}
	if rp, _ := srv.database.GetRemoteProjectByProjectID(project.ID); rp != nil {
		t.Fatal("hosted remote row survived the first delete")
	}

	// Recreate the hosted directory after the purge: if the retry runs
	// os.RemoveAll again this file disappears, which is the regression.
	marker := filepath.Join(project.StoragePath, "survived-retry.txt")
	if err := os.MkdirAll(project.StoragePath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !drainHostedDelete(srv.database, entry) {
		t.Fatal("drainHostedDelete retry refused to finish after the notice enqueue recovered")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("retry repeated the destructive delete: marker %s is gone: %v", marker, err)
	}
	var notices int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'hosted_copy_revoked' AND origin = ?`, collabDID).Scan(&notices); err != nil {
		t.Fatal(err)
	}
	if notices != 1 {
		t.Fatalf("revoke notices after retry = %d, want 1", notices)
	}
}

// WR-04: the notice helper reports satisfied recipients and propagates the
// first enqueue error. A retry counts already-parked notices without creating
// duplicates, so the drainer can return true only when every recipient is
// covered.
func TestNotifyHostedCopyRevokedReturnsCountAndError(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	const projectID int64 = 77105
	recipients := []string{"did_ed25519_notice_a", "did_ed25519_notice_b"}

	if _, err := d.Exec(`CREATE TRIGGER fail_second_notice BEFORE INSERT ON parking WHEN NEW.kind = 'hosted_copy_revoked' AND NEW.origin = 'did_ed25519_notice_b' BEGIN SELECT RAISE(ABORT, 'forced second notice failure'); END`); err != nil {
		t.Fatal(err)
	}
	parked, err := notifyHostedCopyRevoked(d, projectID, 1, "did:ed25519:owner", recipients)
	if err == nil {
		t.Fatal("notifyHostedCopyRevoked swallowed a failed notice enqueue")
	}
	if parked != 1 {
		t.Fatalf("parked notices after a failed enqueue = %d, want 1", parked)
	}
	if _, err := d.Exec(`DROP TRIGGER fail_second_notice`); err != nil {
		t.Fatal(err)
	}
	parked, err = notifyHostedCopyRevoked(d, projectID, 1, "did:ed25519:owner", recipients)
	if err != nil || parked != len(recipients) {
		t.Fatalf("retry parked=%d err=%v, want %d and nil", parked, err, len(recipients))
	}
	var rows int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind = 'hosted_copy_revoked'`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Fatalf("revoke notice rows after retry = %d, want 2 (no duplicates)", rows)
	}
}
