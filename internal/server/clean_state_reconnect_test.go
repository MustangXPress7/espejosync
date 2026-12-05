package server

// 23.20 audit: reconnection was previously "proved" by seeding a Basic pair
// into remote_projects before the offline rejoin. On a clean install the row is
// born without a pair: the signed token is stored on POST, the custodian's
// already-issued hosted_* pair arrives only on the Bearer pull, and a later
// POST with empty credentials must never blank it (D-01/D-02/D-04). Every hop
// below goes through registerRoutes with the real gate, Basic and Bearer auth.

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/sync"
)

func TestCleanStateRejoinKeepsCredentials(t *testing.T) {
	rig := bootHostedTransportRig(t)

	const explicitUser = "explicit_sync_user"
	const explicitPass = "explicit-sync-pass-value"

	// The custodian issues its hosted Basic pair at host time. The settings
	// hold the only pair the authority may hand out; no new credential is
	// minted here (INV-01/10, D-02).
	hostedUser, hostedPass, err := ensureHostedSyncCredentials(rig.custodian.database, rig.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	setUser, _ := rig.custodian.database.GetSetting(hostedSyncUserKey(rig.project.ID))
	setPass, _ := rig.custodian.database.GetSetting(hostedSyncPassKey(rig.project.ID))
	if setUser != hostedUser || setPass != hostedPass {
		t.Fatalf("los settings no devuelven el par emitido al alojar (usuario coincide=%v, clave coincide=%v)",
			setUser == hostedUser, setPass == hostedPass)
	}
	hostedIdentity, err := rig.custodian.database.GetUser(hostedUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := rig.custodian.database.AddProjectMember(rig.project.ID, hostedIdentity.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	// A brand-new collaborator node: operator, identity, real mux and real
	// gate cookie. No Basic pair is seeded anywhere.
	collab := bootReadinessServer(t)
	collabDB := collab.database
	op, err := collabDB.CreateUser("clean_state_reconnect_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := collabDB.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	collabIdent, err := NewIdentityHandler(collabDB).GetOrCreateIdentity()
	if err != nil || collabIdent == nil {
		t.Fatalf("collaborator identity: %v", err)
	}
	collabMux := http.NewServeMux()
	if err := collab.registerRoutes(collabMux); err != nil {
		t.Fatal(err)
	}
	collabCookie, err := collab.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}

	// The authority signs the invite through its production share endpoint,
	// addressed to this collaborator and naming the custodian.
	mintBody, _ := json.Marshal(map[string]interface{}{
		"project_id":      rig.project.ID,
		"folder_path":     "/",
		"access":          "rw",
		"peer_server_url": rig.custURL,
		"joiner_did":      collabIdent.UserID,
	})
	mintReq, err := http.NewRequest(http.MethodPost, rig.ownerSrv.URL+"/api/network/share", bytes.NewReader(mintBody))
	if err != nil {
		t.Fatal(err)
	}
	mintReq.Header.Set("Content-Type", "application/json")
	mintReq.AddCookie(&http.Cookie{Name: gateCookieName, Value: rig.ownerCookie})
	mintResp, err := http.DefaultClient.Do(mintReq)
	if err != nil {
		t.Fatal(err)
	}
	mintData, err := io.ReadAll(mintResp.Body)
	mintResp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if mintResp.StatusCode != http.StatusOK {
		t.Fatalf("estado al emitir el token = %d", mintResp.StatusCode)
	}
	var minted map[string]interface{}
	if err := json.Unmarshal(mintData, &minted); err != nil {
		t.Fatal(err)
	}
	token, _ := minted["token"].(string)
	if token == "" || len(strings.Split(token, ".")) != 3 {
		t.Fatal("la emisión de producción no devolvió un token firmado")
	}
	if claims, cerr := ValidateJoinTokenByDID(token); cerr != nil || claims == nil || claims.ProjectID != rig.project.ID {
		t.Fatalf("el token firmado no nombra el proyecto %d: %v", rig.project.ID, cerr)
	}

	// Neither the signed grant nor either password may be echoed back in an
	// HTTP error body (INV-12). No secret is printed in a test message either.
	noSecrets := func(body string) {
		t.Helper()
		if strings.Contains(body, token) {
			t.Error("el cuerpo de la respuesta contiene el token firmado")
		}
		if strings.Contains(body, hostedPass) || strings.Contains(body, explicitPass) {
			t.Error("el cuerpo de la respuesta contiene una contraseña")
		}
	}

	// 1. The remote row is born empty: exactly the state that produced the
	// 401 loop on a clean install. This assertion precedes every POST.
	local := t.TempDir()
	if err := collabDB.AddRemoteProject(rig.custURL, rig.project.Name, rig.project.ID,
		local, "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := collabDB.GetRemoteProject(rig.custURL, rig.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rp.Username != "" || rp.Password != "" {
		t.Fatalf("la fila limpia nació con credenciales (USUARIO=%q CLAVE=%q)", rp.Username, rp.Password)
	}

	// 2. Reconnect through the real mux with the signed token and no Basic
	// pair in the body. The POST must store the grant and invent no pair.
	saveBody := map[string]interface{}{
		"server_url":   rig.custURL,
		"project_id":   rig.project.ID,
		"project_name": rig.project.Name,
		"folder_path":  "/",
		"access":       "rw",
		"username":     "",
		"password":     "",
		"local_path":   local,
		"token":        token,
	}
	save := postMuxJSON(t, collabMux, "/api/remote-projects", saveBody, collabCookie)
	if save.Code != http.StatusCreated {
		t.Fatalf("estado al reconectar = %d", save.Code)
	}
	noSecrets(save.Body.String())
	var saved struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(save.Body).Decode(&saved); err != nil || saved.ID == 0 {
		t.Fatalf("el POST no devolvió un id utilizable: %v", err)
	}
	if saved.ID != int64(rp.ID) {
		t.Fatalf("el POST creó una fila duplicada %d, quería reutilizar %d", saved.ID, rp.ID)
	}
	storedToken, err := collabDB.GetRemoteProjectInviteToken(saved.ID)
	if err != nil || strings.TrimSpace(storedToken) != token {
		t.Fatalf("el token guardado no es el grant firmado (coincide=%v, error=%v)",
			err == nil && strings.TrimSpace(storedToken) == token, err)
	}
	afterPost, err := collabDB.GetRemoteProjectByID(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterPost.Username != "" || afterPost.Password != "" {
		t.Fatalf("el POST inventó credenciales (USUARIO=%q CLAVE=%q)", afterPost.Username, afterPost.Password)
	}

	// 3. A real Bearer pull through the custodian mux hands out EXACTLY the
	// pair emitted at host time; the production client stores it on the row.
	client := &SyncClient{Database: collabDB}
	pullRP, err := collabDB.GetRemoteProjectByID(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.PullChanges(pullRP, op.ID); err != nil {
		t.Fatalf("primer pull con el token de lectura firmado: %v", err)
	}
	if !rig.bearerPull.Load() {
		t.Fatal("la cabecera Bearer no llegó al mux real en /api/sync/pull")
	}
	pulled, err := collabDB.GetRemoteProjectByID(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if pulled.Username != hostedUser || pulled.Password != hostedPass {
		t.Fatalf("el par hosted_* no llegó en el pull con token (usuario coincide=%v, clave coincide=%v)",
			pulled.Username == hostedUser, pulled.Password == hostedPass)
	}

	// 5. Re-register with empty credentials and a different destination. The
	// empty-credentials guard in server_remote.go:934-941 keeps the stored
	// pair while the connection is retargeted to the current custodian URL.
	retargetURL := rig.custURL + "/retarget"
	retargetBody := map[string]interface{}{
		"server_url":   retargetURL,
		"project_id":   rig.project.ID,
		"project_name": rig.project.Name,
		"folder_path":  "/",
		"access":       "rw",
		"username":     "",
		"password":     "",
		"local_path":   t.TempDir(),
		"token":        token,
	}
	repeat := postMuxJSON(t, collabMux, "/api/remote-projects", retargetBody, collabCookie)
	if repeat.Code != http.StatusCreated {
		t.Fatalf("estado al repetir la reconexión = %d", repeat.Code)
	}
	noSecrets(repeat.Body.String())
	repeatRP, err := collabDB.GetRemoteProjectByID(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if repeatRP.Username != hostedUser || repeatRP.Password != hostedPass {
		t.Fatalf("el POST con credenciales vacías borró el par (usuario coincide=%v, clave coincide=%v)",
			repeatRP.Username == hostedUser, repeatRP.Password == hostedPass)
	}
	if strings.TrimSuffix(repeatRP.ServerURL, "/") != strings.TrimSuffix(retargetURL, "/") {
		t.Fatalf("server_url = %q, quería el retargeting a %q", repeatRP.ServerURL, retargetURL)
	}

	// 6. An explicit, non-empty pair still updates the row: the preservation
	// guard did not break the creation/explicit credential path.
	explicitBody := map[string]interface{}{
		"server_url":   retargetURL,
		"project_id":   rig.project.ID,
		"project_name": rig.project.Name,
		"folder_path":  "/",
		"access":       "rw",
		"username":     explicitUser,
		"password":     explicitPass,
		"token":        token,
	}
	explicit := postMuxJSON(t, collabMux, "/api/remote-projects", explicitBody, collabCookie)
	if explicit.Code != http.StatusCreated {
		t.Fatalf("estado al guardar credenciales explícitas = %d", explicit.Code)
	}
	noSecrets(explicit.Body.String())
	explicitRP, err := collabDB.GetRemoteProjectByID(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if explicitRP.Username != explicitUser || explicitRP.Password != explicitPass {
		t.Fatalf("el POST con credenciales explícitas no actualizó la fila (usuario coincide=%v, clave coincide=%v)",
			explicitRP.Username == explicitUser, explicitRP.Password == explicitPass)
	}

	// 7. The signed token is a read-only grant for ONE project. Reuse the
	// `bearer` helper and the write-route table of token_read_auth_test.go
	// instead of reimplementing Ed25519 verification or the auth chain.
	do := func(method, path string, body io.Reader, auth func(*http.Request)) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, rig.custURL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		if auth != nil {
			auth(req)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(data)
	}

	otherPID := strconv.FormatInt(rig.other.ID, 10)
	status, data := do(http.MethodPost, "/api/sync/pull",
		strings.NewReader(`{"project_id":`+otherPID+`,"since":""}`), bearer(token))
	if status != http.StatusForbidden || !strings.Contains(data, "el token solo autoriza este proyecto") {
		t.Fatalf("pull de otro proyecto con el token = %d; quería 403 con error de alcance", status)
	}
	noSecrets(data)

	// B+C write-grant contract (INV-01/04/16): a verified scoped rw Bearer
	// token is a real write grant for its project and parks the change; it is
	// NOT a grant on /api/sync/decide or /api/sync/upload/init.
	var pushBody bytes.Buffer
	pushMW := multipart.NewWriter(&pushBody)
	_ = pushMW.WriteField("project_id", strconv.FormatInt(rig.project.ID, 10))
	_ = pushMW.WriteField("instance_id", "inst-clean-rejoin")
	_ = pushMW.WriteField("instance_name", "Colaborador por token")
	pushPath := "token-rejoin-clip.mov"
	pushContent := []byte("token rejoin content")
	pushOps, _ := json.Marshal([]sync.Op{{Type: "upload", Path: pushPath, Size: int64(len(pushContent))}})
	_ = pushMW.WriteField("ops", string(pushOps))
	pushManifest := sync.Manifest{pushPath: {Hash: "tokenrejoinhash", Size: int64(len(pushContent)), MTime: 1}}
	_ = pushMW.WriteField("manifest", pushManifest.Marshal())
	part, err := pushMW.CreateFormFile(pushPath, pushPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(pushContent); err != nil {
		t.Fatal(err)
	}
	_ = pushMW.Close()
	pushReq, err := http.NewRequest(http.MethodPost, rig.custURL+"/api/sync/push", &pushBody)
	if err != nil {
		t.Fatal(err)
	}
	pushReq.Header.Set("Content-Type", pushMW.FormDataContentType())
	pushReq.Header.Set("Authorization", "Bearer "+token)
	pushResp, err := http.DefaultClient.Do(pushReq)
	if err != nil {
		t.Fatal(err)
	}
	pushData, _ := io.ReadAll(pushResp.Body)
	pushResp.Body.Close()
	if pushResp.StatusCode != http.StatusOK {
		t.Fatalf("push con token rw = %d: %s", pushResp.StatusCode, string(pushData))
	}
	noSecrets(string(pushData))
	pushPending, err := rig.custodian.database.GetPendingChanges(rig.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	pushFound := false
	for _, p := range pushPending {
		if p.TargetPath != pushPath {
			continue
		}
		pushFound = true
		if p.Status == "applied" {
			t.Fatalf("cambio por token aplicado sin decisión de la autoridad: %#v", p)
		}
		var pstate string
		if err := rig.custodian.database.QueryRow(`SELECT state FROM parking WHERE id = ?`, p.ID).Scan(&pstate); err != nil {
			t.Fatal(err)
		}
		if pstate != "parked" {
			t.Fatalf("estado canónico del cambio por token = %q, quería parked", pstate)
		}
	}
	if !pushFound {
		t.Fatalf("push por token no dejó cambio parkado para %q: %#v", pushPath, pushPending)
	}

	for _, tc := range []struct {
		method string
		path   string
		body   io.Reader
	}{
		{http.MethodPost, "/api/sync/decide", strings.NewReader("{}")},
		{http.MethodPost, "/api/sync/upload/init", strings.NewReader("{}")},
	} {
		status, data := do(tc.method, tc.path, tc.body, bearer(token))
		if status >= http.StatusOK && status < http.StatusMultipleChoices {
			t.Errorf("%s %s con Bearer = %d, nunca debió ser 2xx", tc.method, tc.path, status)
		}
		if status != http.StatusUnauthorized && status != http.StatusForbidden {
			t.Errorf("%s %s con Bearer = %d, quería 401 o 403", tc.method, tc.path, status)
		}
		noSecrets(data)
	}

	// 8. Contrast: writing needs the custodian-issued Basic pair, never the
	// token. `pulled` still holds that pair and the original custodian URL.
	// The push lands parked in the custodian; the authority decides later.
	if err := os.WriteFile(filepath.Join(pulled.LocalPath, "clip.mov"), []byte("cambio del colaborador"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := client.PushChanges(pulled)
	if err != nil {
		t.Fatalf("push con el par Basic hosted_*: %v", err)
	}
	if n == 0 {
		t.Fatal("el push con Basic Auth no produjo operaciones")
	}
	pending, err := rig.custodian.database.GetPendingChanges(rig.project.ID)
	if err != nil || len(pending) == 0 {
		t.Fatalf("el custodio no recibió cambios pendientes: %#v (%v)", pending, err)
	}
	found := false
	for _, p := range pending {
		if p.TargetPath != "clip.mov" {
			continue
		}
		found = true
		if p.Status == "applied" {
			t.Fatalf("el cambio fue aplicado sin decisión de la autoridad: %#v", p)
		}
		var state string
		if err := rig.custodian.database.QueryRow(`SELECT state FROM parking WHERE id = ?`, p.ID).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state != "parked" {
			t.Fatalf("estado canónico del cambio = %q, quería parked", state)
		}
	}
	if !found {
		t.Fatalf("el cambio enviado no quedó parkado para la autoridad: %#v", pending)
	}
}
