package server

// REGRESIÓN — la invitación de un proyecto alojado debe conservar la URL del
// AUTOR (quién firma el token) para que el join/accept pueda validarlo. El
// custodio solo se resuelve DESPUÉS, en la respuesta del autor, mediante
// custodian_server_url. Reescribir server_url al custodio en el token rompe
// la cadena entera: el custodio no tiene el join_secret del autor.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"espejosync/internal/db"
)

const (
	ownerJoinSecret     = "owner-join-secret-32-bytes-long!!"
	custodianJoinSecret = "cust-join-secret-32-bytes-long!!!"
)

func TestHostedInviteJoinChainReachesAuthority(t *testing.T) {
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
	project, err := ownerDB.CreateProject("hosted", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Nodo custodio: su propio join_secret, distinto del del autor.
	custodianDB, err := db.New(filepath.Join(t.TempDir(), "custodian.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer custodianDB.Close()
	custodianMux := http.NewServeMux()
	custodianMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{
		Database: custodianDB, JoinSecret: []byte(custodianJoinSecret),
	})
	// El custodio debe aceptar el hop autenticado push-to-server que usa
	// parkCardInviteInCustodian para entregar la invitación aparcada.
	custodianMux.Handle("/api/sync/push-to-server", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	custodianSrv := httptest.NewServer(custodianMux)
	defer custodianSrv.Close()

	// Fila own-register del autor hacia el custodio. La identidad Tailcat
	// forma parte de la triple firmada; sin ella el mint falla cerrado.
	if err := ownerDB.AddRemoteProject(custodianSrv.URL, project.Name, project.ID, "/", "rw", "u", "p", "tcpJoinChainCustodian.example", 9595); err != nil {
		t.Fatal(err)
	}

	// Autor: members + join/accept con SU join_secret.
	ownerMux := http.NewServeMux()
	members := &ProjectMembersHandler{
		Database: ownerDB, JoinSecret: []byte(ownerJoinSecret), Port: 9595,
	}
	ownerMux.Handle("/api/projects/members", members)
	ownerMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{
		Database: ownerDB, JoinSecret: []byte(ownerJoinSecret),
	})
	ownerSrv := httptest.NewServer(ownerMux)
	defer ownerSrv.Close()
	// La URL que el autor pone en el token debe ser alcanzable en el test:
	// lan_invite_host=127.0.0.1 + el puerto real del servidor HTTP del autor.
	if u, perr := url.Parse(ownerSrv.URL); perr == nil {
		members.Port, _ = strconv.Atoi(u.Port())
	}
	peerURL := ownerSrv.URL // el par en este test es el propio servidor del autor

	// 23.18-09: register the peer's stored sync credentials for the
	// authenticated owner-to-custodio hop that now carries the invite.
	if err := ownerDB.AddRemoteProject(peerURL, project.Name, project.ID, "/", "rw", "u", "p", "tcpJoinChainPeer.example", 9595); err != nil {
		t.Fatal(err)
	}

	inviteBody, _ := json.Marshal(map[string]interface{}{
		"project_id":      project.ID,
		"card_invite":     true,
		"joiner_did":      "did:ed25519:join_chain_collab",
		"peer_server_url": peerURL,
		"access":          "rw",
	})
	req, _ := http.NewRequest(http.MethodPost, "/api/projects/members", bytes.NewReader(inviteBody))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), UserIDKey, owner.ID))
	rec := httptest.NewRecorder()
	ownerMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("card invite: status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var delivered struct {
		Token     string `json:"token"`
		ServerURL string `json:"server_url"`
		Parked    bool   `json:"parked"`
		Delivered bool   `json:"delivered"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &delivered); err != nil {
		t.Fatalf("card invite response: %v", err)
	}
	if !delivered.Parked || !delivered.Delivered {
		t.Fatalf("invite must be parked and delivered: parked=%v delivered=%v", delivered.Parked, delivered.Delivered)
	}
	token := delivered.Token
	serverURL := delivered.ServerURL
	if token == "" || serverURL == "" {
		t.Fatalf("invitación incompleta: token=%q server_url=%q", token, serverURL)
	}

	// El colaborador acepta: join/accept en la URL de la autoridad.
	acceptBody, _ := json.Marshal(map[string]interface{}{"token": token, "display_name": "Colaborador"})
	resp, err := http.Post(serverURL+"/api/project/join/accept", "application/json", bytes.NewReader(acceptBody))
	if err != nil {
		t.Fatalf("join/accept en %s: %v", serverURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("join/accept en la URL de la invitación (%s): status = %d, body = %s", serverURL, resp.StatusCode, raw)
	}

	// Y la fila remota debe apuntar al custodio en la respuesta del autor.
	var joined struct {
		CustodianServerURL string `json:"custodian_server_url"`
	}
	if err := json.Unmarshal(raw, &joined); err != nil {
		t.Fatal(err)
	}
	if joined.CustodianServerURL != custodianSrv.URL {
		t.Errorf("custodian_server_url = %q, quiere %q", joined.CustodianServerURL, custodianSrv.URL)
	}

	// Cordura: el token NO puede validarse en el custodio.
	custResp, err := http.Post(custodianSrv.URL+"/api/project/join/accept", "application/json", bytes.NewReader(acceptBody))
	if err != nil {
		t.Fatal(err)
	}
	defer custResp.Body.Close()
	if custResp.StatusCode == http.StatusOK {
		t.Fatal("el custodio validó un token firmado por el autor: secrets mezclados")
	}

	// Cadena completa en el colaborador: el share recibido se acepta por el
	// handler real y la fila remota debe apuntar al CUSTODIO, no al autor.
	joinerDB, err := db.New(filepath.Join(t.TempDir(), "collaborator.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer joinerDB.Close()
	joiner, err := joinerDB.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := joinerDB.SetSetting("operator_user_id", strconv.FormatInt(joiner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(30 * time.Minute)
	share, err := joinerDB.CreateIncomingShare(token, "owner", serverURL, project.ID, project.Name, "/", "rw", expires, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	h := &NetworkHandler{database: joinerDB, testPullChanges: func(rp *db.RemoteProject, userID int64) (int, error) {
		return 2, nil
	}}
	h.joinSecret = []byte(custodianJoinSecret)
	// Drive the route through a mux (no direct handler call), so a dispatch
	// regression cannot hide behind a green unit assertion.
	joinerMux := http.NewServeMux()
	joinerMux.HandleFunc("/api/network/shares/accept", func(w http.ResponseWriter, r *http.Request) {
		h.handleAcceptShare(w, r)
	})
	acceptRaw, _ := json.Marshal(map[string]interface{}{"share_id": share.ID, "local_path": t.TempDir()})
	acceptReq := reqWithUser("POST", "/api/network/shares/accept", string(acceptRaw), joiner.ID, "application/json")
	acceptRec := httptest.NewRecorder()
	joinerMux.ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("shares/accept: status = %d, body = %s", acceptRec.Code, acceptRec.Body.String())
	}
	rps, err := joinerDB.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(rps) != 1 {
		t.Fatalf("remote_projects = %d, quiere 1", len(rps))
	}
	if rps[0].ServerURL != custodianSrv.URL {
		t.Errorf("remote_projects.server_url = %q, quiere el custodio %q", rps[0].ServerURL, custodianSrv.URL)
	}
	// The same authority-signed token is stored as the read credential. The
	// live owner may answer with its own Basic Auth pair; the offline path
	// (which invents none) is covered by the deferred accept tests.
	stored, err := joinerDB.GetRemoteProjectInviteToken(int64(rps[0].ID))
	if err != nil || stored != token {
		t.Errorf("stored invite token = %q (err %v), want the signed grant %q", stored, err, token)
	}
}
