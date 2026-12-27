package server

// Reglas de extensiÃ³n globales (settings.extension_rules) aplicadas en el
// push path vÃ­a loadExtensionRulesForScope. La versiÃ³n por proyecto
// (project_extension_rules) se retira en la fase 24.21; estas pruebas
// verifican que sÃ³lo las reglas globales rigen la clasificaciÃ³n.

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
	// `include` is the DB value behind the UI's «Proyecto». It must
	// force the project_file kind.
	if d := extensionRuleDecision("recurso", rules, "note.txt2"); d.Skip || !d.Persistent || d.PersistentKind != db.PersistentKindProjectFile {
		t.Fatalf("project rule must mark project_file: %+v", d)
	}
	// The application-wide "Proyecto" rule must produce a durable
	// project_file mark.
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

// TestPushUsesGlobalExtensionRulesOnly verifies that the push path classifies
// ops using ONLY global rules from settings.extension_rules, not per-project
// rules (which no longer exist). A global exclude drops the op; a global
// persistent marks persistent_resources.
func TestPushUsesGlobalExtensionRulesOnly(t *testing.T) {
	s := newTestServerWithWiring(t)
	d := s.database

	owner, err := d.CreateUser("global_rule_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("global_rule_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("reglas-globales", "", projDir, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(project.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	// Configure GLOBAL rules: .txt is excluded, .mov is persistent.
	if err := d.SetSetting(extensionRulesSettingKey, `{".txt":"exclude",".mov":"persistent"}`); err != nil {
		t.Fatal(err)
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
	mw.WriteField("instance_id", "instGlobal")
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
	req.SetBasicAuth("global_rule_collab", "pass")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push through real mux: %d %s", rec.Code, rec.Body.String())
	}

	// exclude rule must drop the op before staging
	pending, err := d.GetPendingChanges(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, p := range pending {
		paths[p.TargetPath] = true
	}
	if paths["drop.txt"] {
		t.Fatalf("global exclude rule must drop the op before staging: %#v", paths)
	}
	if !paths["keep.md"] || !paths["clip.mov"] {
		t.Fatalf("unruled and persistent-rule files must still be pushed: %#v", paths)
	}

	// persistent rule must auto-apply the persistent flag
	if !d.IsPersistent(project.ID, "clip.mov") {
		t.Fatal("global persistent rule must auto-apply the persistent flag")
	}
	if d.IsPersistent(project.ID, "keep.md") {
		t.Fatal("a file without a persistent rule must not be marked")
	}
}
