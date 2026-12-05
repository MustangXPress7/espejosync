package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 23.17.1 (bug 4): los bundles y las vistas se sirven desde embed.FS y cambian
// en cada build. Sin una directiva de caché, el navegador puede reutilizar una
// copia antigua y el panel del servidor se pinta a medias hasta un Ctrl+F5.
// La ruta se prueba por el mux real (no llamando al handler directamente).
func TestStaticAssetsForceRevalidation(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	// El gate no protege /static/, pero la petición lleva cookie de sesión
	// real para reproducir exactamente la carga de la SPA autenticada.
	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/static/readiness-fixture.txt", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /static/readiness-fixture.txt = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	got := rec.Header().Get("Cache-Control")
	if !strings.Contains(got, "no-cache") {
		t.Fatalf("Cache-Control = %q, want a no-cache directive so rebuilt views are never stale", got)
	}
	if !strings.Contains(got, "must-revalidate") {
		t.Fatalf("Cache-Control = %q, want must-revalidate", got)
	}
}
