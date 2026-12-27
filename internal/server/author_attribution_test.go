package server

// Phase 24.6-01 tracer (D-24.6-01/02/06/07/12): a pushed change is attributed
// to the real collaborator DID, not the transport credential; an
// authority-signed invitation token is consumed exactly once with a
// secret-free sha256 fingerprint; a repeat by an already-materialized member
// is traced `rechazado_ya_usado` and not blocked.
//
// Real mux + real auth + real production token mint; nothing calls a handler
// directly. No `approved` change state; change remains `parked` (INV-01/04);
// no new queue or route; no raw token in the redemption table.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/sync"
)

func mkInvitePush(t *testing.T, mux *http.ServeMux, bearer string, projectID int64, path, content string) (int, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("project_id", strconv.FormatInt(projectID, 10))
	_ = mw.WriteField("instance_id", "inst-24-6")
	_ = mw.WriteField("instance_name", "24.6 test")
	ops, _ := json.Marshal([]sync.Op{{Type: "upload", Path: path, Size: int64(len(content))}})
	_ = mw.WriteField("ops", string(ops))
	_ = mw.WriteField("manifest", sync.Manifest{path: {Hash: "h24_6", Size: int64(len(content)), MTime: 1}}.Marshal())
	part, err := mw.CreateFormFile(path, path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte(content))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+bearer)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	data, _ := io.ReadAll(rec.Body)
	return rec.Code, string(data)
}

func TestAuthorDidAttributionViaMux(t *testing.T) {
	const joinSecret = "24-6-authority-join-secret"
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser("a24_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	ownerIdent, err := NewIdentityHandler(srv.database).GetOrCreateIdentity()
	if err != nil || ownerIdent == nil {
		t.Fatalf("owner identity: %v", err)
	}
	project, err := srv.database.CreateProject("a24proj", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddProjectMember(project.ID, owner.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	// Authority binding checked by readTokenAuth on token redemption.
	bindHostedProjectOwner(srv.database, project.ID, ownerIdent.UserID)

	// Real collaborator DID + production-minted authority grant.
	collabIdent, err := crypto.GenerateIdentity()
	if err != nil || collabIdent == nil {
		t.Fatalf("collab identity: %v", err)
	}
	collabDID := collabIdent.UserID

	token, _, _, _, _, err := mintInviteForProject(srv.database, []byte(joinSecret), ownerIdent,
		"http://127.0.0.1:1", project.Name, project.ID, "/", "rw", collabDID,
		time.Now().Add(time.Hour), "", 0, "")
	if err != nil {
		t.Fatalf("mint: %v", err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	code, body := mkInvitePush(t, mux, token, project.ID, "a24.txt", "hello 24.6")
	if code < 200 || code >= 300 {
		t.Fatalf("push status=%d body=%s", code, body)
	}

	// DB evidence: created parking rows carry author_did; redemption row.
	var parked int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE project_id=? AND source='pending_changes' AND state='parked'`, project.ID).Scan(&parked); err != nil {
		t.Fatal(err)
	}
	if parked == 0 {
		t.Fatalf("no parked change written; body=%s", body)
	}
	var author string
	if err := srv.database.QueryRow(`SELECT COALESCE(author_did,'') FROM parking WHERE project_id=? AND source='pending_changes' ORDER BY id DESC LIMIT 1`, project.ID).Scan(&author); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(strings.TrimSpace(author), strings.TrimSpace(collabDID)) {
		t.Fatalf("parking.author_did = %q, want real DID %q", author, collabDID)
	}
	if strings.Contains(author, "collab_") {
		t.Fatalf("author collapsed to transport credential %q", author)
	}

	// Token redemption: exactly one `consumido`, fingerprint only, 64 hex.
	var consumido int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption WHERE outcome='consumido'`).Scan(&consumido); err != nil {
		t.Fatal(err)
	}
	if consumido != 1 {
		t.Fatalf("invite_token_redemption consumido rows = %d, want 1", consumido)
	}
	var fp string
	if err := srv.database.QueryRow(`SELECT token_fp FROM invite_token_redemption WHERE outcome='consumido' LIMIT 1`).Scan(&fp); err != nil {
		t.Fatal(err)
	}
	if len(fp) != 64 {
		t.Fatalf("fingerprint len = %d, want 64 hex", len(fp))
	}
	for _, c := range fp {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			t.Fatalf("non-hex in fingerprint %q", fp)
		}
	}
	sum := sha256.Sum256([]byte(token))
	if hex.EncodeToString(sum[:]) != fp {
		t.Fatalf("fingerprint != sha256(token)")
	}
	var rawHit int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption WHERE token_fp = ? OR consumer_did = ?`, token, token).Scan(&rawHit); err != nil {
		t.Fatal(err)
	}
	if rawHit != 0 {
		t.Fatal("raw token leaked into redemption table")
	}
	var approved int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE state='approved'`).Scan(&approved); err != nil {
		t.Fatal(err)
	}
	if approved != 0 {
		t.Fatalf("approved change rows = %d", approved)
	}

	// Owner decision matrix shows real author, not transport.
	ownerCookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	dmReq := httptest.NewRequest(http.MethodGet, "/api/sync/decision-matrix?project_id="+strconv.FormatInt(project.ID, 10)+"&role=owner", nil)
	dmReq.AddCookie(&http.Cookie{Name: gateCookieName, Value: ownerCookie})
	dmRec := httptest.NewRecorder()
	mux.ServeHTTP(dmRec, dmReq)
	if dmRec.Code != http.StatusOK {
		t.Fatalf("decision-matrix = %d body=%s", dmRec.Code, dmRec.Body.String())
	}
	var matrix struct {
		Changes []struct {
			Type                    string `json:"type"`
			AuthorDID               string `json:"author_did"`
			CollaboratorDisplayName string `json:"collaborator_display_name"`
			OwnerDisplayName        string `json:"owner_display_name"`
		} `json:"changes"`
	}
	if err := json.Unmarshal(dmRec.Body.Bytes(), &matrix); err != nil {
		t.Fatalf("matrix json: %v body=%s", err, dmRec.Body.String())
	}
	if len(matrix.Changes) == 0 {
		t.Fatalf("matrix has no changes; body=%s", dmRec.Body.String())
	}
	var foundRealChange bool
	for _, c := range matrix.Changes {
		if c.Type == "transfer_ownership" {
			continue
		}
		if !strings.EqualFold(c.AuthorDID, collabDID) {
			t.Fatalf("change type=%s author_did = %q, want %q", c.Type, c.AuthorDID, collabDID)
		}
		if strings.Contains(c.CollaboratorDisplayName, "collab_") {
			t.Fatalf("collaborator_display_name collapsed to transport %q", c.CollaboratorDisplayName)
		}
		foundRealChange = true
	}
	if !foundRealChange {
		t.Fatalf("no real change inspected; body=%s", dmRec.Body.String())
	}
}

func TestInviteReuseDoesNotBlockMember(t *testing.T) {
	const joinSecret = "24-6-authority-join-secret-2"
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser("a24_owner2", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	ownerIdent, err := NewIdentityHandler(srv.database).GetOrCreateIdentity()
	if err != nil || ownerIdent == nil {
		t.Fatalf("owner identity: %v", err)
	}
	project, err := srv.database.CreateProject("a24proj2", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	bindHostedProjectOwner(srv.database, project.ID, ownerIdent.UserID)

	collabIdent, err := crypto.GenerateIdentity()
	if err != nil || collabIdent == nil {
		t.Fatalf("collab identity: %v", err)
	}
	collabDID := collabIdent.UserID

	token, _, _, _, _, err := mintInviteForProject(srv.database, []byte(joinSecret), ownerIdent,
		"http://127.0.0.1:1", project.Name, project.ID, "/", "rw", collabDID,
		time.Now().Add(time.Hour), "", 0, "")
	if err != nil {
		t.Fatalf("mint: %v", err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	if code, body := mkInvitePush(t, mux, token, project.ID, "a24-first.txt", "one"); code < 200 || code >= 300 {
		t.Fatalf("first push = %d %s", code, body)
	}
	if code, body := mkInvitePush(t, mux, token, project.ID, "a24-second.txt", "two"); code < 200 || code >= 300 {
		t.Fatalf("second push blocked = %d %s", code, body)
	}
	var reused int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption WHERE outcome='rechazado_ya_usado'`).Scan(&reused); err != nil {
		t.Fatal(err)
	}
	if reused == 0 {
		t.Fatal("no rechazado_ya_usado trace for repeated token by member")
	}
	var members int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM remote_project_members WHERE project_id=?`, project.ID).Scan(&members); err != nil {
		t.Fatal(err)
	}
	if members == 0 {
		t.Fatal("member not created")
	}
}
