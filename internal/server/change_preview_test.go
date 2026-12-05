package server

// 23.19-07: in-app preview of any renderable change file. Like the
// open-external tests, every assertion goes through registerRoutes (F-UAT-14:
// handler-direct tests stay green while production 404s), with the real gate
// cookie and a real mux.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func getChangePreview(t *testing.T, mux http.Handler, changeID int64, cookie string) *httptest.ResponseRecorder {
	t.Helper()
	path := "/api/sync/preview?change_id=" + strconv.FormatInt(changeID, 10)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestChangePreviewTextStagedOwnerMux(t *testing.T) {
	f := newOpenExternalFixture(t)
	rel := "docs/notas.txt"
	content := []byte("contenido canónico del cambio\n")
	f.stage(t, 0, f.collabID, rel, content)
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	rec := getChangePreview(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview de texto: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Fatalf("content-type: want text/plain; charset=utf-8, got %q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); got != "inline" {
		t.Fatalf("content-disposition: want inline, got %q", got)
	}
	if rec.Body.String() != string(content) {
		t.Fatalf("bytes served: want %q, got %q", content, rec.Body.String())
	}
	// INV-16: the canonical absolute path never reaches the browser.
	if strings.Contains(rec.Body.String(), f.srv.sync.StorageRoot) || strings.Contains(rec.Body.String(), "notas.txt") {
		t.Fatalf("absolute path leaked to the frontend: %s", rec.Body.String())
	}
}

func TestChangePreviewImageContentTypeMux(t *testing.T) {
	f := newOpenExternalFixture(t)
	rel := "assets/fotograma.png"
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	f.stage(t, 0, f.collabID, rel, png)
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	rec := getChangePreview(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview de imagen: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("content-type: want image/png, got %q", got)
	}
	if !strings.HasPrefix(rec.Body.String(), string(png)) {
		t.Fatalf("image bytes were not served verbatim")
	}
}

func TestChangePreviewPDFContentTypeMux(t *testing.T) {
	f := newOpenExternalFixture(t)
	rel := "docs/entrega.pdf"
	pdf := []byte("%PDF-1.7\ncontenido")
	f.stage(t, 1, f.collabID, rel, pdf)
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	rec := getChangePreview(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview de PDF: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/pdf" {
		t.Fatalf("content-type: want application/pdf, got %q", got)
	}
}

func TestChangePreviewHTMLIsPlainTextMux(t *testing.T) {
	f := newOpenExternalFixture(t)
	rel := "docs/informe.html"
	body := []byte("<script>alert(1)</script><p>hola</p>")
	f.stage(t, 0, f.collabID, rel, body)
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	rec := getChangePreview(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview de HTML: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Fatalf("HTML must never execute as HTML, got content-type %q", got)
	}
}

func TestChangePreviewForeignOwner403ViaMux(t *testing.T) {
	f := newOpenExternalFixture(t)
	foreign, err := f.srv.database.CreateProject("ajeno", "", "", f.collabID)
	if err != nil {
		t.Fatal(err)
	}
	rel := "secreto.txt"
	projectDir := projectDirFor(foreign, f.srv.sync.StorageRoot)
	roots := stagingRoots(foreign.ID, projectDir, f.srv.sync.StorageRoot, f.srv.sync.TempDir)
	staged := []byte("privado")
	stagedPathForTest(t, roots[0], f.collabID, rel, staged)
	id := f.addChange(t, foreign.ID, f.collabID, rel)

	rec := getChangePreview(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("IDOR preview: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), string(staged)) {
		t.Fatalf("foreign bytes leaked: %s", rec.Body.String())
	}
}

// stagedPathForTest writes staged bytes inside an arbitrary root (used for the
// foreign-project fixture, whose project is not the one the fixture stages for).
func stagedPathForTest(t *testing.T, root string, userID int64, rel string, content []byte) string {
	t.Helper()
	full := filepath.Join(root, strconv.FormatInt(userID, 10), filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestChangePreviewMissingChange404ViaMux(t *testing.T) {
	f := newOpenExternalFixture(t)
	rec := getChangePreview(t, f.mux, 999999, f.cookie)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing change: want 404, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestChangePreviewPathTraversal400ViaMux(t *testing.T) {
	f := newOpenExternalFixture(t)
	id := f.addChange(t, f.proj.ID, f.collabID, "../secrets/llave.txt")
	rec := getChangePreview(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("path traversal: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestChangePreviewNonRenderable415ViaMux(t *testing.T) {
	f := newOpenExternalFixture(t)
	for _, rel := range []string{"clip/toma.mov", "proyecto.prproj", "paquete.zip"} {
		f.stage(t, 0, f.collabID, rel, []byte("binario no renderizable"))
		id := f.addChange(t, f.proj.ID, f.collabID, rel)
		rec := getChangePreview(t, f.mux, id, f.cookie)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("preview de %s: want 415, got %d (%s)", rel, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "aplicación del sistema") {
			t.Fatalf("415 must point to the Abrir backstop in Spanish: %s", rec.Body.String())
		}
	}
}

func TestChangePreviewRequiresGateCookie401ViaMux(t *testing.T) {
	f := newOpenExternalFixture(t)
	rel := "docs/notas.txt"
	f.stage(t, 0, f.collabID, rel, []byte("secreto"))
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	rec := getChangePreview(t, f.mux, id, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("without gate cookie: want 401, got %d (%s)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secreto") {
		t.Fatalf("unauthenticated preview leaked bytes: %s", rec.Body.String())
	}
}

func TestChangePreviewInvalidChangeID400ViaMux(t *testing.T) {
	f := newOpenExternalFixture(t)
	req := httptest.NewRequest(http.MethodGet, "/api/sync/preview?change_id=no-es-un-id", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: f.cookie})
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid change_id: want 400, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestChangePreviewRejectsDirectNonOwnerCheck(t *testing.T) {
	f := newOpenExternalFixture(t)
	rel := "docs/notas.txt"
	f.stage(t, 0, f.collabID, rel, []byte("secreto"))
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	// Even with the gate context bypassed, the handler's own ownership guard
	// must refuse a non-owner principal (defence in depth, INV-01/16).
	req := httptest.NewRequest(http.MethodGet,
		"/api/sync/preview?change_id="+strconv.FormatInt(id, 10), nil)
	rec := httptest.NewRecorder()
	f.srv.handlePreviewChange(rec, withUserID(req, f.collabID))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("handler direct non-owner: want 403, got %d (%s)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secreto") {
		t.Fatalf("non-owner preview leaked bytes: %s", rec.Body.String())
	}
}

// --- Task 3: end-to-end invariants ----------------------------------------

func TestChangePreviewLeavesChangePending(t *testing.T) {
	f := newOpenExternalFixture(t)
	rel := "docs/notas.txt"
	f.stage(t, 0, f.collabID, rel, []byte("sin decidir"))
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	rec := getChangePreview(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	change, err := f.srv.database.GetPendingChange(id)
	if err != nil {
		t.Fatal(err)
	}
	if change.Status != "pending" {
		t.Fatalf("preview mutated the change: want pending, got %q", change.Status)
	}
}

func TestChangePreviewLocalFallbackMux(t *testing.T) {
	f := newOpenExternalFixture(t)
	rel := "docs/local.txt"
	content := []byte("versión del propietario")
	projectDir := projectDirFor(f.proj, f.srv.sync.StorageRoot)
	local := filepath.Join(projectDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, content, 0o644); err != nil {
		t.Fatal(err)
	}
	id := f.addChange(t, f.proj.ID, f.collabID, rel)

	rec := getChangePreview(t, f.mux, id, f.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("local fallback preview: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != string(content) {
		t.Fatalf("local fallback bytes: want %q, got %q", content, rec.Body.String())
	}
}
