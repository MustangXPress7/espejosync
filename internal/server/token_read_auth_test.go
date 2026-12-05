package server

// 23.18 read-only token slice. Every request below goes through the real
// registerRoutes mux with the real ReadTokenAuth + syncAuth chain — handlers
// are never called directly, so a 401/404 cannot hide behind a green unit test.

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
)

const (
	readTokenRecipient = "did_ed25519_read_token_recipient"
	readTokenSyncUser  = "read_token_sync_user"
	readTokenSyncPass  = "read-token-sync-pass"
	readTokenInvalid   = `{"error":"token de invitación inválido o caducado"}`
	readTokenScopeErr  = `{"error":"el token solo autoriza este proyecto"}`
)

type readTokenRig struct {
	srv       *Server
	ts        *httptest.Server
	identity  *crypto.Identity
	token     string
	projectID int64
	otherID   int64
	fileBytes []byte
}

func mintReadToken(t *testing.T, identity *crypto.Identity, projectID int64, recipient, custodianURL string) string {
	t.Helper()
	token, err := GenerateAuthorityJoinToken([]byte("read-token-test-secret"), identity,
		custodianURL, custodianURL, "read-token-project", projectID, "/", "rw", recipient,
		time.Now().Add(time.Hour), "", 0)
	if err != nil {
		t.Fatalf("GenerateAuthorityJoinToken: %v", err)
	}
	return token
}

func bootReadTokenRig(t *testing.T) *readTokenRig {
	t.Helper()
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser("read_token_owner", "pw", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	project, err := srv.database.CreateProject("read-token-project", "", dir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("read-token-fixture-content")
	if err := os.WriteFile(filepath.Join(dir, "clip.mov"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	// The second tree exists but has NO owner-DID binding: it is used both as
	// the cross-project IDOR target and as the unbound-project case.
	other, err := srv.database.CreateProject("read-token-other", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other.StoragePath, "secret.mov"), []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetHostedProjectOwnerDID(project.ID, identity.UserID); err != nil {
		t.Fatal(err)
	}

	basic, err := srv.database.CreateUser(readTokenSyncUser, readTokenSyncPass, "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddProjectMember(project.ID, basic.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	return &readTokenRig{
		srv:       srv,
		ts:        ts,
		identity:  identity,
		token:     mintReadToken(t, identity, project.ID, readTokenRecipient, ts.URL),
		projectID: project.ID,
		otherID:   other.ID,
		fileBytes: content,
	}
}

func (r *readTokenRig) request(t *testing.T, method, path string, body io.Reader, auth func(*http.Request)) (int, string, http.Header) {
	t.Helper()
	req, err := http.NewRequest(method, r.ts.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if auth != nil {
		auth(req)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(data), resp.Header
}

func bearer(token string) func(*http.Request) {
	return func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+token) }
}

func readTokenBasicAuth() func(*http.Request) {
	return func(req *http.Request) { req.SetBasicAuth(readTokenSyncUser, readTokenSyncPass) }
}

func (r *readTokenRig) pullBody(projectID int64) io.Reader {
	body, _ := json.Marshal(map[string]interface{}{"project_id": projectID, "since": ""})
	return strings.NewReader(string(body))
}

func TestReadTokenAuthReadOnlyRoutes(t *testing.T) {
	r := bootReadTokenRig(t)

	status, body, _ := r.request(t, http.MethodPost, "/api/sync/pull", r.pullBody(r.projectID), bearer(r.token))
	if status != http.StatusOK {
		t.Fatalf("token pull = %d: %s", status, body)
	}
	var pulled struct {
		ProjectName string `json:"project_name"`
		Manifest    string `json:"manifest"`
	}
	if err := json.Unmarshal([]byte(body), &pulled); err != nil {
		t.Fatalf("decode pull: %v (%s)", err, body)
	}
	if pulled.ProjectName != "read-token-project" || !strings.Contains(pulled.Manifest, "clip.mov") {
		t.Fatalf("pull did not serve the granted tree: %s", body)
	}

	status, body, headers := r.request(t, http.MethodGet,
		"/api/sync/manifest?project_id="+itoaTestInt64(r.projectID), nil, bearer(r.token))
	if status != http.StatusOK || !strings.Contains(body, "clip.mov") || headers.Get("ETag") == "" {
		t.Fatalf("token manifest = %d (%s), etag %q", status, body, headers.Get("ETag"))
	}

	status, body, _ = r.request(t, http.MethodGet,
		"/api/sync/file?project_id="+itoaTestInt64(r.projectID)+"&path=clip.mov", nil, bearer(r.token))
	if status != http.StatusOK || body != string(r.fileBytes) {
		t.Fatalf("token file = %d: %q", status, body)
	}
}

func TestReadTokenAuthQueryFallbackAndPathguard(t *testing.T) {
	r := bootReadTokenRig(t)
	status, body, _ := r.request(t, http.MethodGet,
		"/api/sync/file?project_id="+itoaTestInt64(r.projectID)+"&path=clip.mov&invite_token="+r.token,
		nil, nil)
	if status != http.StatusOK || body != string(r.fileBytes) {
		t.Fatalf("query-token file = %d: %q", status, body)
	}

	// The token replaces the member lookup, NOT pathguard or root isolation.
	status, _, _ = r.request(t, http.MethodGet,
		"/api/sync/file?project_id="+itoaTestInt64(r.projectID)+"&path=sub/../../secret.mov",
		nil, bearer(r.token))
	if status != http.StatusForbidden {
		t.Fatalf("path traversal with token = %d, want 403", status)
	}
}

func TestReadTokenAuthCrossProjectForbidden(t *testing.T) {
	r := bootReadTokenRig(t)
	other := itoaTestInt64(r.otherID)
	routes := []struct {
		method string
		path   string
		body   io.Reader
	}{
		{http.MethodPost, "/api/sync/pull", r.pullBody(r.otherID)},
		{http.MethodGet, "/api/sync/manifest?project_id=" + other, nil},
		{http.MethodGet, "/api/sync/file?project_id=" + other + "&path=secret.mov", nil},
	}
	for _, tc := range routes {
		status, body, _ := r.request(t, tc.method, tc.path, tc.body, bearer(r.token))
		if status != http.StatusForbidden || !strings.Contains(body, "el token solo autoriza este proyecto") {
			t.Errorf("%s %s = %d: %s; want 403 Spanish scope error", tc.method, tc.path, status, body)
		}
	}
}

func TestReadTokenAuthCorroboratesOwnerBinding(t *testing.T) {
	r := bootReadTokenRig(t)

	// A foreign key can sign a syntactically valid token naming itself as the
	// issuer. Without the stored owner-DID check it would read the project.
	foreign, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	foreignToken := mintReadToken(t, foreign, r.projectID, readTokenRecipient, r.ts.URL)
	status, body, _ := r.request(t, http.MethodPost, "/api/sync/pull", r.pullBody(r.projectID), bearer(foreignToken))
	if status != http.StatusUnauthorized || !strings.Contains(body, "token de invitación inválido") {
		t.Fatalf("foreign issuer pull = %d: %s; want 401", status, body)
	}

	// A correctly signed token for a project with no owner binding is not a
	// grant either — fail closed rather than trusting the self-issued `iss`.
	unboundToken := mintReadToken(t, r.identity, r.otherID, readTokenRecipient, r.ts.URL)
	status, body, _ = r.request(t, http.MethodGet,
		"/api/sync/manifest?project_id="+itoaTestInt64(r.otherID), nil, bearer(unboundToken))
	if status != http.StatusUnauthorized || !strings.Contains(body, "token de invitación inválido") {
		t.Fatalf("unbound project manifest = %d: %s; want 401", status, body)
	}

	// A token with no addressed recipient is not a grant.
	payload := JoinTokenPayload{
		ServerURL: r.ts.URL, ProjectID: r.projectID, ProjectName: "read-token-project",
		FolderPath: "/", Access: "rw", ExpiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		Issuer: r.identity.UserID,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(r.identity.PrivateKey, raw)
	noAudience := base64.RawURLEncoding.EncodeToString(raw) + ".hmac." +
		base64.RawURLEncoding.EncodeToString(sig)
	status, body, _ = r.request(t, http.MethodGet,
		"/api/sync/manifest?project_id="+itoaTestInt64(r.projectID), nil, bearer(noAudience))
	if status != http.StatusUnauthorized || !strings.Contains(body, "token de invitación inválido") {
		t.Fatalf("token without audience = %d: %s; want 401", status, body)
	}
}

func TestReadTokenAuthRejectsLegacyAndMalformedTokens(t *testing.T) {
	r := bootReadTokenRig(t)
	legacy, err := GenerateJoinToken([]byte("read-token-test-secret"), r.ts.URL, "read-token-project",
		r.projectID, "/", "rw", time.Now().Add(time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"garbage", legacy} {
		status, body, _ := r.request(t, http.MethodPost, "/api/sync/pull", r.pullBody(r.projectID), bearer(token))
		if status != http.StatusUnauthorized || !strings.Contains(body, "token de invitación inválido") {
			t.Errorf("token %q = %d: %s; want 401 Spanish error", token, status, body)
		}
	}
}

func TestReadTokenAuthWriteRoutesRejectToken(t *testing.T) {
	r := bootReadTokenRig(t)
	// B+C: /api/sync/push now accepts the token as a write grant; the remaining
	// write/approve routes stay behind the unchanged syncAuth/gate. A token can
	// submit a change but never approve one (INV-01).
	routes := []struct {
		method string
		path   string
		body   io.Reader
	}{
		{http.MethodPost, "/api/sync/push-to-server", strings.NewReader("{}")},
		{http.MethodPost, "/api/sync/upload/init", strings.NewReader("{}")},
		{http.MethodPost, "/api/sync/decide", strings.NewReader("{}")},
		{http.MethodPost, "/api/sync/review", strings.NewReader("{}")},
	}
	for _, tc := range routes {
		status, _, _ := r.request(t, tc.method, tc.path, tc.body, bearer(r.token))
		if status != http.StatusUnauthorized {
			t.Errorf("%s %s with token = %d, want 401", tc.method, tc.path, status)
		}
	}
}

func TestReadTokenAuthBasicAuthUnchanged(t *testing.T) {
	r := bootReadTokenRig(t)
	status, body, _ := r.request(t, http.MethodPost, "/api/sync/pull", r.pullBody(r.projectID), readTokenBasicAuth())
	if status != http.StatusOK || !strings.Contains(body, "clip.mov") {
		t.Fatalf("Basic Auth pull = %d: %s", status, body)
	}
	status, body, _ = r.request(t, http.MethodGet,
		"/api/sync/manifest?project_id="+itoaTestInt64(r.projectID), nil, readTokenBasicAuth())
	if status != http.StatusOK || !strings.Contains(body, "clip.mov") {
		t.Fatalf("Basic Auth manifest = %d: %s", status, body)
	}
	status, _, _ = r.request(t, http.MethodGet,
		"/api/sync/file?project_id="+itoaTestInt64(r.projectID)+"&path=clip.mov", nil, readTokenBasicAuth())
	if status != http.StatusOK {
		t.Fatalf("Basic Auth file = %d", status)
	}

	// A valid Basic Auth user who is not a member keeps the old 403.
	stranger, err := r.srv.database.CreateUser("read_token_stranger", "pw", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	status, _, _ = r.request(t, http.MethodPost, "/api/sync/pull", r.pullBody(r.projectID),
		func(req *http.Request) { req.SetBasicAuth(stranger.Username, "pw") })
	if status != http.StatusForbidden {
		t.Fatalf("Basic Auth non-member pull = %d, want 403", status)
	}
	// No credential at all still yields syncAuth's 401.
	status, _, _ = r.request(t, http.MethodPost, "/api/sync/pull", r.pullBody(r.projectID), nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous pull = %d, want 401", status)
	}
}

func TestReadTokenAuthContextHelpers(t *testing.T) {
	database := bootReadinessServer(t).database
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	projectID := int64(77)
	if err := database.SetHostedProjectOwnerDID(projectID, identity.UserID); err != nil {
		t.Fatal(err)
	}
	token := mintReadToken(t, identity, projectID, readTokenRecipient, "http://127.0.0.1")
	fallback := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTeapot)
		})
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := GetTokenProject(r); got != projectID {
			t.Errorf("GetTokenProject = %d, want %d", got, projectID)
		}
		if got := GetTokenUser(r); got != readTokenRecipient {
			t.Errorf("GetTokenUser = %q, want %q", got, readTokenRecipient)
		}
		w.WriteHeader(http.StatusOK)
	})
	handler := ReadTokenAuth(database, fallback)(next)

	req := httptest.NewRequest(http.MethodGet, "/api/sync/manifest", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("token middleware = %d: %s", rec.Code, rec.Body.String())
	}

	// Basic Auth / anonymous requests reach the fallback untouched.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sync/manifest", nil))
	if rec.Code != http.StatusTeapot {
		t.Fatalf("fallback was not called verbatim: %d", rec.Code)
	}
}

func itoaTestInt64(v int64) string {
	return strconv.FormatInt(v, 10)
}
