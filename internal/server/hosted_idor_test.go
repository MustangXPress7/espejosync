package server

// Reproducción por HTTP real de la sospecha IDOR en el camino hosted (F-03):
// un usuario local autenticado (Basic Auth) que NO es miembro de un proyecto
// remoto alojado (hosted) no debe poder leer su manifest, pull ni file.
//
// El push hosted ya exige memberFor (fase 24.2, D-04/D-05), pero las rutas de
// lectura hosted omitían la comprobación de pertenencia cuando no hay token
// de lectura, por lo que cualquier usuario local autenticado podía leer el
// árbol de un proyecto remoto ajeno. remote_projects no es un otorgamiento:
// Basic Auth valida el usuario local, no la pertenencia al proyecto remoto.
//
// Maneja el mux REAL (registerRoutes) + Basic Auth real; nunca llama a los
// handlers directamente. Dos proyectos remotos + dos usuarios locales.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	hostedIDORUserA     = "idor_user_a"
	hostedIDORUserAPass = "pass_a"
	hostedIDORUserB     = "idor_user_b"
	hostedIDORUserBPass = "pass_b"
)

type hostedIDORRig struct {
	srv       *Server
	mux       *http.ServeMux
	userAID   int64
	userBID   int64
	projA     int64
	projB     int64
	projAPath string
	projBPath string
}

func bootHostedIDORRig(t *testing.T) *hostedIDORRig {
	t.Helper()
	srv := bootReadinessServer(t)

	userA, err := srv.database.CreateUser(hostedIDORUserA, hostedIDORUserAPass, "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	userB, err := srv.database.CreateUser(hostedIDORUserB, hostedIDORUserBPass, "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	const projA int64 = 52001
	const projB int64 = 52002
	projAPath := t.TempDir()
	projBPath := t.TempDir()
	if err := os.WriteFile(filepath.Join(projAPath, "clip.mp4"), []byte("contenido-de-proyecto-A"), 0o644); err != nil {
		t.Fatal(err)
	}

	// remote_projects es el único registro del proyecto en este custodiante.
	if err := srv.database.AddRemoteProject("http://owner-a.example", "ProjA", projA, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.AddRemoteProject("http://owner-b.example", "ProjB", projB, "/", "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rpA, err := srv.database.GetRemoteProjectByProjectID(projA)
	if err != nil {
		t.Fatal(err)
	}
	rpB, err := srv.database.GetRemoteProjectByProjectID(projB)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.UpdateRemoteProjectLocalPath(int64(rpA.ID), projAPath); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.UpdateRemoteProjectLocalPath(int64(rpB.ID), projBPath); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	return &hostedIDORRig{
		srv:       srv,
		mux:       mux,
		userAID:   userA.ID,
		userBID:   userB.ID,
		projA:     projA,
		projB:     projB,
		projAPath: projAPath,
		projBPath: projBPath,
	}
}

func hostedGET(t *testing.T, mux *http.ServeMux, user, pass string, projectID int64, rel string) (int, string) {
	t.Helper()
	u := "/api/sync/manifest?project_id=" + strconv.FormatInt(projectID, 10)
	if rel != "" {
		u = "/api/sync/file?project_id=" + strconv.FormatInt(projectID, 10) + "&path=" + url.QueryEscape(rel)
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth(user, pass)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	data, _ := io.ReadAll(rec.Body)
	return rec.Code, string(data)
}

func hostedManifest(t *testing.T, mux *http.ServeMux, user, pass string, projectID int64) (int, string) {
	t.Helper()
	return hostedGET(t, mux, user, pass, projectID, "")
}

func hostedPull(t *testing.T, mux *http.ServeMux, user, pass string, projectID int64) (int, string) {
	t.Helper()
	body := strings.NewReader(`{"project_id":` + strconv.FormatInt(projectID, 10) + `,"since":""}`)
	req, err := http.NewRequest(http.MethodPost, "/api/sync/pull", body)
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth(user, pass)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	data, _ := io.ReadAll(rec.Body)
	return rec.Code, string(data)
}

// TestHostedIDOR reproduce F-03 por HTTP real: un usuario sin membresía en un
// proyecto remoto alojado intenta leer manifest, pull y file.
// Antes de la corrección devuelve 200 (IDOR confirmado); tras añadir el gate
// memberFor, devuelve 403 en todos los casos.
func TestHostedIDOR(t *testing.T) {
	rig := bootHostedIDORRig(t)

	// user_b no es miembro de projA ni de projB.
	if status, _ := hostedManifest(t, rig.mux, hostedIDORUserB, hostedIDORUserBPass, rig.projA); status != http.StatusForbidden {
		t.Fatalf("IDOR confirmado: non-member GET manifest hosted projA = %d, want 403", status)
	}
	if status, _ := hostedPull(t, rig.mux, hostedIDORUserB, hostedIDORUserBPass, rig.projA); status != http.StatusForbidden {
		t.Fatalf("IDOR confirmado: non-member POST pull hosted projA = %d, want 403", status)
	}
	if status, body := hostedGET(t, rig.mux, hostedIDORUserB, hostedIDORUserBPass, rig.projA, "clip.mp4"); status != http.StatusForbidden {
		t.Fatalf("IDOR confirmado: non-member GET file hosted projA/clip.mp4 = %d, want 403: %s", status, body)
	}
	if status, _ := hostedManifest(t, rig.mux, hostedIDORUserB, hostedIDORUserBPass, rig.projB); status != http.StatusForbidden {
		t.Fatalf("IDOR confirmado: non-member GET manifest hosted projB = %d, want 403", status)
	}
}

// TestHostedMembership es el control positivo: user_a es miembro aprobado de
// projA y puede leerlo; user_b (miembro de ningún proyecto) no accede a projA.
func TestHostedMembership(t *testing.T) {
	rig := bootHostedIDORRig(t)
	if err := rig.srv.database.AddRemoteProjectMember(rig.projA, nil, hostedIDORUserA, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}

	// Miembro aprobado: lectura OK.
	status, body := hostedManifest(t, rig.mux, hostedIDORUserA, hostedIDORUserAPass, rig.projA)
	if status != http.StatusOK {
		t.Fatalf("miembro aprobado GET manifest hosted projA = %d, want 200: %s", status, body)
	}
	if !strings.Contains(body, "clip.mp4") {
		t.Fatalf("manifest de projA no expone clip.mp4: %s", body)
	}
	if status, _ := hostedPull(t, rig.mux, hostedIDORUserA, hostedIDORUserAPass, rig.projA); status != http.StatusOK {
		t.Fatalf("miembro aprobado POST pull hosted projA = %d, want 200", status)
	}
	status, body = hostedGET(t, rig.mux, hostedIDORUserA, hostedIDORUserAPass, rig.projA, "clip.mp4")
	if status != http.StatusOK {
		t.Fatalf("miembro aprobado GET file hosted projA/clip.mp4 = %d, want 200: %s", status, body)
	}
	if !strings.Contains(body, "contenido-de-proyecto-A") {
		t.Fatalf("file no devuelve el contenido de projA: %q", body)
	}

	// No-miembro de projA: 403 aunque esté autenticado localmente.
	if status, _ := hostedManifest(t, rig.mux, hostedIDORUserB, hostedIDORUserBPass, rig.projA); status != http.StatusForbidden {
		t.Fatalf("non-member GET manifest hosted projA = %d, want 403 (miembro de otro proyecto no otorga acceso)", status)
	}
}
