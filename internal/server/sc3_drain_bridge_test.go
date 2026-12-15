package server

// SC3 Task 2: on a custodian whose integer project id collides across
// owners, the destructive hub delete purges only the gid-named remote row,
// bridge forwarding routes by gid/owner identity (never an int-keyed map
// overwrite), drain-to-recipient resolves by gid/DestDID, and parking
// cancel refuses ambiguous-int rows for non-operators. HTTP-facing cases
// go through the real mux + real gate cookie; drain/bridge workers run
// their real functions against recording owner servers.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"espejosync/internal/db"
)

func sc3ParkingCount(t *testing.T, d *db.Database, projectID int64) int {
	t.Helper()
	var n int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id = ?`, projectID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// sc3HostedRow adds one hosted remote row for projectID under its own
// server URL with an explicit gid and local tree dir.
func sc3HostedRow(t *testing.T, d *db.Database, serverURL string, projectID int64, gid, dir, username, password string) *db.RemoteProject {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "clip.txt"), []byte("bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject(serverURL, "hosted-"+gid[:8], projectID, "/", "rw", username, password, "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject(serverURL, projectID)
	if err != nil || rp == nil {
		t.Fatalf("hosted row setup %s: %v", serverURL, err)
	}
	if err := d.SetRemoteProjectGlobalID(int64(rp.ID), gid); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateRemoteProjectLocalPath(int64(rp.ID), dir); err != nil {
		t.Fatal(err)
	}
	return rp
}

func TestSc3DrainHostedDeleteByGidPurgesOnlyNamedRow(t *testing.T) {
	srv, opID, _, dataRoot := capacityTestServer(t)
	attacker, err := srv.database.CreateUser("sc3_attacker", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(dataRoot, "storage", "projects", "local-clash")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.txt"), []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}
	localProj, err := srv.database.CreateProject("local-clash", "", localDir, opID)
	if err != nil {
		t.Fatal(err)
	}
	gidA, gidB := db.GenerateGlobalProjectID(), db.GenerateGlobalProjectID()
	dirA := filepath.Join(dataRoot, "storage", "projects", "hosted-a")
	dirB := filepath.Join(dataRoot, "storage", "projects", "hosted-b")
	rpA := sc3HostedRow(t, srv.database, "http://owner-a.test", localProj.ID, gidA, dirA, "", "")
	rpB := sc3HostedRow(t, srv.database, "http://owner-b.test", localProj.ID, gidB, dirB, "", "")
	_ = rpB

	// One in-flight change that a REFUSED command must leave intact.
	if _, err := srv.database.EnqueueChange(localProj.ID, "did:ed25519:collab", "hub", "collaborator", "change_delta", `{"x":1}`, timeFuture()); err != nil {
		t.Fatal(err)
	}
	if got := sc3ParkingCount(t, srv.database, localProj.ID); got != 1 {
		t.Fatalf("precondition parking rows = %d, want 1", got)
	}

	entryFor := func(ownerID int64, gid string) db.InboxEntry {
		payload, _ := json.Marshal(map[string]interface{}{
			"project_id":        localProj.ID,
			"owner_id":          ownerID,
			"global_project_id": gid,
		})
		return db.InboxEntry{ID: 991, ProjectID: localProj.ID, Kind: "delete_hosted_copy", Payload: string(payload), DestDID: "hub", Actor: "owner"}
	}
	assertIntact := func(step string) {
		t.Helper()
		if got := sc3ParkingCount(t, srv.database, localProj.ID); got != 1 {
			t.Fatalf("%s: parking rows = %d, want 1 untouched", step, got)
		}
		for _, tc := range []struct {
			gid, dir string
		}{{gidA, dirA}, {gidB, dirB}} {
			if rp, _ := srv.database.GetRemoteProjectByGlobalID(tc.gid); rp == nil {
				t.Fatalf("%s: hosted row %s was purged", step, tc.gid[:8])
			}
			if _, err := os.Stat(tc.dir); err != nil {
				t.Fatalf("%s: hosted dir %s missing: %v", step, tc.dir, err)
			}
		}
		if _, err := os.Stat(localDir); err != nil {
			t.Fatalf("%s: local homonym dir missing: %v", step, err)
		}
	}

	// Wrong owner_id: the pre-existing OwnerID fence still refuses first.
	if drainHostedDelete(srv.database, entryFor(attacker.ID, gidB)) {
		t.Fatal("delete with wrong owner_id executed")
	}
	assertIntact("wrong owner")

	// Unknown gid: refuses having purged and cancelled nothing.
	if drainHostedDelete(srv.database, entryFor(opID, db.GenerateGlobalProjectID())) {
		t.Fatal("delete with unknown gid executed")
	}
	assertIntact("unknown gid")

	// Correct gid: only row B is purged; A and the local project survive.
	if !drainHostedDelete(srv.database, entryFor(opID, gidB)) {
		t.Fatal("gid delete of row B refused")
	}
	if rp, _ := srv.database.GetRemoteProjectByGlobalID(gidB); rp != nil {
		t.Fatalf("gid-named row B still present after purge: %+v", rp)
	}
	if _, err := os.Stat(dirB); !os.IsNotExist(err) {
		t.Fatalf("row B dir still present: %v", err)
	}
	if rp, _ := srv.database.GetRemoteProjectByGlobalID(gidA); rp == nil || int64(rp.ID) != int64(rpA.ID) {
		t.Fatalf("row A missing/changed after B purge: %+v", rp)
	}
	if _, err := os.Stat(dirA); err != nil {
		t.Fatalf("row A dir missing after B purge: %v", err)
	}
	if proj, err := srv.database.GetProjectByID(localProj.ID); err != nil || proj == nil {
		t.Fatalf("local project gone after hosted purge: %v", err)
	}
	if _, err := os.Stat(localDir); err != nil {
		t.Fatalf("local homonym dir missing after hosted purge: %v", err)
	}
}

// TestSc3DrainHostedDeleteLegacyNoGid locks the pre-gid path: a payload
// without global_project_id still executes against the unique row.
func TestSc3DrainHostedDeleteLegacyNoGid(t *testing.T) {
	srv, opID, _, dataRoot := capacityTestServer(t)
	project := mustHostedProject(t, srv.database, opID, dataRoot, "legacy-hosted")

	payload, _ := json.Marshal(map[string]interface{}{"project_id": project.ID, "owner_id": opID})
	entry := db.InboxEntry{ID: 992, ProjectID: project.ID, Kind: "delete_hosted_copy", Payload: string(payload), DestDID: "hub", Actor: "owner"}
	if !drainHostedDelete(srv.database, entry) {
		t.Fatal("legacy no-gid delete refused")
	}
	if rp, _ := srv.database.GetRemoteProjectByProjectID(project.ID); rp != nil {
		t.Fatalf("legacy delete left remote row: %+v", rp)
	}
	if _, err := os.Stat(project.StoragePath); !os.IsNotExist(err) {
		t.Fatalf("legacy delete left project dir: %v", err)
	}
}

// TestSc3DrainEmitterCarriesGid drives the real delete_hosted_copy HTTP
// route and asserts the queued hub command carries global_project_id.
func TestSc3DrainEmitterCarriesGid(t *testing.T) {
	srv, opID, _, dataRoot := capacityTestServer(t)
	project := mustHostedProject(t, srv.database, opID, dataRoot, "emitter-hosted")

	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	ownerMux := capacityGateMux(t, srv, opID)
	url := "/api/projects?action=delete_hosted_copy&id=" + strconv.FormatInt(project.ID, 10)
	req := httptest.NewRequest("DELETE", url, nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	ownerMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner delete_hosted_copy = %d (%s)", rec.Code, rec.Body.String())
	}

	var payloadStr string
	err = srv.database.QueryRow(`SELECT payload FROM parking WHERE project_id = ? AND kind = 'delete_hosted_copy'`, project.ID).Scan(&payloadStr)
	if err != nil {
		t.Fatalf("queued delete command: %v", err)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(payloadStr), &payload); err != nil {
		t.Fatal(err)
	}
	wantGID, err := srv.database.GlobalIDForProject(project.ID)
	if err != nil || strings.TrimSpace(wantGID) == "" {
		t.Fatalf("project gid = %q err=%v", wantGID, err)
	}
	if got := payload["global_project_id"]; got != wantGID {
		t.Fatalf("queued payload global_project_id = %v, want %q (payload %s)", got, wantGID, payloadStr)
	}
}

// sc3OwnerRecorder is one stub owner endpoint recording every push hit.
type sc3OwnerRecorder struct {
	srv  *httptest.Server
	hits atomic.Int32
	gid  atomic.Value // string: last global_project_id seen
	user string
	pass string
}

func newSc3OwnerRecorder(t *testing.T, user, pass string) *sc3OwnerRecorder {
	t.Helper()
	r := &sc3OwnerRecorder{user: user, pass: pass}
	r.gid.Store("")
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.hits.Add(1)
		u, pw, ok := req.BasicAuth()
		if !ok || u != r.user || pw != r.pass {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if req.URL.Path != "/api/sync/push" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := req.ParseMultipartForm(1 << 20); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		r.gid.Store(req.FormValue("global_project_id"))
		json.NewEncoder(w).Encode(map[string]int{"count": 1})
	}))
	t.Cleanup(r.srv.Close)
	return r
}

func TestSc3BridgeSameIntRoutesByGid(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}

	ownerA := newSc3OwnerRecorder(t, "userA", "pwA")
	ownerB := newSc3OwnerRecorder(t, "userB", "pwB")
	gidA, gidB := db.GenerateGlobalProjectID(), db.GenerateGlobalProjectID()
	const sharedInt = int64(42)
	sc3HostedRow(t, d, ownerA.srv.URL, sharedInt, gidA, t.TempDir(), "userA", "pwA")
	sc3HostedRow(t, d, ownerB.srv.URL, sharedInt, gidB, t.TempDir(), "userB", "pwB")

	opsJSON, _ := json.Marshal([]map[string]string{{"type": "delete", "path": "old.txt"}})
	mkPayload := func(path string, gid string) string {
		ops, _ := json.Marshal([]map[string]string{{"type": "delete", "path": path}})
		m := map[string]interface{}{
			"manifest": "{}", "ops": string(ops),
			"instance_id": "inst-9", "instance_name": "PC-X", "pending_user": "7",
		}
		if gid != "" {
			m["global_project_id"] = gid
		}
		b, _ := json.Marshal(m)
		return string(b)
	}
	_ = opsJSON

	client := &SyncClient{Database: d}

	// Gid-corroborated item goes only to owner B, carrying the gid on the
	// forwarded push.
	if err := d.EnqueueBridgePush(sharedInt, "inst-9", "7", mkPayload("old.txt", gidB), 7); err != nil {
		t.Fatal(err)
	}
	client.forwardBridgeQueues(10)
	if got := ownerB.hits.Load(); got != 1 {
		t.Fatalf("owner B hits = %d, want 1", got)
	}
	if got := ownerA.hits.Load(); got != 0 {
		t.Fatalf("owner A hits = %d, want 0 (same-int misroute)", got)
	}
	if got := ownerB.gid.Load(); got != gidB {
		t.Fatalf("forwarded push gid = %v, want %s", got, gidB)
	}

	// No corroborating identity with two candidates: nothing is sent and
	// the item stays parked with a bumped attempt (existing backoff).
	if err := d.EnqueueBridgePush(sharedInt, "inst-9", "8", mkPayload("amb.txt", ""), 8); err != nil {
		t.Fatal(err)
	}
	client.forwardBridgeQueues(10)
	if got := ownerB.hits.Load(); got != 1 {
		t.Fatalf("owner B hits after ambiguous item = %d, want still 1", got)
	}
	if got := ownerA.hits.Load(); got != 0 {
		t.Fatalf("owner A hits after ambiguous item = %d, want 0", got)
	}
	var parked, attempts int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE source = 'bridge_queues' AND state = 'parked'`).Scan(&parked); err != nil {
		t.Fatal(err)
	}
	if parked != 1 {
		t.Fatalf("parked bridge rows = %d, want 1 (ambiguous item stays queued)", parked)
	}
	if err := d.QueryRow(`SELECT attempts FROM parking WHERE source = 'bridge_queues' AND payload LIKE '%amb.txt%'`).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts < 1 {
		t.Fatalf("ambiguous item attempts = %d, want >= 1 backoff bump", attempts)
	}
}

func sc3LastSeen(t *testing.T, d *db.Database, rpID int) bool {
	t.Helper()
	var n int
	if err := d.QueryRow(`SELECT COUNT(*) FROM remote_projects WHERE id = ? AND last_seen_at IS NOT NULL`, rpID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func TestSc3DrainToRecipientSameInt(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	const sharedInt = int64(777)
	gidA, gidB := db.GenerateGlobalProjectID(), db.GenerateGlobalProjectID()
	ownerADID, ownerBDID := "did:ed25519:owner-a", "did:ed25519:owner-b"
	mkRow := func(url, gid, ownerDID string) *db.RemoteProject {
		if err := d.AddRemoteProject(url, "proj", sharedInt, "/", "rw", "u", "pw", "", 0); err != nil {
			t.Fatal(err)
		}
		rp, err := d.GetRemoteProject(url, sharedInt)
		if err != nil || rp == nil {
			t.Fatalf("row setup %s: %v", url, err)
		}
		if err := d.SetRemoteProjectGlobalID(int64(rp.ID), gid); err != nil {
			t.Fatal(err)
		}
		if err := d.UpdateRemoteProjectLocalPath(int64(rp.ID), t.TempDir()); err != nil {
			t.Fatal(err)
		}
		if err := d.SetHostedProjectOwnerDIDGlobal(gid, ownerDID); err != nil {
			t.Fatal(err)
		}
		return rp
	}
	rpA := mkRow("http://owner-a.test", gidA, ownerADID)
	rpB := mkRow("http://owner-b.test", gidB, ownerBDID)

	client := &SyncClient{Database: d}
	entry := func(destDID, payload string) db.InboxEntry {
		return db.InboxEntry{ID: 991, ProjectID: sharedInt, DestDID: destDID, Payload: payload}
	}
	plainPayload := `{"project_id":777,"changes":[{"x":1}]}`

	// Ambiguous DestDID: no row corroborates it -> refuse, touch nothing.
	if drainToRecipient(d, client, entry("did:ed25519:nobody", plainPayload)) {
		t.Fatal("ambiguous DestDID drained")
	}
	if sc3LastSeen(t, d, rpA.ID) || sc3LastSeen(t, d, rpB.ID) {
		t.Fatal("ambiguous drain touched a recipient row")
	}

	// DestDID corroborates exactly owner B's row.
	if !drainToRecipient(d, client, entry(ownerBDID, plainPayload)) {
		t.Fatal("DestDID-corroborated drain refused")
	}
	if !sc3LastSeen(t, d, rpB.ID) {
		t.Fatal("owner B row not touched by DestDID drain")
	}
	if sc3LastSeen(t, d, rpA.ID) {
		t.Fatal("owner A row touched by owner B drain (misroute)")
	}

	// Payload gid wins over DestDID: routes to owner A's row only.
	gidPayload := fmt.Sprintf(`{"project_id":777,"global_project_id":%q,"changes":[{"x":1}]}`, gidA)
	if !drainToRecipient(d, client, entry(ownerBDID, gidPayload)) {
		t.Fatal("gid drain refused")
	}
	if !sc3LastSeen(t, d, rpA.ID) {
		t.Fatal("owner A row not touched by gid drain")
	}
}

// sc3ParkingCancelMux mirrors capacityGateMux for the cancel route: the
// REAL gate cookie is validated and the given user id is injected.
func sc3ParkingCancelMux(t *testing.T, srv *Server, userID int64) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(gateCookieName)
			if err != nil || !srv.gate.validateGateCookie(c.Value) {
				http.Error(w, `{"error":"gate locked"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, withUserID(r, userID))
		})
	}
	mux.Handle("/api/parking/cancel", guard(http.HandlerFunc(srv.handleParkingCancel)))
	return mux
}

func TestSc3ParkingCancelAmbiguousSameInt(t *testing.T) {
	srv, opID, _, _ := capacityTestServer(t)
	localOwner, err := srv.database.CreateUser("sc3_local_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	localProj, err := srv.database.CreateProject("sc3-cancel-local", "", t.TempDir(), localOwner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProject("http://hosted.test", "sc3-cancel-hosted", localProj.ID, "/", "rw", "someone", "pw", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.EnqueueBridgePush(localProj.ID, "inst-sc3", "1", `{"ops":"[]"}`, 9001); err != nil {
		t.Fatal(err)
	}
	var rowID int64
	if err := srv.database.QueryRow(`SELECT id FROM parking WHERE source = 'bridge_queues' AND project_id = ?`, localProj.ID).Scan(&rowID); err != nil {
		t.Fatal(err)
	}

	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	cancelAs := func(userID, id int64) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"id":%d,"source":"bridge_queues"}`, id)
		req := httptest.NewRequest(http.MethodPost, "/api/parking/cancel", strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
		rec := httptest.NewRecorder()
		sc3ParkingCancelMux(t, srv, userID).ServeHTTP(rec, req)
		return rec
	}
	rowExists := func(id int64) bool {
		var n int
		if err := srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE id = ?`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n > 0
	}

	// Colliding custodian: the local owner is a non-operator and several
	// live projects share the int -> 403 Spanish refusal, row intact.
	rec := cancelAs(localOwner.ID, rowID)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("ambiguous-int cancel as local owner = %d (%s), want 403", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "hay varios proyectos") {
		t.Fatalf("ambiguous-int refusal missing Spanish message: %s", rec.Body.String())
	}
	if !rowExists(rowID) {
		t.Fatal("ambiguous-int cancel deleted the row")
	}

	// The operator may still cancel the ambiguous row.
	rec = cancelAs(opID, rowID)
	if rec.Code != http.StatusOK {
		t.Fatalf("operator ambiguous-int cancel = %d (%s), want 200", rec.Code, rec.Body.String())
	}
	if rowExists(rowID) {
		t.Fatal("operator cancel left the row")
	}

	// Non-colliding fixture: the local owner's cancel still succeeds.
	soloProj, err := srv.database.CreateProject("sc3-cancel-solo", "", t.TempDir(), localOwner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.EnqueueBridgePush(soloProj.ID, "inst-sc3", "1", `{"ops":"[]"}`, 9002); err != nil {
		t.Fatal(err)
	}
	var soloRow int64
	if err := srv.database.QueryRow(`SELECT id FROM parking WHERE source = 'bridge_queues' AND project_id = ?`, soloProj.ID).Scan(&soloRow); err != nil {
		t.Fatal(err)
	}
	rec = cancelAs(localOwner.ID, soloRow)
	if rec.Code != http.StatusOK {
		t.Fatalf("unambiguous owner cancel = %d (%s), want 200", rec.Code, rec.Body.String())
	}
	if rowExists(soloRow) {
		t.Fatal("unambiguous owner cancel left the row")
	}
}
