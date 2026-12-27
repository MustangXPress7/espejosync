package server

// REGRESIÓN — la invitación de tarjeta de un proyecto alojado debe conservar la
// URL de la AUTORIDAD (quién firma el token), no la del custodio. El custodio
// tiene otro join_secret y no puede validar el token: `handleAcceptShare`
// envía el token a share.FromURL + /api/project/join/accept. La dirección
// durable del custodio se resuelve después en la respuesta del autor
// (custodian_server_url), ya cubierto por TestHostedInviteJoinChainReachesAuthority.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"espejosync/internal/db"
)

func TestCardInviteOfHostedProjectKeepsAuthorityURL(t *testing.T) {
	ownerDB, err := db.New(filepath.Join(t.TempDir(), "owner.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer ownerDB.Close()

	owner, err := ownerDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"operator_user_id": strconv.FormatInt(owner.ID, 10),
		"lan_invite_host":  "127.0.0.1",
	} {
		if err := ownerDB.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	project, err := ownerDB.CreateProject("pppppppp", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Parte del colaborador/custodio: captura el salto autenticado real por HTTP.
	// Desde 23.18-09 la invitación de tarjeta NO hace un share-incoming al peer:
	// viaja por el hop owner->custodio con Basic Auth. El custodio tiene que ser
	// alcanzable en el test, por eso su fila own-register apunta a este servidor.
	var captured map[string]interface{}
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &captured)
		w.WriteHeader(http.StatusOK)
	}))
	defer peer.Close()
	if err := ownerDB.AddRemoteProject(peer.URL, project.Name, project.ID, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}

	members := &ProjectMembersHandler{
		Database:   ownerDB,
		JoinSecret: []byte("card-invite-secret"),
		Port:       9595,
		// Network nil: la URL propia se resuelve con lan_invite_host.
	}
	mux := http.NewServeMux()
	mux.Handle("/api/projects/members", members)

	body, _ := json.Marshal(map[string]interface{}{
		"project_id":      project.ID,
		"card_invite":     true,
		"peer_server_url": peer.URL,
		"access":          "rw",
		"joiner_did":      "did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	})
	req, err := http.NewRequest(http.MethodPost, "/api/projects/members", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	// La identidad autenticada viaja en el contexto (lo que inyecta gateMW),
	// no por la red: se inyecta en el límite del mux real.
	req = req.WithContext(context.WithValue(req.Context(), UserIDKey, owner.ID))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/projects/members: status = %d, body = %s", rec.Code, rec.Body.String())
	}

	if captured == nil {
		t.Fatal("el custodio no recibió el salto autenticado (push-to-server)")
	}
	if got := captured["server_url"]; got != "http://127.0.0.1:9595" {
		t.Errorf("server_url de la invitación = %v, quiere la URL de la autoridad", got)
	}
	if got := captured["tc_addr"]; got != "" {
		t.Errorf("tc_addr de la invitación = %v, quiere vacío (identidad del custodio se resuelve en el accept)", got)
	}
}
