package server

// 24.7-03 (task 2, TDD): ReadTokenAuth verifica holder == destinatario (aud)
// como validacion pasiva, sin escribir en BD ni consumir el token. El holder
// se entrega via Basic Auth (username normalizado); cuando no hay holder
// identificado (bearer solo) no se rechaza por audiencia.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

func countTokenRedemptions(t *testing.T, database *db.Database) int {
	t.Helper()
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestReadTokenAuthHolderBinding(t *testing.T) {
	database := bootReadinessServer(t).database
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	projectID := int64(77)
	if err := database.SetHostedProjectOwnerDID(projectID, identity.UserID); err != nil {
		t.Fatal(err)
	}
	recipient := "did_ed25519_read_token_recipient" // aud del token (ortografia guion bajo)
	token := mintReadToken(t, identity, projectID, recipient, "http://127.0.0.1")

	consumedBefore := countTokenRedemptions(t, database)

	fallback := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTeapot)
		})
	}

	// holder == destinatario: pasa, contexto seteado, no consume.
	nextOK := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := GetTokenUser(r); got != recipient {
			t.Errorf("GetTokenUser = %q, want %q", got, recipient)
		}
		w.WriteHeader(http.StatusOK)
	})
	handler := ReadTokenAuth(database, fallback)(nextOK)
	req := httptest.NewRequest(http.MethodGet, "/api/sync/manifest?invite_token="+token, nil)
	req.SetBasicAuth(recipient, "pw")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("holder == destinatario = %d: %s", rec.Code, rec.Body.String())
	}

	// holder != destinatario: 403 audiencia no valida.
	nextDeny := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	handlerDeny := ReadTokenAuth(database, fallback)(nextDeny)
	reqDeny := httptest.NewRequest(http.MethodGet, "/api/sync/manifest?invite_token="+token, nil)
	reqDeny.SetBasicAuth("did_ed25519_otro", "pw")
	recDeny := httptest.NewRecorder()
	handlerDeny.ServeHTTP(recDeny, reqDeny)
	if recDeny.Code != http.StatusForbidden {
		t.Fatalf("holder != destinatario = %d, want 403", recDeny.Code)
	}
	if !strings.Contains(recDeny.Body.String(), "dirigida a otro destinatario") {
		t.Errorf("cuerpo 403 inesperado: %s", recDeny.Body.String())
	}

	// Pasivo: ninguna fila de consumo de token creada.
	consumedAfter := countTokenRedemptions(t, database)
	if consumedAfter != consumedBefore {
		t.Fatalf("ReadTokenAuth consumo el token: redemptions %d -> %d", consumedBefore, consumedAfter)
	}
}
