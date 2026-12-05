package server

// 23.20 audit: this replay starts from a brand-new database and drives the
// authority-signed token through the real registerRoutes mux with real gate,
// Basic and Bearer auth. Older join tests seeded username/password into
// remote_projects and reported the 401 bug as fixed; on a clean install the
// row is born without a pair and the write only works after the token-
// authenticated pull hands out the custodian-issued pair (D-01/D-04).

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/sync"
)

func TestCleanStateJoin(t *testing.T) {
	rig := bootHostedTransportRig(t)

	// The custodian mints its hosted Basic pair when it starts hosting. The
	// same pair must be handed out on the read token later; add its user as a
	// project member so the final push is authorised as a writer.
	hostedUser, hostedPass, err := ensureHostedSyncCredentials(rig.custodian.database, rig.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	setUser, _ := rig.custodian.database.GetSetting(hostedSyncUserKey(rig.project.ID))
	setPass, _ := rig.custodian.database.GetSetting(hostedSyncPassKey(rig.project.ID))
	if setUser != hostedUser || setPass != hostedPass {
		t.Fatalf("el par hosted_* en settings no coincide (usuario=%v, clave=%v)", setUser == hostedUser, setPass == hostedPass)
	}
	hostedIdentity, err := rig.custodian.database.GetUser(hostedUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := rig.custodian.database.AddProjectMember(rig.project.ID, hostedIdentity.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	// A fresh collaborator node: operator, identity, real mux and real gate
	// cookie. No credentials are seeded anywhere.
	collab := bootReadinessServer(t)
	collabDB := collab.database
	op, err := collabDB.CreateUser("clean_state_join_op", "pass", "admin", 0)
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

	// Mint through the production share endpoint on the authority, addressed
	// to this collaborator's DID and naming the custodian. No helper with
	// empty claims is used for the flow itself.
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
		t.Fatalf("la emisión de producción no devolvió un token firmado (segmentos=%d)", len(strings.Split(token, ".")))
	}
	if claims, cerr := ValidateJoinTokenByDID(token); cerr != nil || claims == nil || claims.ProjectID != rig.project.ID {
		t.Fatalf("el token firmado no verifica o no nombra el proyecto %d: %v", rig.project.ID, cerr)
	}

	// The row starts empty — the exact state that made production answer 401.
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
		t.Fatalf("la fila limpia nació con credenciales: usuario=%v clave=%v", rp.Username != "", rp.Password != "")
	}
	if err := collabDB.SetRemoteProjectInviteToken(int64(rp.ID), token); err != nil {
		t.Fatal(err)
	}

	// preview-join with a dead authority so the signed offline grant is the
	// credential that addresses the custodian (PRODUCT "entrega diferida").
	dead := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	deadURL := dead.URL
	dead.Close()
	preview := postMuxJSON(t, collabMux, "/api/remote-projects/preview-join", map[string]interface{}{
		"token": token, "tc_addr": "", "tc_port": 0, "server_url": deadURL,
	}, collabCookie)
	if preview.Code != http.StatusOK {
		t.Fatalf("estado de preview-join = %d", preview.Code)
	}
	var joined struct {
		ProjectID  int64  `json:"project_id"`
		ServerURL  string `json:"server_url"`
		FolderPath string `json:"folder_path"`
		Access     string `json:"access"`
		TcAddr     string `json:"tc_addr"`
		TcPort     int    `json:"tc_port"`
	}
	if err := json.NewDecoder(preview.Body).Decode(&joined); err != nil {
		t.Fatal(err)
	}
	if joined.ProjectID != rig.project.ID || !strings.EqualFold(strings.TrimSuffix(joined.ServerURL, "/"), strings.TrimSuffix(rig.custURL, "/")) {
		t.Fatalf("preview-join = proyecto %d en %q, quería %d en %q", joined.ProjectID, joined.ServerURL, rig.project.ID, rig.custURL)
	}
	if joined.FolderPath == "" || joined.Access == "" {
		t.Fatalf("preview-join sin carpeta/acceso: %+v", joined)
	}

	// Register the SAME row over the real mux with the signed token and with
	// no Basic pair; the reconnect guard must preserve the empty credentials.
	saveBody := map[string]interface{}{
		"server_url":   joined.ServerURL,
		"project_id":   joined.ProjectID,
		"project_name": rig.project.Name,
		"folder_path":  joined.FolderPath,
		"access":       joined.Access,
		"tailcat_addr": joined.TcAddr,
		"tailcat_port": joined.TcPort,
		"token":        token,
	}
	save := postMuxJSON(t, collabMux, "/api/remote-projects", saveBody, collabCookie)
	if save.Code != http.StatusCreated {
		t.Fatalf("estado al registrar = %d", save.Code)
	}
	var saved struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(save.Body).Decode(&saved); err != nil || saved.ID == 0 {
		t.Fatalf("el registro no devolvió id: %v", err)
	}
	if saved.ID != int64(rp.ID) {
		t.Fatalf("el POST creó una fila duplicada %d, quería reutilizar %d", saved.ID, rp.ID)
	}
	storedToken, err := collabDB.GetRemoteProjectInviteToken(saved.ID)
	if err != nil || strings.TrimSpace(storedToken) != token {
		t.Fatalf("el token guardado no coincide con el firmado (longitud=%d, err=%v)", len(storedToken), err)
	}
	afterPost, err := collabDB.GetRemoteProjectByID(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterPost.Username != "" || afterPost.Password != "" {
		t.Fatalf("el POST inventó credenciales: usuario=%v clave=%v", afterPost.Username != "", afterPost.Password != "")
	}
	// AddRemoteProject's fourth argument is the project-relative folder, not
	// the local mirror; bind the real workspace before the first pull.
	if err := collabDB.UpdateRemoteProjectLocalPath(saved.ID, local); err != nil {
		t.Fatal(err)
	}

	// Pull with a real Bearer header through the real mux. The custodian only
	// releases its already-issued hosted pair on a token-authenticated read.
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
		t.Fatalf("el par hosted_* no llegó en el pull con token (usuario coincide=%v, clave coincide=%v)", pulled.Username == hostedUser, pulled.Password == hostedPass)
	}

	// B+C write-grant contract (INV-01/04/16): the verified token is a
	// single-project rw write grant. The boundary is project scoping
	// (foreign project -> 403) and INV-04 (parked until the authority
	// decides), so a well-formed token push must not be expected to answer 401.
	bearer := func(tok string) func(*http.Request) {
		return func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+tok) }
	}
	do := func(method, path string, body io.Reader, auth func(*http.Request)) (int, []byte) {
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
		return resp.StatusCode, data
	}
	otherPID := strconv.FormatInt(rig.other.ID, 10)
	status, _ := do(http.MethodPost, "/api/sync/pull",
		strings.NewReader(`{"project_id":`+otherPID+`,"since":""}`), bearer(token))
	if status != http.StatusForbidden {
		t.Fatalf("pull de otro proyecto con el token = %d, quería 403", status)
	}

	var pushBody bytes.Buffer
	pushMW := multipart.NewWriter(&pushBody)
	_ = pushMW.WriteField("project_id", strconv.FormatInt(rig.project.ID, 10))
	_ = pushMW.WriteField("instance_id", "inst-clean-join")
	_ = pushMW.WriteField("instance_name", "Colaborador por token")
	pushPath := "token-join-clip.mov"
	pushContent := []byte("token join content")
	pushOps, _ := json.Marshal([]sync.Op{{Type: "upload", Path: pushPath, Size: int64(len(pushContent))}})
	_ = pushMW.WriteField("ops", string(pushOps))
	pushManifest := sync.Manifest{pushPath: {Hash: "tokenjoinhash", Size: int64(len(pushContent)), MTime: 1}}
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

	// The reconnect guard must not blank the pair once it has been stored.
	repeat := postMuxJSON(t, collabMux, "/api/remote-projects", saveBody, collabCookie)
	if repeat.Code != http.StatusCreated {
		t.Fatalf("estado al repetir el registro = %d", repeat.Code)
	}
	repeatRP, err := collabDB.GetRemoteProjectByID(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if repeatRP.Username != hostedUser || repeatRP.Password != hostedPass {
		t.Fatalf("el POST repetido borró el par (usuario coincide=%v, clave coincide=%v)", repeatRP.Username == hostedUser, repeatRP.Password == hostedPass)
	}

	// A Basic-Auth push with the stored pair is parked by the custodian, never
	// applied: the authority has not decided anything (INV-04/12).
	if err := os.WriteFile(filepath.Join(local, "clip.mov"), []byte("collaborator cut"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := client.PushChanges(repeatRP)
	if err != nil {
		t.Fatalf("push con Basic Auth del par hosted_*: %v", err)
	}
	if n == 0 {
		t.Fatal("el push no produjo operaciones")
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
