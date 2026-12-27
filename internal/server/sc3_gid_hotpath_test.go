package server

// SC3 Task 1: on a custodian holding a LOCAL project whose integer id
// collides with a hosted project's integer id, gid-bearing sync/upload
// requests must read and write ONLY the hosted tree named by the gid;
// unknown/mismatched gids fail closed with the local tree untouched; and
// legacy no-gid requests keep the exact local-first resolution. Every
// request goes through the real registerRoutes mux and real auth (Basic
// sync credentials and authority-signed Bearer tokens).

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
	"espejosync/internal/sync"
)

type sc3GidRig struct {
	srv         *Server
	ts          *httptest.Server
	projectID   int64 // shared int: local project id == hosted rp.ProjectID
	localGID    string
	hostedGID   string
	unknownGID  string
	localDir    string
	hostedDir   string
	collabUser  string
	collabPass  string
	collabID    int64
	ownerDID    string
	collabDID   string
	ownerIdent  *crypto.Identity
	collabToken string // token carrying hostedGID
}

const sc3CollabUser = "sc3_collab"
const sc3CollabPass = "sc3-pass"

func bootSc3GidRig(t *testing.T) *sc3GidRig {
	t.Helper()
	srv := bootReadinessServer(t)

	ownerIdent, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	collabIdent, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}

	// Local homonym project (the tree gid-bearing requests must never touch).
	localDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(localDir, "clip.mov"), []byte("LOCAL-TREE"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "local-only.txt"), []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}

	localOwner, err := srv.database.CreateUser("sc3_local_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	localProj, err := srv.database.CreateProject("sc3-local", "", localDir, localOwner.ID)
	if err != nil {
		t.Fatal(err)
	}
	localGID, err := srv.database.GlobalIDForProject(localProj.ID)
	if err != nil || strings.TrimSpace(localGID) == "" {
		t.Fatalf("local global id = %q err=%v", localGID, err)
	}

	// Hosted tree: a remote_projects row with the SAME integer ProjectID
	// but a different gid and a distinct LocalPath.
	hostedDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(hostedDir, "clip.mov"), []byte("HOSTED-TREE"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostedDir, "hosted-only.txt"), []byte("hosted"), 0o644); err != nil {
		t.Fatal(err)
	}
	hostedGID := db.GenerateGlobalProjectID()
	if err := srv.database.AddRemoteProject("http://custodio.test", "sc3-hosted", localProj.ID, "/", "rw", "hosted_sc3", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := srv.database.GetRemoteProjectByGlobalID(hostedGID)
	if err != nil && rp == nil {
		// AddRemoteProject pre-fills gid from the local project; set ours on
		// the newest row for this int.
		var rpID int64
		if qerr := srv.database.QueryRow(`SELECT id FROM remote_projects WHERE project_id = ? ORDER BY id DESC LIMIT 1`, localProj.ID).Scan(&rpID); qerr != nil {
			t.Fatal(qerr)
		}
		if err := srv.database.SetRemoteProjectGlobalID(rpID, hostedGID); err != nil {
			t.Fatal(err)
		}
		rp, err = srv.database.GetRemoteProjectByID(rpID)
		if err != nil {
			t.Fatal(err)
		}
	}
	if rp == nil || rp.GlobalProjectID != hostedGID {
		if err := srv.database.SetRemoteProjectGlobalID(int64(rp.ID), hostedGID); err != nil {
			t.Fatal(err)
		}
	}
	if err := srv.database.UpdateRemoteProjectLocalPath(int64(rp.ID), hostedDir); err != nil {
		t.Fatal(err)
	}

	collab, err := srv.database.CreateUser(sc3CollabUser, sc3CollabPass, "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srv.database.CreateUser("hosted_sc3", "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	// Local rw membership (legacy path + hosted Basic gate memberFor leg).
	if err := srv.database.AddProjectMember(localProj.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	// Remote approved memberships for the hosted gate / token fence.
	if err := srv.database.AddRemoteProjectMember(localProj.ID, nil, sc3CollabUser, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProjectMember(localProj.ID, nil, collabIdent.UserID, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProjectMember(localProj.ID, nil, ownerIdent.UserID, "owner", "approved"); err != nil {
		t.Fatal(err)
	}
	// Owner binding exists ONLY under the global key: a gid-carrying token
	// must bind through GetHostedProjectOwnerDIDGlobal, never the int key.
	if err := srv.database.SetHostedProjectOwnerDIDGlobal(hostedGID, ownerIdent.UserID); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	rig := &sc3GidRig{
		srv:        srv,
		ts:         ts,
		projectID:  localProj.ID,
		localGID:   localGID,
		hostedGID:  hostedGID,
		unknownGID: db.GenerateGlobalProjectID(),
		localDir:   localDir,
		hostedDir:  hostedDir,
		collabUser: sc3CollabUser,
		collabPass: sc3CollabPass,
		collabID:   collab.ID,
		ownerDID:   ownerIdent.UserID,
		collabDID:  collabIdent.UserID,
		ownerIdent: ownerIdent,
	}
	rig.collabToken = rig.mintToken(t, collabIdent.UserID, hostedGID)
	return rig
}

// mintToken signs a collaborator token for the shared int id carrying gid.
func (rig *sc3GidRig) mintToken(t *testing.T, recipientDID, gid string) string {
	t.Helper()
	tok, err := GenerateAuthorityJoinTokenForCustodian(
		[]byte("sc3-test-secret"), rig.ownerIdent,
		rig.ts.URL, rig.ts.URL, "", 0,
		"sc3-hosted", rig.projectID, "/", "rw", recipientDID,
		time.Now().Add(time.Hour), "", gid)
	if err != nil {
		t.Fatalf("mint token: %v", err)
	}
	return tok
}

func (rig *sc3GidRig) doBasic(t *testing.T, method, path string, body io.Reader, contentType string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, rig.ts.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.SetBasicAuth(rig.collabUser, rig.collabPass)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

func (rig *sc3GidRig) doToken(t *testing.T, method, path string, body io.Reader, contentType, token string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, rig.ts.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

func (rig *sc3GidRig) pushBody(t *testing.T, gid, path, content string) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("project_id", strconv.FormatInt(rig.projectID, 10))
	if gid != "" {
		_ = mw.WriteField("global_project_id", gid)
	}
	_ = mw.WriteField("instance_id", "inst-sc3")
	_ = mw.WriteField("instance_name", "SC3")
	ops, _ := json.Marshal([]sync.Op{{Type: "upload", Path: path, Size: int64(len(content))}})
	_ = mw.WriteField("ops", string(ops))
	manifest := sync.Manifest{path: {Hash: "sc3hash", Size: int64(len(content)), MTime: 1}}
	_ = mw.WriteField("manifest", manifest.Marshal())
	part, err := mw.CreateFormFile(path, path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte(content))
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

func (rig *sc3GidRig) pullBody(gid string) string {
	payload := map[string]interface{}{
		"project_id": rig.projectID,
		"since":      "",
	}
	if gid != "" {
		payload["global_project_id"] = gid
	}
	b, _ := json.Marshal(payload)
	return string(b)
}

func (rig *sc3GidRig) pendingByPath(t *testing.T, path string) *db.PendingChange {
	t.Helper()
	changes, err := rig.srv.database.GetPendingChanges(rig.projectID)
	if err != nil {
		t.Fatal(err)
	}
	for i := range changes {
		if changes[i].TargetPath == path {
			return &changes[i]
		}
	}
	return nil
}

// stagedUnder reports whether the change's staged bytes resolve under the
// given project tree (and returns their content when they do).
func (rig *sc3GidRig) stagedContent(t *testing.T, change *db.PendingChange, projectDir string) (string, bool) {
	t.Helper()
	p, err := stagedFile(rig.projectID, projectDir, rig.srv.config.Storage.RootPath, rig.srv.config.TempDir, change.UserID, change.TargetPath, change.StagedKey)
	if err != nil {
		return "", false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", false
	}
	return string(b), true
}

func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		b, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		out[rel] = fmt.Sprintf("%x:%d", sha256.Sum256(b), len(b))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSc3GidPushPullManifestFileHitHostedTree(t *testing.T) {
	rig := bootSc3GidRig(t)

	// Push with gid parks against the hosted tree only.
	body, ct := rig.pushBody(t, rig.hostedGID, "pushed.txt", "HOSTED-PUSH")
	status, respBody := rig.doBasic(t, http.MethodPost, "/api/sync/push", body, ct)
	if status != http.StatusOK {
		t.Fatalf("hosted gid push = %d: %s", status, respBody)
	}
	change := rig.pendingByPath(t, "pushed.txt")
	if change == nil {
		t.Fatal("hosted gid push parked no change")
	}
	if got, ok := rig.stagedContent(t, change, rig.hostedDir); !ok || got != "HOSTED-PUSH" {
		t.Fatalf("push staged under hosted tree = %q ok=%v, want HOSTED-PUSH", got, ok)
	}
	if _, ok := rig.stagedContent(t, change, rig.localDir); ok {
		t.Fatal("hosted gid push staged bytes under the LOCAL homonym tree")
	}
	// Local canonical tree untouched; parked change not applied anywhere.
	if b, err := os.ReadFile(filepath.Join(rig.localDir, "clip.mov")); err != nil || string(b) != "LOCAL-TREE" {
		t.Fatalf("local tree clip.mov = %q err=%v", b, err)
	}
	if _, err := os.Stat(filepath.Join(rig.localDir, "pushed.txt")); !os.IsNotExist(err) {
		t.Fatal("pushed.txt appeared in the local canonical tree")
	}
	if _, err := os.Stat(filepath.Join(rig.hostedDir, "pushed.txt")); !os.IsNotExist(err) {
		t.Fatal("parked push must not touch the hosted canonical tree yet (INV-04)")
	}

	// Pull + manifest with gid serve the hosted file set.
	status, respBody = rig.doBasic(t, http.MethodPost, "/api/sync/pull", strings.NewReader(rig.pullBody(rig.hostedGID)), "application/json")
	if status != http.StatusOK {
		t.Fatalf("hosted gid pull = %d: %s", status, respBody)
	}
	if !strings.Contains(respBody, "hosted-only.txt") || strings.Contains(respBody, "local-only.txt") {
		t.Fatalf("hosted gid pull served the wrong tree: %s", respBody)
	}

	mURL := "/api/sync/manifest?project_id=" + strconv.FormatInt(rig.projectID, 10) + "&global_project_id=" + url.QueryEscape(rig.hostedGID)
	status, respBody = rig.doBasic(t, http.MethodGet, mURL, nil, "")
	if status != http.StatusOK {
		t.Fatalf("hosted gid manifest = %d: %s", status, respBody)
	}
	if !strings.Contains(respBody, "hosted-only.txt") || strings.Contains(respBody, "local-only.txt") {
		t.Fatalf("hosted gid manifest served the wrong tree: %s", respBody)
	}

	// Manifest caches read back distinct: hosted bytes under the gid key,
	// nothing hosted leaked into the int key.
	hostedCache, err := rig.srv.database.GetProjectManifestCache(rig.projectID, rig.hostedGID)
	if err != nil || !strings.Contains(hostedCache, "hosted-only.txt") {
		t.Fatalf("gid-keyed manifest cache = %q err=%v, want hosted set", hostedCache, err)
	}
	intCache, _ := rig.srv.database.GetProjectManifestCache(rig.projectID)
	if strings.Contains(intCache, "hosted-only.txt") {
		t.Fatalf("hosted manifest poisoned the int-keyed cache: %s", intCache)
	}

	// File download with gid returns hosted bytes.
	fURL := "/api/sync/file?project_id=" + strconv.FormatInt(rig.projectID, 10) + "&path=clip.mov&global_project_id=" + url.QueryEscape(rig.hostedGID)
	status, respBody = rig.doBasic(t, http.MethodGet, fURL, nil, "")
	if status != http.StatusOK || respBody != "HOSTED-TREE" {
		t.Fatalf("hosted gid file = %d %q, want HOSTED-TREE", status, respBody)
	}

	// Chunk-init with gid creates its blob under the hosted tree.
	content := []byte("chunked-hosted")
	sum := sha256.Sum256(content)
	initPayload, _ := json.Marshal(map[string]interface{}{
		"project_id":        rig.projectID,
		"global_project_id": rig.hostedGID,
		"path":              "chunked.bin",
		"size":              len(content),
		"sha256":            hex.EncodeToString(sum[:]),
	})
	status, respBody = rig.doBasic(t, http.MethodPost, "/api/sync/upload/init", bytes.NewReader(initPayload), "application/json")
	if status != http.StatusOK {
		t.Fatalf("hosted gid chunk-init = %d: %s", status, respBody)
	}
	hostedBlobs, _ := filepath.Glob(filepath.Join(rig.hostedDir, ".espejosync", "uploads", "*.blob"))
	localBlobs, _ := filepath.Glob(filepath.Join(rig.localDir, ".espejosync", "uploads", "*.blob"))
	if len(hostedBlobs) == 0 {
		t.Fatal("chunk-init blob missing under the hosted tree")
	}
	if len(localBlobs) != 0 {
		t.Fatalf("chunk-init blob leaked into the local homonym tree: %v", localBlobs)
	}
}

func TestSc3GidUnknownFailsClosedLocalUntouched(t *testing.T) {
	rig := bootSc3GidRig(t)
	before := snapshotTree(t, rig.localDir)
	hostedBefore := snapshotTree(t, rig.hostedDir)

	// Push with an unknown gid -> 404, nothing parked.
	body, ct := rig.pushBody(t, rig.unknownGID, "evil.txt", "EVIL")
	status, respBody := rig.doBasic(t, http.MethodPost, "/api/sync/push", body, ct)
	if status != http.StatusNotFound {
		t.Fatalf("unknown gid push = %d: %s, want 404", status, respBody)
	}
	if rig.pendingByPath(t, "evil.txt") != nil {
		t.Fatal("unknown gid push parked a change")
	}

	// Pull / manifest / file with unknown gid -> 404.
	status, _ = rig.doBasic(t, http.MethodPost, "/api/sync/pull", strings.NewReader(rig.pullBody(rig.unknownGID)), "application/json")
	if status != http.StatusNotFound {
		t.Fatalf("unknown gid pull = %d, want 404", status)
	}
	mURL := "/api/sync/manifest?project_id=" + strconv.FormatInt(rig.projectID, 10) + "&global_project_id=" + url.QueryEscape(rig.unknownGID)
	status, _ = rig.doBasic(t, http.MethodGet, mURL, nil, "")
	if status != http.StatusNotFound {
		t.Fatalf("unknown gid manifest = %d, want 404", status)
	}
	fURL := "/api/sync/file?project_id=" + strconv.FormatInt(rig.projectID, 10) + "&path=clip.mov&global_project_id=" + url.QueryEscape(rig.unknownGID)
	status, _ = rig.doBasic(t, http.MethodGet, fURL, nil, "")
	if status != http.StatusNotFound {
		t.Fatalf("unknown gid file = %d, want 404", status)
	}

	// Chunk-init with unknown gid -> 404.
	sum := sha256.Sum256([]byte("x"))
	initPayload, _ := json.Marshal(map[string]interface{}{
		"project_id":        rig.projectID,
		"global_project_id": rig.unknownGID,
		"path":              "evil.bin",
		"size":              1,
		"sha256":            hex.EncodeToString(sum[:]),
	})
	status, _ = rig.doBasic(t, http.MethodPost, "/api/sync/upload/init", bytes.NewReader(initPayload), "application/json")
	if status != http.StatusNotFound {
		t.Fatalf("unknown gid chunk-init = %d, want 404", status)
	}

	// Both trees byte-identical afterwards (INV-16).
	after := snapshotTree(t, rig.localDir)
	if len(after) != len(before) {
		t.Fatalf("local tree changed under unknown gid: before=%v after=%v", before, after)
	}
	for k, v := range before {
		if after[k] != v {
			t.Fatalf("local tree file %s changed under unknown gid", k)
		}
	}
	hostedAfter := snapshotTree(t, rig.hostedDir)
	if len(hostedAfter) != len(hostedBefore) {
		t.Fatalf("hosted tree changed under unknown gid: before=%v after=%v", hostedBefore, hostedAfter)
	}
}

func TestSc3GidLegacyNoGidStillResolvesLocal(t *testing.T) {
	rig := bootSc3GidRig(t)

	// Pull without gid serves the local tree exactly as before.
	status, respBody := rig.doBasic(t, http.MethodPost, "/api/sync/pull", strings.NewReader(rig.pullBody("")), "application/json")
	if status != http.StatusOK {
		t.Fatalf("legacy pull = %d: %s", status, respBody)
	}
	if !strings.Contains(respBody, "local-only.txt") || strings.Contains(respBody, "hosted-only.txt") {
		t.Fatalf("legacy pull served the wrong tree: %s", respBody)
	}

	// File without gid returns local bytes.
	fURL := "/api/sync/file?project_id=" + strconv.FormatInt(rig.projectID, 10) + "&path=clip.mov"
	status, respBody = rig.doBasic(t, http.MethodGet, fURL, nil, "")
	if status != http.StatusOK || respBody != "LOCAL-TREE" {
		t.Fatalf("legacy file = %d %q, want LOCAL-TREE", status, respBody)
	}

	// Push without gid parks against the local project.
	body, ct := rig.pushBody(t, "", "legacy.txt", "LEGACY-PUSH")
	status, respBody = rig.doBasic(t, http.MethodPost, "/api/sync/push", body, ct)
	if status != http.StatusOK {
		t.Fatalf("legacy push = %d: %s", status, respBody)
	}
	change := rig.pendingByPath(t, "legacy.txt")
	if change == nil {
		t.Fatal("legacy push parked no change")
	}
	if got, ok := rig.stagedContent(t, change, rig.localDir); !ok || got != "LEGACY-PUSH" {
		t.Fatalf("legacy push staged under local tree = %q ok=%v, want LEGACY-PUSH", got, ok)
	}
	if _, ok := rig.stagedContent(t, change, rig.hostedDir); ok {
		t.Fatal("legacy push staged bytes under the hosted tree")
	}

	// The legacy manifest call writes the int-keyed cache with the local set.
	mURL := "/api/sync/manifest?project_id=" + strconv.FormatInt(rig.projectID, 10)
	status, respBody = rig.doBasic(t, http.MethodGet, mURL, nil, "")
	if status != http.StatusOK || !strings.Contains(respBody, "local-only.txt") {
		t.Fatalf("legacy manifest = %d: %s", status, respBody)
	}
	intCache, err := rig.srv.database.GetProjectManifestCache(rig.projectID)
	if err != nil || !strings.Contains(intCache, "local-only.txt") || strings.Contains(intCache, "hosted-only.txt") {
		t.Fatalf("int-keyed manifest cache = %q err=%v, want local set only", intCache, err)
	}
}

func TestSc3GidTokenMismatch403AndGlobalBinding(t *testing.T) {
	rig := bootSc3GidRig(t)

	// Token carrying hostedGID presented with a different request gid -> 403
	// before any tree access.
	status, respBody := rig.doToken(t, http.MethodPost, "/api/sync/pull", strings.NewReader(rig.pullBody(rig.unknownGID)), "application/json", rig.collabToken)
	if status != http.StatusForbidden {
		t.Fatalf("token gid mismatch pull = %d: %s, want 403", status, respBody)
	}

	// Same pull with the matching gid succeeds: the middleware bound the
	// owner through the global key only (rig sets no int binding).
	status, respBody = rig.doToken(t, http.MethodPost, "/api/sync/pull", strings.NewReader(rig.pullBody(rig.hostedGID)), "application/json", rig.collabToken)
	if status != http.StatusOK {
		t.Fatalf("token gid pull = %d: %s, want 200 via global owner binding", status, respBody)
	}
	if !strings.Contains(respBody, "hosted-only.txt") || strings.Contains(respBody, "local-only.txt") {
		t.Fatalf("token gid pull served the wrong tree: %s", respBody)
	}

	// Token push with mismatched request gid -> 403 and nothing parked.
	body, ct := rig.pushBody(t, rig.unknownGID, "tok-evil.txt", "EVIL")
	status, respBody = rig.doToken(t, http.MethodPost, "/api/sync/push", body, ct, rig.collabToken)
	if status != http.StatusForbidden {
		t.Fatalf("token gid mismatch push = %d: %s, want 403", status, respBody)
	}
	if rig.pendingByPath(t, "tok-evil.txt") != nil {
		t.Fatal("token gid mismatch push parked a change")
	}
}
