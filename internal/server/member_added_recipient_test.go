package server

// Bug 5 (UAT 2026-12-13): the collaborator's queue showed
// "Hispania Tests · Se ha unido un miembro" — the member_added notice about
// ITSELF. PRODUCT.md (deferred delivery 5) directs member_added to the
// project OWNER, never to the member who joined. Three fences enforce that:
// the sync pull serve path hands member_added only to the project owner, the
// Basic Auth inbox list never serves it to the subject DID, and the client
// importer never folds it into the subject node's parking queue.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

const memberAddedSubjectDID = "did:ed25519:member-added-subject"

func pullDeferredKinds(t *testing.T, mux *http.ServeMux, projectID int64, username string) []db.InboxEntry {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{"project_id": projectID})
	req := httptest.NewRequest(http.MethodPost, "/api/sync/pull", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(username, "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull as %q = %d, want 200 (body: %s)", username, rec.Code, rec.Body.String())
	}
	var out struct {
		DeferredInbox []db.InboxEntry `json:"deferred_inbox"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode pull as %q: %v", username, err)
	}
	return out.DeferredInbox
}

func TestMemberAddedServedOnlyToProjectOwner(t *testing.T) {
	srv := newTestServerWithWiring(t)
	d := srv.database
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	owner, err := d.CreateUser("member_added_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("member-added-recipient", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("member_added_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, owner.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	enqueueMemberAdded(d, proj.ID, memberAddedSubjectDID, "Subject")

	// The collaborator (here: the joined subject's own pull) must never see
	// the notice about itself.
	for _, e := range pullDeferredKinds(t, mux, proj.ID, "member_added_collab") {
		if e.Kind == "member_added" {
			t.Fatalf("collaborator pull was served member_added (subject %q): %+v", memberAddedSubjectDID, e)
		}
	}

	// The project owner still receives it through the same pull.
	served := false
	for _, e := range pullDeferredKinds(t, mux, proj.ID, "member_added_owner") {
		if e.Kind == "member_added" {
			served = true
		}
	}
	if !served {
		t.Fatalf("owner pull did not serve the member_added notice owed to the project owner")
	}
}

func TestImportDeferredSkipsMemberAdded(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	// The importing node IS the subject of the notice (its own DID): the
	// pre-fix recipient derivation (origin_did first) resolved to itself and
	// imported the row into its own queue.
	if err := d.SetSetting("identity_user_id", memberAddedSubjectDID); err != nil {
		t.Fatal(err)
	}
	client := &SyncClient{Database: d}
	payload := `{"project_id":7,"member_did":"` + memberAddedSubjectDID + `","member_name":"Subject"}`
	entries := []db.InboxEntry{{
		ID:        909,
		ProjectID: 7,
		Kind:      "member_added",
		OriginDID: memberAddedSubjectDID,
		DestDID:   "owner",
		Payload:   payload,
		ExpiresAt: time.Now().Add(24 * time.Hour).Format(time.RFC3339),
	}}
	if n := client.ImportDeferredInboxEntries(entries); n != 0 {
		t.Fatalf("ImportDeferredInboxEntries imported %d member_added rows into the subject node, want 0", n)
	}
	queued, err := d.GetQueuedInbox(50)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range queued {
		if e.Kind == "member_added" {
			t.Fatalf("subject node parking queue holds member_added after import: %+v", e)
		}
	}
}

func TestInboxListForDIDNeverServesMemberAddedToSubject(t *testing.T) {
	srv := newTestServerWithWiring(t)
	d := srv.database
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	owner, err := d.CreateUser("inbox_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("member-added-inbox", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Stored under the underscore sync-principal spelling, the form a Basic
	// Auth username can actually carry.
	subjectUnderscore := "did_ed25519_subject_inbox"
	if _, err := d.CreateUser(subjectUnderscore, "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	enqueueMemberAdded(d, proj.ID, subjectUnderscore, "Subject")

	req := httptest.NewRequest(http.MethodGet, "/api/sync/inbox", nil)
	req.SetBasicAuth(subjectUnderscore, "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/sync/inbox as subject = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var entries []db.InboxEntry
	if err := json.NewDecoder(rec.Body).Decode(&entries); err != nil {
		t.Fatalf("decode inbox list: %v", err)
	}
	for _, e := range entries {
		if e.Kind == "member_added" {
			t.Fatalf("inbox list served member_added to its subject %q: %+v", subjectUnderscore, e)
		}
	}
	if !strings.Contains(rec.Body.String(), "[]") && len(entries) != 0 {
		t.Fatalf("unexpected entries served to subject: %+v", entries)
	}
}

// TestMemberAddedDeliveredLeavesPendingView locks G-24.15-3f: serving
// member_added to the project owner through the pull must ack the row
// (delivered, out of GetQueuedInbox, never re-served) AND drop it from the
// pending projection the Pendientes window reads. The ack alone is not
// enough: parkingViewFilter admits delivered+to_authority rows because a
// delivered collaborator change still awaits the authority decision
// (23.18), so the delivered member_added notice needs its own scoped
// exclusion. The delivered change_delta fence row must stay visible.
func TestMemberAddedDeliveredLeavesPendingView(t *testing.T) {
	srv := newTestServerWithWiring(t)
	d := srv.database
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	owner, err := d.CreateUser("member_added_ack_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	// GateMiddleware injects the operator as the parking caller, so the
	// owner must be the operator for the real gate cookie to see the project.
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("member-added-ack", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, owner.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	enqueueMemberAdded(d, proj.ID, memberAddedSubjectDID, "Subject")
	var memberAddedID int64
	for _, e := range func() []db.InboxEntry {
		entries, err := d.GetInboxForProject(proj.ID)
		if err != nil {
			t.Fatalf("GetInboxForProject before pull: %v", err)
		}
		return entries
	}() {
		if e.Kind == "member_added" {
			memberAddedID = e.ID
		}
	}
	if memberAddedID == 0 {
		t.Fatalf("member_added notice was not parked for the project")
	}

	// Fence (23.18): a collaborator change already delivered to the
	// authority still awaits the authority's decision, so it must remain
	// in view=pending even after the member_added ack lands.
	changeID, err := d.EnqueueInboxReceived(proj.ID, "did:ed25519:ack-fence-collab", "change_delta", `{"path":"fence.mp4"}`, time.Now().Add(24*time.Hour).Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkInboxDelivered(changeID); err != nil {
		t.Fatal(err)
	}

	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	fetchPending := func() []ParkingEntry {
		t.Helper()
		url := "/api/parking?project_id=" + strconv.FormatInt(proj.ID, 10) + "&view=pending"
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200 (body: %s)", url, rec.Code, rec.Body.String())
		}
		var out struct {
			Entries []ParkingEntry `json:"entries"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatalf("decode %s: %v", url, err)
		}
		return out.Entries
	}
	hasPending := func(entries []ParkingEntry, kind, state string) bool {
		for _, e := range entries {
			if e.ProjectID == proj.ID && e.Source == "pending_inbox" && e.Kind == kind && e.State == state {
				return true
			}
		}
		return false
	}

	// (c) Before any owner pull, the parked member_added notice is still
	// pending, and the delivered change awaiting a decision is too.
	before := fetchPending()
	if !hasPending(before, "member_added", "parked") {
		t.Fatalf("parked member_added missing from view=pending before pull: %+v", before)
	}
	if !hasPending(before, "change_delta", "delivered") {
		t.Fatalf("delivered change missing from view=pending before pull: %+v", before)
	}

	// The owner's pull serves the notice...
	served := false
	for _, e := range pullDeferredKinds(t, mux, proj.ID, "member_added_ack_owner") {
		if e.Kind == "member_added" && e.ID == memberAddedID {
			served = true
		}
	}
	if !served {
		t.Fatalf("owner pull did not serve the parked member_added notice")
	}

	// ...and acks it: out of the queued serve set, row now delivered.
	queued, err := d.GetQueuedInbox(200)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range queued {
		if e.ID == memberAddedID {
			t.Fatalf("member_added row still queued after owner pull served it: %+v", e)
		}
	}
	inbox, err := d.GetInboxForProject(proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	delivered := false
	for _, e := range inbox {
		if e.ID == memberAddedID && e.Status == "delivered" {
			delivered = true
		}
	}
	if !delivered {
		t.Fatalf("member_added row not marked delivered after owner pull: %+v", inbox)
	}

	// A second owner pull never re-serves it.
	for _, e := range pullDeferredKinds(t, mux, proj.ID, "member_added_ack_owner") {
		if e.Kind == "member_added" {
			t.Fatalf("second owner pull re-served the delivered member_added notice: %+v", e)
		}
	}

	// (a) The pending projection no longer shows the delivered notice...
	after := fetchPending()
	for _, e := range after {
		if e.ProjectID == proj.ID && e.Kind == "member_added" {
			t.Fatalf("delivered member_added still in view=pending after owner pull: %+v", e)
		}
	}
	// (b) ...but the delivered collaborator change awaiting a decision
	// stays visible (23.18 fence).
	if !hasPending(after, "change_delta", "delivered") {
		t.Fatalf("delivered change left view=pending after member_added ack: %+v", after)
	}
}

// pullHostedDeferred pulls as username/password (empty token) or as a bearer
// token (empty username) and returns the deferred entries plus the HTTP code.
func pullHostedDeferred(t *testing.T, mux *http.ServeMux, projectID int64, username, token string) ([]db.InboxEntry, int) {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{"project_id": projectID})
	req := httptest.NewRequest(http.MethodPost, "/api/sync/pull", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		req.SetBasicAuth(username, "pass")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		return nil, rec.Code
	}
	var out struct {
		DeferredInbox []db.InboxEntry `json:"deferred_inbox"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode hosted pull as %q: %v", username, err)
	}
	return out.DeferredInbox, rec.Code
}

func servedMemberAdded(entries []db.InboxEntry) bool {
	for _, e := range entries {
		if e.Kind == "member_added" {
			return true
		}
	}
	return false
}

// TestMemberAddedHostedOwnerServedAndAcked pins G-24.15-4E in the hosted
// topology (24.15-09 Task 1): the custodian holds ONLY a remote_projects row
// for the project (no local projects row, so handlePull synthesizes
// OwnerID=0) and the owner is identified by the bound DID plus an approved
// remote owner member row. The owner's pull — token addressed to the owner
// DID, and in a variant Basic Auth as the DID-spelled owner user — must
// serve member_added, ack it delivered (out of the queued serve set) and
// drop it from view=pending. The collaborator, the subject the notice
// describes and a hosted non-owner user must NEVER receive it (09fe3d9).
func TestMemberAddedHostedOwnerServedAndAcked(t *testing.T) {
	srv := newTestServerWithWiring(t)
	d := srv.database
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	const hostedProjectID int64 = 9101
	ownerIdent, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	ownerDID := ownerIdent.UserID
	// A generated DID cannot be a local username (32-char limit), so the
	// Basic owner principal resolves to the bound DID through the operator's
	// contact row (remote_user_id -> DID), the same candidate source
	// callerRemoteMemberDIDs uses in production.
	const ownerBasic = "hosted_owner_basic"
	const collabDID = "did:ed25519:hosted-collab"
	const collabBasic = "did_ed25519_hosted-collab"
	subjectBasic := "did_ed25519_" + strings.TrimPrefix(memberAddedSubjectDID, "did:ed25519:")

	// Hosted tree: only a remote_projects row names the project; there is
	// deliberately NO local projects row (synthetic OwnerID=0 in handlePull).
	tree := t.TempDir()
	if err := os.WriteFile(filepath.Join(tree, "clip.mov"), []byte("hosted-tree"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://custodio.test", "hosted-proj", hostedProjectID, "/", "rw", "hosted_9101", "hosted-pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProjectByProjectID(hostedProjectID)
	if err != nil || rp == nil {
		t.Fatalf("hosted remote row missing: %v", err)
	}
	if err := d.UpdateRemoteProjectLocalPath(int64(rp.ID), tree); err != nil {
		t.Fatal(err)
	}
	if got, gerr := d.GetProjectByID(hostedProjectID); gerr == nil && got != nil {
		t.Fatalf("fixture must have no local project row, got %+v", got)
	}

	// Bound owner DID + approved remote owner member row (the accept tail).
	if err := d.SetHostedProjectOwnerDID(hostedProjectID, ownerDID); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProjectMember(hostedProjectID, nil, ownerDID, "owner", "approved"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProjectMember(hostedProjectID, nil, collabDID, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProjectMember(hostedProjectID, nil, memberAddedSubjectDID, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	var ownerBasicID, operID int64
	for _, username := range []string{ownerBasic, collabBasic, subjectBasic, "hosted_9101", "hosted_cust_op"} {
		u, err := d.CreateUser(username, "pass", "user", 0)
		if err != nil {
			t.Fatal(err)
		}
		switch username {
		case ownerBasic:
			ownerBasicID = u.ID
		case "hosted_cust_op":
			operID = u.ID
		}
	}
	if _, err := d.UpsertContactByDID(operID, ownerDID, "Hosted Owner", "", "http://custodio.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE contacts SET remote_user_id = ? WHERE local_user_id = ? AND did = ?`, ownerBasicID, operID, ownerDID); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(operID, 10)); err != nil {
		t.Fatal(err)
	}

	enqueueMemberAdded(d, hostedProjectID, memberAddedSubjectDID, "Subject")
	var noticeID int64
	for _, e := range func() []db.InboxEntry {
		entries, err := d.GetInboxForProject(hostedProjectID)
		if err != nil {
			t.Fatalf("GetInboxForProject hosting fixture: %v", err)
		}
		return entries
	}() {
		if e.Kind == "member_added" {
			noticeID = e.ID
		}
	}
	if noticeID == 0 {
		t.Fatalf("member_added notice was not parked for the hosted project")
	}

	// Fence: collaborator, subject and hosted non-owner pulls never serve it,
	// and the row stays queued. The "hosted_9101" pull pins the
	// token-rejected fallback principal (client_sync.go
	// clearRejectedReadToken: after a 401 the client retries with the row's
	// sync pair): that shared hosted pair — also handed to collaborators at
	// join (projects.go hosted creds) — carries no DID candidate, so the
	// resolver must fail closed for it exactly as for the collab pair.
	for _, username := range []string{collabBasic, subjectBasic, "hosted_9101"} {
		entries, code := pullHostedDeferred(t, mux, hostedProjectID, username, "")
		if code == http.StatusOK && servedMemberAdded(entries) {
			t.Fatalf("pull as %q was served member_added for the hosted owner", username)
		}
	}
	queued, err := d.GetQueuedInbox(200)
	if err != nil {
		t.Fatal(err)
	}
	stillQueued := false
	for _, e := range queued {
		if e.ID == noticeID {
			stillQueued = true
		}
	}
	if !stillQueued {
		t.Fatalf("member_added left the queue before any owner pull: %+v", queued)
	}

	// Owner variant 1: Basic Auth as the DID-spelled owner user.
	entries, code := pullHostedDeferred(t, mux, hostedProjectID, ownerBasic, "")
	if code != http.StatusOK {
		t.Fatalf("hosted owner Basic pull = %d, want 200", code)
	}
	if !servedMemberAdded(entries) {
		t.Fatalf("hosted owner Basic pull did not serve member_added: %+v", entries)
	}
	assertNoticeDelivered(t, d, hostedProjectID, noticeID)

	// Owner variant 2: token addressed to the owner DID (aud=owner).
	const secondSubjectDID = "did:ed25519:hosted-second-subject"
	enqueueMemberAdded(d, hostedProjectID, secondSubjectDID, "Second")
	var secondID int64
	for _, e := range func() []db.InboxEntry {
		entries, err := d.GetInboxForProject(hostedProjectID)
		if err != nil {
			t.Fatalf("GetInboxForProject second notice: %v", err)
		}
		return entries
	}() {
		if e.Kind == "member_added" && e.OriginDID == secondSubjectDID {
			secondID = e.ID
		}
	}
	if secondID == 0 {
		t.Fatalf("second member_added notice was not parked")
	}
	ownerToken := mintReadToken(t, ownerIdent, hostedProjectID, ownerDID, "http://custodio.test")
	entries, code = pullHostedDeferred(t, mux, hostedProjectID, "", ownerToken)
	if code != http.StatusOK {
		t.Fatalf("hosted owner token pull = %d, want 200", code)
	}
	if !servedMemberAdded(entries) {
		t.Fatalf("hosted owner token pull did not serve member_added: %+v", entries)
	}
	assertNoticeDelivered(t, d, hostedProjectID, secondID)

	// The pending projection must no longer show either delivered notice.
	// The project-scoped parking query requires a local projects row, so the
	// hosted projection is read through the global view (the same union the
	// Pendientes panel renders, parking.go hosted projection).
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	url := "/api/parking?view=pending"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200 (body: %s)", url, rec.Code, rec.Body.String())
	}
	var out struct {
		Entries []ParkingEntry `json:"entries"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode pending view: %v", err)
	}
	for _, e := range out.Entries {
		if e.ProjectID == hostedProjectID && e.Kind == "member_added" {
			t.Fatalf("delivered hosted member_added still in view=pending: %+v", e)
		}
	}
}

func assertNoticeDelivered(t *testing.T, d *db.Database, projectID, noticeID int64) {
	t.Helper()
	queued, err := d.GetQueuedInbox(200)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range queued {
		if e.ID == noticeID {
			t.Fatalf("member_added %d still queued after owner pull served it", noticeID)
		}
	}
	inbox, err := d.GetInboxForProject(projectID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range inbox {
		if e.ID == noticeID && e.Status == "delivered" {
			return
		}
	}
	t.Fatalf("member_added %d not marked delivered after owner pull: %+v", noticeID, inbox)
}
