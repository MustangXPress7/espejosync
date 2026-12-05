package server

// Per-extension rules are a project-level policy (D-07/D-08) applied inside
// the push handler. The decision helper is unit-tested, and the application is
// exercised through the real mux behind real Basic Auth so a 401/404 cannot
// hide. Rules live in the Proyecto, not in feature settings (INV-15).

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

func extRuleSha(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestExtensionRulesDecisionFallbackAndKinds(t *testing.T) {
	rules := map[string]string{
		".txt":  db.ExtensionRuleExclude,
		".mov":  db.ExtensionRulePersistent,
		".txt2": db.ExtensionRuleInclude,
	}

	if d := extensionRuleDecision("recurso", rules, "drop.txt"); !d.Skip || d.Persistent {
		t.Fatalf("exclude rule must drop the op: %+v", d)
	}
	if d := extensionRuleDecision("recurso", rules, "clip.mov"); !d.Persistent || d.PersistentKind != db.PersistentKindOrdinary {
		t.Fatalf("media rule must auto-apply the ordinary persistent kind: %+v", d)
	}
	if d := extensionRuleDecision("recurso", rules, "cut.prproj"); d.Skip || d.Persistent {
		t.Fatalf("no rule for .prproj must keep current behaviour: %+v", d)
	}
	if d := extensionRuleDecision("proyecto", map[string]string{".prproj": db.ExtensionRulePersistent}, "cut.prproj"); !d.Persistent || d.PersistentKind != db.PersistentKindProjectFile {
		t.Fatalf("project-file rule must reuse CategorizeExtension: %+v", d)
	}
	// 23.19-fix: `include` is the DB value behind the UI's «Proyecto». It must
	// force the project_file kind (before this fix the chip was a silent
	// no-op and looked decorative).
	if d := extensionRuleDecision("recurso", rules, "note.txt2"); d.Skip || !d.Persistent || d.PersistentKind != db.PersistentKindProjectFile {
		t.Fatalf("project rule must mark project_file: %+v", d)
	}
	// 23.19-10: the application-wide "Proyecto" rule must produce a durable
	// project_file mark; mapping it to `include` made it a silent no-op.
	if d := extensionRuleDecision("recurso", map[string]string{".mp4": extensionRuleProject}, "clip.mp4"); !d.Persistent || d.PersistentKind != db.PersistentKindProjectFile {
		t.Fatalf("global project rule must mark project_file: %+v", d)
	}
}

// TestParkedPushAppliesGlobalExtensionRules locks the offline-authority path:
// the custodian that parks a change_delta classifies its files with its own
// settings so the later pull can serve project_file_paths without the owner.
func TestParkedPushAppliesGlobalExtensionRules(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	// One global project rule, configured in the Nodo settings menu.
	if err := d.SetSetting(extensionRulesSettingKey, `{".mp4":"project"}`); err != nil {
		t.Fatal(err)
	}
	owner, err := d.CreateUser("parked_rules_owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("parked_rules", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	h := &InboxHandler{Database: d}
	projectID := proj.ID
	changes := []interface{}{
		map[string]interface{}{"path": "clips/toma.mp4"},
		map[string]interface{}{"path": "notas.txt"},
	}
	h.applyExtensionRulesToParkedChanges(projectID, `{}`, changes, owner.ID)

	persistent, err := d.ListPersistent(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(persistent) != 1 {
		t.Fatalf("persistent rows = %d, want 1: %+v", len(persistent), persistent)
	}
	if persistent[0].ResourcePath != "clips/toma.mp4" || persistent[0].Kind != db.PersistentKindProjectFile {
		t.Fatalf("mark = %+v, want clips/toma.mp4 as project_file", persistent[0])
	}
}

// TestPushTransportsPersistentMarks locks 23.19-11: a custodio that never saw
// the owner's rules still stores the classification that arrives in the push,
// so the offline pull can serve it in auto_sync_paths/project_file_paths.
func TestPushTransportsPersistentMarks(t *testing.T) {
	s := newTestServerWithWiring(t)
	d := s.database
	owner, err := d.CreateUser("transport_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("transport_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("transporte", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := s.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	content := []byte("clip")
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
	mw.WriteField("instance_id", "instTransport")
	mw.WriteField("persistent_marks", `[{"path":"clips/toma.mp4","kind":"persistent"}]`)
	ops := []sync.Op{{Type: "upload", Path: "clips/toma.mp4", Size: int64(len(content))}}
	opsJSON, _ := json.Marshal(ops)
	mw.WriteField("ops", string(opsJSON))
	mw.WriteField("manifest", (&sync.Manifest{"clips/toma.mp4": sync.FileMeta{Hash: extRuleSha(content), Size: int64(len(content))}}).Marshal())
	part, err := mw.CreateFormFile("clips/toma.mp4", "toma.mp4")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(content)
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.SetBasicAuth("transport_collab", "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push with transported marks: %d %s", rec.Code, rec.Body.String())
	}
	persistent, err := d.ListPersistent(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, mark := range persistent {
		if mark.ResourcePath == "clips/toma.mp4" && mark.Kind == db.PersistentKindOrdinary && mark.AutoSync {
			found = true
		}
	}
	if !found {
		t.Fatalf("transported mark not stored for offline pull: %+v", persistent)
	}
}

// 23.19-fix: the rules are a policy for the files the custodio actually
// serves, not only a classification for future pushes. Files already in the
// tree must be delivered as auto-sync (persistent) or project_file (reviewed)
// according to the project's rules, without rewriting the canonical tree.
func TestPullAppliesExtensionRulesToExistingTree(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	owner, err := d.CreateUser("rules_tree_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	projectDir := t.TempDir()
	project, err := d.CreateProject("rules_tree", "", projectDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, owner.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"clip.mp4": "video", "cut.prproj": "project"} {
		if err := os.WriteFile(filepath.Join(projectDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.SetProjectExtensionRule(project.ID, ".mp4", db.ExtensionRulePersistent); err != nil {
		t.Fatal(err)
	}
	if err := d.SetProjectExtensionRule(project.ID, ".prproj", db.ExtensionRuleInclude); err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{Database: d, StorageRoot: t.TempDir()}
	body, _ := json.Marshal(map[string]interface{}{"project_id": project.ID, "since": ""})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithUser("POST", "/api/sync/pull", string(body), owner.ID, "application/json"))
	if rec.Code != http.StatusOK {
		t.Fatalf("pull: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		AutoSyncPaths    []string `json:"auto_sync_paths"`
		ProjectFilePaths []string `json:"project_file_paths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	has := func(paths []string, want string) bool {
		for _, p := range paths {
			if p == want {
				return true
			}
		}
		return false
	}
	if !has(resp.AutoSyncPaths, "clip.mp4") {
		t.Fatalf(".mp4 persistent rule was not applied to the existing tree: %#v", resp.AutoSyncPaths)
	}
	if !has(resp.ProjectFilePaths, "cut.prproj") {
		t.Fatalf(".prproj project rule was not applied to the existing tree: %#v", resp.ProjectFilePaths)
	}
}

func TestExtensionRulesAppliedThroughMux(t *testing.T) {
	s := newTestServerWithWiring(t)
	d := s.database

	owner, err := d.CreateUser("ext_rule_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("ext_rule_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("reglas", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	// Project-level rules: .txt is dropped, .mov is auto-marked persistent,
	// .md has no rule and keeps the current behaviour.
	for ext, rule := range map[string]string{
		".txt": db.ExtensionRuleExclude,
		".mov": db.ExtensionRulePersistent,
	} {
		if err := d.SetProjectExtensionRule(project.ID, ext, rule); err != nil {
			t.Fatal(err)
		}
	}

	mux := http.NewServeMux()
	if err := s.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	files := map[string][]byte{
		"keep.md":  []byte("nota sin regla"),
		"drop.txt": []byte("contenido excluido"),
		"clip.mov": []byte("footage master"),
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("project_id", strconv.FormatInt(project.ID, 10))
	mw.WriteField("instance_id", "instExt")
	mw.WriteField("instance_name", "PC-Collab")
	ops := make([]sync.Op, 0, len(files))
	manifest := sync.Manifest{}
	for path, content := range files {
		ops = append(ops, sync.Op{Type: "upload", Path: path, Size: int64(len(content))})
		manifest[path] = sync.FileMeta{Hash: extRuleSha(content), Size: int64(len(content))}
	}
	opsJSON, err := json.Marshal(ops)
	if err != nil {
		t.Fatal(err)
	}
	mw.WriteField("ops", string(opsJSON))
	mw.WriteField("manifest", manifest.Marshal())
	for path, content := range files {
		part, err := mw.CreateFormFile(path, filepath.Base(path))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/sync/push", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.SetBasicAuth("ext_rule_collab", "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push through real mux: %d %s", rec.Code, rec.Body.String())
	}

	pending, err := d.GetPendingChanges(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, p := range pending {
		paths[p.TargetPath] = true
	}
	if paths["drop.txt"] {
		t.Fatalf("exclude rule must drop the op before staging: %#v", paths)
	}
	if !paths["keep.md"] || !paths["clip.mov"] {
		t.Fatalf("unruled and persistent-rule files must still be pushed: %#v", paths)
	}
	if !d.IsPersistent(project.ID, "clip.mov") {
		t.Fatal("persistent rule must auto-apply the persistent flag")
	}
	if d.IsPersistent(project.ID, "keep.md") {
		t.Fatal("a file without a persistent rule must not be marked")
	}

	// The rules themselves are durable project state, readable after the push
	// through the same surface the UI uses.
	rules, err := d.GetProjectExtensionRules(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 {
		t.Fatalf("project rules lost after push: %#v", rules)
	}
}

// The UI configures rules through the already-mounted exclusions endpoint
// (?view=rules on GET, ext/rule fields on POST, ?ext= on DELETE). Everything
// below goes through registerRoutes with the real gate cookie — no context
// injection and no direct handler call — so a 401/404 cannot hide.
func TestExtensionRulesEndpointThroughMux(t *testing.T) {
	s := newTestServerWithWiring(t)
	d := s.database
	owner, err := d.CreateUser("ext_rule_ui_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("reglas-ui", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := s.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookieVal, err := s.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	withCookie := func(req *http.Request) *http.Request {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
		return req
	}
	base := "/api/projects/exclusions?project_id=" + strconv.FormatInt(project.ID, 10)

	postRule := func(ext, rule string) int {
		body, _ := json.Marshal(map[string]interface{}{"project_id": project.ID, "ext": ext, "rule": rule})
		req := withCookie(httptest.NewRequest(http.MethodPost, "/api/projects/exclusions", bytes.NewReader(body)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := postRule(".mov", "persistent"); code != http.StatusCreated {
		t.Fatalf("set rule: %d", code)
	}
	if code := postRule(".mov", "bogus"); code != http.StatusBadRequest {
		t.Fatalf("invalid rule must be refused: %d", code)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withCookie(httptest.NewRequest(http.MethodGet, base+"&view=rules", nil)))
	if rec.Code != http.StatusOK {
		t.Fatalf("list rules: %d %s", rec.Code, rec.Body.String())
	}
	var rules []db.ProjectExtensionRule
	if err := json.Unmarshal(rec.Body.Bytes(), &rules); err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || rules[0].Ext != ".mov" || rules[0].Rule != db.ExtensionRulePersistent {
		t.Fatalf("rule list = %#v", rules)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, withCookie(httptest.NewRequest(http.MethodDelete, base+"&ext=.mov", nil)))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete rule: %d %s", rec.Code, rec.Body.String())
	}
	if rules, err := d.GetProjectExtensionRules(project.ID); err != nil || len(rules) != 0 {
		t.Fatalf("rule must be gone: %#v (%v)", rules, err)
	}

	// 23.19-fix: the UI shows the current state and can reset to the
	// application-wide rules. The folded-in global rule is marked as such,
	// and ?reset=1 drops only this project's overrides.
	if code := postRule(".mov", "include"); code != http.StatusCreated {
		t.Fatalf("set project rule: %d", code)
	}
	if err := d.SetSetting(extensionRulesSettingKey, `{".mp4":"project"}`); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, withCookie(httptest.NewRequest(http.MethodGet, base+"&view=rules", nil)))
	if rec.Code != http.StatusOK {
		t.Fatalf("list merged rules: %d %s", rec.Code, rec.Body.String())
	}
	var merged []db.ProjectExtensionRule
	if err := json.Unmarshal(rec.Body.Bytes(), &merged); err != nil {
		t.Fatal(err)
	}
	if len(merged) != 2 {
		t.Fatalf("merged rules = %#v, want project + global", merged)
	}
	byExt := map[string]db.ProjectExtensionRule{}
	for _, rule := range merged {
		byExt[rule.Ext] = rule
	}
	if byExt[".mov"].Source != "project" || byExt[".mp4"].Source != "global" {
		t.Fatalf("source markers missing: %#v", byExt)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, withCookie(httptest.NewRequest(http.MethodDelete, base+"&reset=1", nil)))
	if rec.Code != http.StatusOK {
		t.Fatalf("reset rules: %d %s", rec.Code, rec.Body.String())
	}
	if rules, err := d.GetProjectExtensionRules(project.ID); err != nil || len(rules) != 0 {
		t.Fatalf("reset must drop project overrides: %#v (%v)", rules, err)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, withCookie(httptest.NewRequest(http.MethodGet, base+"&view=rules", nil)))
	if err := json.Unmarshal(rec.Body.Bytes(), &merged); err != nil || len(merged) != 1 || merged[0].Ext != ".mp4" {
		t.Fatalf("global rule must survive reset: %#v (%v)", merged, err)
	}
}
