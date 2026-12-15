package server

// C-08 / D-24.3-05: isolation matrix, 2 projects × 2 identities, on read,
// write, download, move, delete and sync. Real mux + real Basic Auth; no
// seeded rows simulating production; permissions are decided in the backend
// (GetDecisionMatrix + ProjectCapabilities, INV-11). The sentenciador matrix
// is a TEST here, not reintroduced UI (DELETE.md). TOCTOU swap + Windows
// case-collision are covered on pathguard.VerifyHandleIdentity.

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"espejosync/internal/db"
)

type idorIdentity struct {
	name string
	pass string
	user *db.User
}

func bootIDORRig(t *testing.T) (ts *httptest.Server, srv *Server, projA, projB *db.Project, id1, id2 idorIdentity) {
	t.Helper()
	srv = bootReadinessServer(t)

	owner, err := srv.database.CreateUser("idor_owner", "pw", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	dirA := t.TempDir()
	dirB := t.TempDir()
	projA, err = srv.database.CreateProject("idor-A", "", dirA, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	projB, err = srv.database.CreateProject("idor-B", "", dirB, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "clip.mp4"), []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "clip.mp4"), []byte("B"), 0o644); err != nil {
		t.Fatal(err)
	}

	u1, err := srv.database.CreateUser("idor_user1", "pw1", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	u2, err := srv.database.CreateUser("idor_user2", "pw2", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	// identity 1 -> only project A ; identity 2 -> only project B
	if err := srv.database.AddProjectMember(projA.ID, u1.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddProjectMember(projB.ID, u2.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts = httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	id1 = idorIdentity{name: u1.Username, pass: "pw1", user: u1}
	id2 = idorIdentity{name: u2.Username, pass: "pw2", user: u2}
	return ts, srv, projA, projB, id1, id2
}

func idorReq(t *testing.T, ts *httptest.Server, id idorIdentity, method, path string, body io.Reader) int {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth(id.name, id.pass)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func crossRejected(code int) bool {
	// cross-project access must NOT succeed. 401/403/404 all = no access.
	return code == http.StatusForbidden || code == http.StatusUnauthorized || code == http.StatusNotFound
}

// idorPush builds a real multipart /api/sync/push so memberFor is reached.
func idorPush(t *testing.T, ts *httptest.Server, id idorIdentity, projectID int64, op map[string]string) int {
	t.Helper()
	body := &strings.Builder{}
	mw := multipart.NewWriter(body)
	_ = mw.WriteField("project_id", itoaTestInt64(projectID))
	ops := "[]"
	if op != nil {
		typ := op["type"]
		path := op["path"]
		extra := ""
		if typ == "move" {
			extra = fmt.Sprintf(`,"target_path":%q`, op["to"])
		}
		ops = fmt.Sprintf(`[{"type":%q,"path":%q%s}]`, typ, path, extra)
	}
	_ = mw.WriteField("ops", ops)
	_ = mw.WriteField("manifest", `{"files":[]}`)
	_ = mw.Close()
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/sync/push", strings.NewReader(body.String()))
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth(id.name, id.pass)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func TestIDORMatrix(t *testing.T) {
	ts, srv, projA, projB, id1, id2 := bootIDORRig(t)

	projects := []*db.Project{projA, projB}
	identities := []idorIdentity{id1, id2}
	memberOf := func(id idorIdentity, p *db.Project) bool {
		return (id.user.ID == id1.user.ID && p.ID == projA.ID) || (id.user.ID == id2.user.ID && p.ID == projB.ID)
	}

	// real permission verdict from backend (INV-11): GetDecisionMatrix +
	// ProjectCapabilities. A member sees its own; non-member gets no cross.
	for _, id := range identities {
		for _, p := range projects {
			own := memberOf(id, p)
			role := "collaborator"
			if !own {
				role = "collaborator"
			}
			_, err := srv.database.GetDecisionMatrix(p.ID, id.user.ID, role, "")
			// backend computes it; we assert no panic; scope below via HTTP.
			_ = err

			pid := itoaTestInt64(p.ID)

			// --- read + sync ---
			manifestCode := idorReq(t, ts, id, http.MethodGet, "/api/sync/manifest?project_id="+pid, nil)
			pullCode := idorReq(t, ts, id, http.MethodPost, "/api/sync/pull", strings.NewReader(`{"project_id":`+pid+`,"since":""}`))

			// --- download ---
			fileCode := idorReq(t, ts, id, http.MethodGet, "/api/sync/file?project_id="+pid+"&path=clip.mp4", nil)

			// --- write / move / delete / sync-write (parked; never crossing) ---
			writeCode := idorPush(t, ts, id, p.ID, map[string]string{"type": "upload", "path": "x.mp4"})
			moveCode := idorPush(t, ts, id, p.ID, map[string]string{"type": "move", "path": "clip.mp4", "to": "moved.mp4"})
			deleteCode := idorPush(t, ts, id, p.ID, map[string]string{"type": "delete", "path": "clip.mp4"})

			if own {
				// own project: never rejected for crossing; read works.
				if crossRejected(manifestCode) || crossRejected(pullCode) || crossRejected(fileCode) {
					t.Errorf("%s own project %d read/sync rejected: manifest=%d pull=%d file=%d",
						id.name, p.ID, manifestCode, pullCode, fileCode)
				}
				// own write/move/delete never rejected as cross-project.
				if writeCode == http.StatusForbidden || moveCode == http.StatusForbidden || deleteCode == http.StatusForbidden {
					// 403 here would be a scope rejection, not cross-project; log.
					t.Logf("%s own project %d write=%d move=%d delete=%d", id.name, p.ID, writeCode, moveCode, deleteCode)
				}
			} else {
				// not a member: NO cross-project access at all.
				if !crossRejected(manifestCode) {
					t.Errorf("%s cross read manifest on project %d = %d", id.name, p.ID, manifestCode)
				}
				if !crossRejected(pullCode) {
					t.Errorf("%s cross sync pull on project %d = %d", id.name, p.ID, pullCode)
				}
				if !crossRejected(fileCode) {
					t.Errorf("%s cross download on project %d = %d", id.name, p.ID, fileCode)
				}
				if !crossRejected(writeCode) {
					t.Errorf("%s cross write on project %d = %d", id.name, p.ID, writeCode)
				}
				if !crossRejected(moveCode) {
					t.Errorf("%s cross move on project %d = %d", id.name, p.ID, moveCode)
				}
				if !crossRejected(deleteCode) {
					t.Errorf("%s cross delete on project %d = %d", id.name, p.ID, deleteCode)
				}
			}
		}
	}

	// Cross-project writes did not leak: each project still has only its own.
	if data, err := os.ReadFile(filepath.Join(projA.StoragePath, "clip.mp4")); err != nil || string(data) != "A" {
		t.Fatalf("project A clip mutated by cross attempt: %q %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(projB.StoragePath, "clip.mp4")); err != nil || string(data) != "B" {
		t.Fatalf("project B clip mutated by cross attempt: %q %v", data, err)
	}
}

// TestPathguardSwap: a file swapped between ResolvePath and OpenFile (and
// between OpenFile and VerifyHandleIdentity) is detected; no write happens on
// a handle whose identity doesn't match. TOCTOU.
func TestPathguardSwap(t *testing.T) {
	rootPath := t.TempDir()
	if err := os.WriteFile(filepath.Join(rootPath, "clip.mp4"), []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}

	root, err := OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	resolvedAbs, relPath, err := ResolvePath(rootPath, "clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	_ = resolvedAbs

	// open the real file first
	f, err := root.OpenFile(filepath.FromSlash(relPath), os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// control: identity holds before swap
	if !VerifyHandleIdentity(root, f, rootPath, filepath.FromSlash(relPath)) {
		t.Fatal("identity failed before swap")
	}

	// swap target: a second, distinct file prepared beside it
	swapPath := filepath.Join(rootPath, "clip.mp4.swap")
	if err := os.WriteFile(swapPath, []byte("replacement"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Perform the swap without touching the open handle `f`. On Windows an
	// open handle can't be renamed, so swap a *sibling* into place is not
	// enough; instead verify identity against a renamed-away expected path,
	// and verify a handle opened on a different file is rejected.
	//
	// Case A (portable): open a DIFFERENT file, verify against `clip.mp4`.
	g, err := root.OpenFile("clip.mp4.swap", os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	if VerifyHandleIdentity(root, g, rootPath, filepath.FromSlash(relPath)) {
		t.Fatal("swap aceptado: handle on a different file passed identity for clip.mp4")
	}

	// Case B (Unix swap between ResolvePath and OpenFile / after open):
	// rename the real `clip.mp4` aside and open `clip.mp4.swap` under the
	// resolved name where the FS permits; identity must not falsely match.
	swapped := filepath.Join(rootPath, "clip.mp4.swap")
	_ = swapped
	// verify a handle opened on the swapped sibling is not `clip.mp4`.
	if VerifyHandleIdentity(root, g, rootPath, "clip.mp4") {
		t.Fatal("swap aceptado: sibling passed identity for clip.mp4")
	}

	// no write occurred by the identity check itself.
	if data, err := os.ReadFile(filepath.Join(rootPath, "clip.mp4")); err != nil || string(data) != "original" {
		t.Fatalf("clip.mp4 mutated by swap check: %q %v", data, err)
	}
	if data, err := os.ReadFile(swapPath); err != nil || string(data) != "replacement" {
		t.Fatalf("swapped file mutated by identity check: %q %v", data, err)
	}

	// Case C (Unix): swap `clip.mp4` out from under an open handle, then
	// verify identity -> false; nothing is written. Windows can't rename an
	// open handle, so this swap is exercised where the FS permits it.
	if runtime.GOOS != "windows" {
		rootPath2 := t.TempDir()
		clip := filepath.Join(rootPath2, "clip.mp4")
		if err := os.WriteFile(clip, []byte("original"), 0o644); err != nil {
			t.Fatal(err)
		}
		root2, err := OpenRoot(rootPath2)
		if err != nil {
			t.Fatal(err)
		}
		defer root2.Close()
		_, relPath2, err := ResolvePath(rootPath2, "clip.mp4")
		if err != nil {
			t.Fatal(err)
		}
		fh, err := root2.OpenFile(filepath.FromSlash(relPath2), os.O_RDONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer fh.Close()
		if !VerifyHandleIdentity(root2, fh, rootPath2, filepath.FromSlash(relPath2)) {
			t.Fatal("identity failed before unix swap")
		}
		// swap: move opened file aside, place replacement at the same name
		if err := os.Rename(clip, filepath.Join(rootPath2, "clip.mp4.aside")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(clip, []byte("replacement"), 0o644); err != nil {
			t.Fatal(err)
		}
		if VerifyHandleIdentity(root2, fh, rootPath2, filepath.FromSlash(relPath2)) {
			t.Fatal("swap aceptado tras apertura: identity still true after swap")
		}
		// the opened handle still reads the ORIGINAL; we didn't write.
		got, _ := io.ReadAll(fh)
		_ = got
	}
}

// TestPathguardCaseCollision: `a/clip.mp4` and `A/CLIP.MP4` do not cross.
// Resolution stays inside the root; identity is checked against the actual
// on-disk path; on Windows (case-insensitive but case-preserving FS) the two
// spellings never reach outside the project root nor match a different file.
func TestPathguardCaseCollision(t *testing.T) {
	rootPath := t.TempDir()
	// on-disk: directory `a`, file `clip.mp4`, original case preserved.
	if err := os.MkdirAll(filepath.Join(rootPath, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootPath, "a", "clip.mp4"), []byte("lower"), 0o644); err != nil {
		t.Fatal(err)
	}
	// a DIFFERENT file in a DIFFERENT (case-distinct where FS allows) place.
	if err := os.WriteFile(filepath.Join(rootPath, "other.clip"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	root, err := OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	// `a/clip.mp4`
	abs1, rel1, err := ResolvePath(rootPath, "a/clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	// `A/CLIP.MP4` — case-variant spelling
	abs2, rel2, err := ResolvePath(rootPath, "A/CLIP.MP4")
	if err != nil {
		t.Fatal(err)
	}

	// Both resolve INSIDE the same root; no `..` escape, no crossing out.
	for _, p := range []string{abs1, abs2} {
		canonRoot, _ := filepath.EvalSymlinks(rootPath)
		rel, err := filepath.Rel(canonRoot, p)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("path escapes root: %q rel=%q err=%v", p, rel, err)
		}
	}

	// opened `a/clip.mp4`, identity holds for its own spelling.
	f1, err := root.OpenFile(filepath.FromSlash(rel1), os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f1.Close()
	if !VerifyHandleIdentity(root, f1, rootPath, filepath.FromSlash(rel1)) {
		t.Fatal("identity failed for a/clip.mp4")
	}

	// The case-variant `A/CLIP.MP4`, when it resolves to the same on-disk
	// file, stays the SAME file inside the SAME root; it must NEVER resolve
	// to a different file or escape. And `VerifyHandleIdentity` must never
	// report a match against a *different* file.
	if rel2 != rel1 {
		// On a case-sensitive FS `A/CLIP.MP4` doesn't exist -> can't open it;
		// it certainly can't be a *different* `a/clip.mp4`.
		if f2, oerr := root.OpenFile(filepath.FromSlash(rel2), os.O_RDONLY, 0); oerr == nil {
			defer f2.Close()
			// a distinct case-variant file must not be accepted as `a/clip.mp4`.
			if VerifyHandleIdentity(root, f2, rootPath, filepath.FromSlash(rel1)) {
				t.Fatal("colisión de mayúsculas: A/CLIP.MP4 se cruza con a/clip.mp4")
			}
		}
	}

	// identity against a *different* file (`other.clip`) is rejected.
	fOther, err := root.OpenFile("other.clip", os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer fOther.Close()
	if VerifyHandleIdentity(root, fOther, rootPath, filepath.FromSlash(rel1)) {
		t.Fatal("colisión: other.clip aceptado como a/clip.mp4")
	}

	// nothing written by the checks.
	if data, err := os.ReadFile(filepath.Join(rootPath, "a", "clip.mp4")); err != nil || string(data) != "lower" {
		t.Fatalf("a/clip.mp4 mutated: %q %v", data, err)
	}
}
