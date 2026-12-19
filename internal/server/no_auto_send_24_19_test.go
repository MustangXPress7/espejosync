package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	stdSync "sync"
	"testing"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// TestNoAutomaticSendAfterLocalDetection (24.19-01-04): el watcher detecta un
// cambio local, el contador del endpoint existente sube, y NO sale ni un byte
// hacia el custodio aunque el bucle corra varios ciclos. Solo la peticion
// explicita del usuario (POST /api/remote-projects/push, el boton Enviar)
// provoca el push. Todo pasa por registerRoutes con la cookie de gate real.
func TestNoAutomaticSendAfterLocalDetection(t *testing.T) {
	srv := bootReadinessServer(t)
	database := srv.database
	localDir := t.TempDir()
	projectID := int64(99002)

	var pushMu stdSync.Mutex
	pushCalls := 0
	owner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/push") {
			pushMu.Lock()
			pushCalls++
			pushMu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/pull") {
			// 401 mantiene el baseline local intacto: un pull real con exito
			// rebasearia outgoing_manifest y el delta local dejaria de existir.
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"no autorizado"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer owner.Close()

	if err := database.AddRemoteProject(owner.URL, "media", projectID, localDir,
		"rw", "sync_user", "sync_pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rps, err := database.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	var rp *db.RemoteProject
	for i := range rps {
		if rps[i].ProjectID == projectID {
			rp = &rps[i]
			break
		}
	}
	if rp == nil {
		t.Fatal("remote project de prueba no encontrado")
	}
	if err := database.UpdateRemoteProjectLocalPath(int64(rp.ID), localDir); err != nil {
		t.Fatal(err)
	}
	rp.LocalPath = localDir
	base := sync.Manifest{"clip.mov": sync.FileMeta{Hash: "hash-base", Size: 3, MTime: 1}}
	if err := database.SetRemoteProjectManifests(int64(rp.ID), "", base.Marshal()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "clip.mov"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}

	rpID := int64(rp.ID)
	srv.syncClient.scanWorkspace(rp)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.syncClient.AutoSyncLoop(ctx, 10*time.Millisecond)

	clip := filepath.Join(localDir, "clip.mov")
	later := time.Unix(1_700_000_300, 0)
	if err := os.Chtimes(clip, later, later); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clip, []byte("abc-cambio-local"), 0o644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		if n, ok := srv.syncClient.WorkspaceDraftCount(rpID); ok && n >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("el watcher no detecto el cambio local")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Varios ciclos completos: cualquier envio automatico habria llegado aqui.
	time.Sleep(120 * time.Millisecond)

	pushMu.Lock()
	beforeUserAction := pushCalls
	pushMu.Unlock()
	if beforeUserAction != 0 {
		t.Fatalf("envio automatico detectado: %d peticiones push sin accion del usuario", beforeUserAction)
	}
	pending, err := database.GetPendingChanges(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("el cambio detectado entro en parking sin pulsar Enviar: %d filas", len(pending))
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mux)
	defer ts.Close()
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, url string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+url, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	preview := do(http.MethodGet, fmt.Sprintf("/api/remote-projects/%d/local-changes", rp.ID))
	if preview.StatusCode != http.StatusOK {
		t.Fatalf("GET /local-changes: status=%d", preview.StatusCode)
	}
	var previewBody struct {
		Count int `json:"count"`
	}
	if err := json.NewDecoder(preview.Body).Decode(&previewBody); err != nil {
		t.Fatal(err)
	}
	preview.Body.Close()
	if previewBody.Count < 1 {
		t.Fatalf("el contador debe subir tras detectar el cambio: %+v", previewBody)
	}

	// Unico camino permitido: la peticion que hace el boton Enviar.
	userPush := do(http.MethodPost, fmt.Sprintf("/api/remote-projects/push?id=%d", rp.ID))
	defer userPush.Body.Close()
	if userPush.StatusCode >= 500 {
		t.Fatalf("POST /remote-projects/push (accion del usuario): status=%d", userPush.StatusCode)
	}
	pushMu.Lock()
	afterUserAction := pushCalls
	pushMu.Unlock()
	if afterUserAction <= beforeUserAction {
		t.Fatal("pulsar Enviar no provoco ningun push: el boton esta muerto (INV-13)")
	}
}
