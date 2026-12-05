package server

// 23.20 audit: the first hosted copy used to be proved only by a direct
// ProjectJoinAcceptHandler call. This replay uses the two-node rig with a real
// mux, a real gate cookie and a real Bearer pull, starts with a row that has no
// Basic pair, and shows that a custodian with the authority asleep only serves
// and parks — it never mints a new credential or approves anything (D-02/04).

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func TestCleanStateFirstHostedCopy(t *testing.T) {
	rig := bootHostedTransportRig(t)

	// 1. The custodian issues its own hosted Basic pair at host time. It is
	// stable across repeated attempts: hosting never mints a second credential
	// (INV-01/10). The sync user must be a project member to be able to write.
	hostedUser, hostedPass, err := ensureHostedSyncCredentials(rig.custodian.database, rig.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if hostedUser == "" || hostedPass == "" {
		t.Fatal("el custodio emitió un par hosted_* vacío")
	}
	againUser, againPass, err := ensureHostedSyncCredentials(rig.custodian.database, rig.project.ID)
	if err != nil || againUser != hostedUser || againPass != hostedPass {
		t.Fatalf("el par hosted_* no es estable (usuario=%v, clave=%v, err=%v)", againUser == hostedUser, againPass == hostedPass, err)
	}
	hostedIdentity, err := rig.custodian.database.GetUser(hostedUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := rig.custodian.database.AddProjectMember(rig.project.ID, hostedIdentity.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	// The authority signs the invite through its production share endpoint,
	// addressed to the accepting custodian's DID and naming that custodian.
	mintBody, _ := json.Marshal(map[string]interface{}{
		"project_id":      rig.project.ID,
		"folder_path":     "/",
		"access":          "rw",
		"peer_server_url": rig.custURL,
		"joiner_did":      rig.custIdent.UserID,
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
	claims, err := ValidateJoinTokenByDID(token)
	if err != nil || claims == nil || claims.ProjectID != rig.project.ID ||
		!strings.EqualFold(claims.Audience, rig.custIdent.UserID) {
		t.Fatalf("el grant no nombra el proyecto %d para el custodio: %v", rig.project.ID, err)
	}

	// 2. A clean custodian node has no remote row with a seeded pair yet.
	if existing, findErr := rig.custodian.database.GetRemoteProjectByProjectID(rig.project.ID); findErr == nil && existing != nil {
		if existing.Username != "" || existing.Password != "" {
			t.Fatalf("la BD limpia del custodio ya traía credenciales: usuario=%v clave=%v", existing.Username != "", existing.Password != "")
		}
	}

	// The accept tail runs in a goroutine. Stub its pull so the FIRST copy is
	// deliberately empty and observe that RequestImmediatePull is scheduled;
	// the real Bearer pull below then delivers the canonical bytes.
	sc := rig.custodian.syncClient
	if sc == nil {
		t.Fatal("el custodio no tiene cliente de sincronización")
	}
	sc.pullNow = make(chan int64, 8)
	rig.custodian.network.testPullChanges = func(*db.RemoteProject, int64) (int, error) {
		return 0, nil // empty first copy → runAcceptPullTail must retry immediately
	}

	// 3. The authority goes down BEFORE the custodian accepts: the custodian
	// only stores and serves, it does not approve (INV-01/02).
	rig.ownerSrv.Close()
	share, err := rig.custodian.database.CreateIncomingShare(token, "Autoridad", "http://127.0.0.1:1",
		rig.project.ID, rig.project.Name, "/", "rw", time.Now().Add(30*time.Minute), "", 0, rig.ownerIdent.UserID)
	if err != nil {
		t.Fatal(err)
	}
	acceptBody, _ := json.Marshal(map[string]interface{}{
		"share_id":   share.ID,
		"local_path": mustAcceptDir(t, "clean-state-first-hosted-copy"),
	})
	acceptReq := httptest.NewRequest(http.MethodPost, "/api/network/shares/accept", bytes.NewReader(acceptBody))
	acceptReq.Header.Set("Content-Type", "application/json")
	acceptReq.AddCookie(&http.Cookie{Name: gateCookieName, Value: rig.custCookie})
	acceptRec := httptest.NewRecorder()
	rig.custMux.ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("estado al aceptar con la autoridad apagada = %d", acceptRec.Code)
	}

	// 4. The empty first copy must wake the auto-sync loop instead of leaving
	// an empty hosted folder behind (network_readiness.go:2165-2168).
	select {
	case rpID := <-sc.pullNow:
		if rpID <= 0 {
			t.Fatalf("RequestImmediatePull encoló id %d, quería el de la fila remota", rpID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RequestImmediatePull no se disparó tras el primer pull vacío")
	}
	rp, err := rig.custodian.database.GetRemoteProjectByProjectID(rig.project.ID)
	if err != nil || rp == nil {
		t.Fatalf("fila remota tras accept: %v", err)
	}
	if rp.Username != "" || rp.Password != "" {
		t.Fatalf("el accept sembró credenciales en la fila remota: usuario=%v clave=%v", rp.Username != "", rp.Password != "")
	}
	stored, err := rig.custodian.database.GetRemoteProjectInviteToken(int64(rp.ID))
	if err != nil || stored != token {
		t.Fatalf("el accept no guardó el grant firmado (coincide=%v, err=%v)", stored == token, err)
	}

	// The subsequent Bearer pull goes through the real mux and returns the
	// canonical bytes of the tree the custodian hosts (sha256 + upload op).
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
	pid := strconv.FormatInt(rig.project.ID, 10)
	status, data := do(http.MethodPost, "/api/sync/pull",
		strings.NewReader(`{"project_id":`+pid+`,"since":""}`), bearer(token))
	if status != http.StatusOK {
		t.Fatalf("pull con Bearer = %d", status)
	}
	var pulled struct {
		Manifest string `json:"manifest"`
		Ops      []struct {
			Type string `json:"type"`
			Path string `json:"path"`
			Size int64  `json:"size"`
		} `json:"ops"`
		WriteUsername string `json:"write_username"`
		WritePassword string `json:"write_password"`
	}
	if err := json.Unmarshal(data, &pulled); err != nil {
		t.Fatalf("no se pudo decodificar el pull: %v", err)
	}
	sum := sha256.Sum256(rig.content)
	wantHash := hex.EncodeToString(sum[:])
	var entries map[string]struct {
		Hash string `json:"h"`
		Size int64  `json:"s"`
	}
	if err := json.Unmarshal([]byte(pulled.Manifest), &entries); err != nil {
		t.Fatalf("no se pudo decodificar el manifiesto: %v", err)
	}
	entry, ok := entries["clip.mov"]
	if !ok || entry.Hash != wantHash || entry.Size != int64(len(rig.content)) {
		t.Fatalf("entrada clip.mov = %+v (presente=%v), quería sha256=%s tamaño=%d", entry, ok, wantHash, len(rig.content))
	}
	opFound := false
	for _, op := range pulled.Ops {
		if op.Type == "upload" && op.Path == "clip.mov" && op.Size == int64(len(rig.content)) {
			opFound = true
		}
	}
	if !opFound {
		t.Fatal("el pull no entregó la primera copia canónica")
	}

	// 5. The write pair handed out is EXACTLY the one emitted at host time —
	// no new credential was minted while the authority was asleep (D-02).
	if pulled.WriteUsername != hostedUser || pulled.WritePassword != hostedPass {
		t.Fatalf("el pull entregó un par distinto al emitido al alojar (usuario coincide=%v, clave coincide=%v)", pulled.WriteUsername == hostedUser, pulled.WritePassword == hostedPass)
	}

	// The production client stores that pair on the token-authenticated read,
	// and a later Basic push is still parked: the custodian has no approval
	// handler and does not apply anything (INV-04/12).
	operatorID, err := rig.custodian.database.GetOperatorUserID()
	if err != nil || operatorID <= 0 {
		t.Fatalf("operador del custodio no resuelto: %v", err)
	}
	client := &SyncClient{Database: rig.custodian.database}
	if _, err := client.PullChanges(rp, operatorID); err != nil {
		t.Fatalf("pull del cliente con el grant firmado: %v", err)
	}
	fresh, err := rig.custodian.database.GetRemoteProjectByID(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Username != hostedUser || fresh.Password != hostedPass {
		t.Fatalf("el cliente no guardó el par entregado (usuario=%v clave=%v)", fresh.Username != "", fresh.Password != "")
	}
	if err := os.WriteFile(filepath.Join(fresh.LocalPath, "clip.mov"), []byte("cambio del colaborador"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := client.PushChanges(fresh)
	if err != nil {
		t.Fatalf("push con Basic Auth del par emitido: %v", err)
	}
	if n == 0 {
		t.Fatal("el push no produjo operaciones")
	}
	pending, err := rig.custodian.database.GetPendingChanges(rig.project.ID)
	if err != nil || len(pending) == 0 {
		t.Fatalf("el custodio no parkó el cambio: %#v (%v)", pending, err)
	}
	found := false
	for _, p := range pending {
		if p.TargetPath != "clip.mov" {
			continue
		}
		found = true
		if p.Status == "applied" {
			t.Fatalf("el custodio aplicó el cambio sin decisión de la autoridad: %#v", p)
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
		t.Fatalf("el cambio del colaborador no quedó parkado: %#v", pending)
	}
}
