package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"espejosync/internal/db"
)

// Fixture del hub "Conexiones viables" (R22-07): owner con tres proyectos
// (projA = el consultado, projB y projC = fuentes de candidatos) y tres
// usuarios con distinta afiliación:
//   - collab1: solo en projB → candidato para projA
//   - collab2: en projA y projB → NO candidato (ya es miembro de projA)
//   - collab3: en projB y projC → candidato, debe aparecer UNA sola vez
func newKnownMembersFixture(t *testing.T) (*KnownMembersHandler, int64, int64, int64, int64, int64) {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	projA, err := d.CreateProject("projA", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	projB, err := d.CreateProject("projB", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	projC, err := d.CreateProject("projC", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	collab1, err := d.CreateUser("collab1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab2, err := d.CreateUser("collab2", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab3, err := d.CreateUser("collab3", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	addOrFatal := func(projectID, userID int64, access string) {
		t.Helper()
		if err := d.AddProjectMember(projectID, userID, "/", access); err != nil {
			t.Fatal(err)
		}
	}
	addOrFatal(projA.ID, owner.ID, "rw")
	addOrFatal(projB.ID, owner.ID, "rw")
	addOrFatal(projB.ID, collab1.ID, "rw")
	addOrFatal(projA.ID, collab2.ID, "rw")
	addOrFatal(projB.ID, collab2.ID, "rw")
	addOrFatal(projB.ID, collab3.ID, "rw")
	addOrFatal(projC.ID, collab3.ID, "rw")

	h := &KnownMembersHandler{Database: d}
	return h, owner.ID, projA.ID, collab1.ID, collab2.ID, collab3.ID
}

func getKnownMembers(t *testing.T, h *KnownMembersHandler, userID, projectID int64) *httptest.ResponseRecorder {
	t.Helper()
	req := reqWithUser("GET", "/api/projects/known-members?project_id="+strconv.FormatInt(projectID, 10), "", userID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestKnownMembers_HappyPath(t *testing.T) {
	h, ownerID, projAID, collab1ID, collab2ID, collab3ID := newKnownMembersFixture(t)

	rec := getKnownMembers(t, h, ownerID, projAID)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var members []struct {
		UserID      int64  `json:"user_id"`
		Username    string `json:"username"`
		ProjectID   int64  `json:"project_id"`
		ProjectName string `json:"project_name"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&members); err != nil {
		t.Fatal(err)
	}

	got := map[int64]string{}
	for _, m := range members {
		got[m.UserID] = m.Username
	}

	// collab1 (solo en projB) es candidato; collab2 (ya miembro de projA), el
	// propio owner y cualquiera ajeno quedan fuera.
	if _, ok := got[collab1ID]; !ok {
		t.Errorf("collab1 should be a candidate, got %v", got)
	}
	if _, ok := got[collab2ID]; ok {
		t.Error("collab2 is already a member of projA and must be excluded")
	}
	if _, ok := got[ownerID]; ok {
		t.Error("the owner himself must never appear as a candidate")
	}

	// collab3 aparece una sola vez pese a estar en projB y projC.
	count := 0
	for _, m := range members {
		if m.UserID == collab3ID {
			count++
		}
	}
	if count != 1 {
		t.Errorf("collab3 must appear exactly once (dedupe), got %d", count)
	}

	// Cada candidato lleva su proyecto origen para la UI.
	if len(members) > 0 && members[0].ProjectName == "" {
		t.Error("candidate rows must carry the origin project name")
	}
}

// 22-20: la lista se ordena por última actividad (activity_log) y los
// candidatos con invitación pendiente activa (used=0, sin expirar) al
// proyecto consultado desaparecen de la lista.
func TestKnownMembers_OrderedByLastActivity(t *testing.T) {
	h, ownerID, projAID, collab1ID, _, collab3ID := newKnownMembersFixture(t)

	// collab1 sin actividad; collab3 con actividad antigua. Luego le damos
	// a collab1 la más reciente: debe encabezar la lista.
	if err := h.Database.LogActivity(collab3ID, "upload", "viejo.txt", ""); err != nil {
		t.Fatal(err)
	}
	rec := getKnownMembers(t, h, ownerID, projAID)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var before []struct {
		UserID       int64  `json:"user_id"`
		LastActivity string `json:"last_activity"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&before); err != nil {
		t.Fatal(err)
	}
	if len(before) == 0 {
		t.Fatal("expected candidates, got none")
	}
	if before[0].UserID != collab3ID || before[0].LastActivity == "" {
		t.Fatalf("collab3 should lead with a last_activity, got %+v", before)
	}

	if err := h.Database.LogActivity(collab1ID, "upload", "nuevo.txt", ""); err != nil {
		t.Fatal(err)
	}
	rec = getKnownMembers(t, h, ownerID, projAID)
	var after []struct {
		UserID       int64  `json:"user_id"`
		LastActivity string `json:"last_activity"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&after); err != nil {
		t.Fatal(err)
	}
	if len(after) == 0 || after[0].UserID != collab1ID || after[0].LastActivity == "" {
		t.Fatalf("most recently active candidate must come first, got %+v", after)
	}
}

func TestKnownMembers_ExcludesPendingInvite(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	owner, _ := d.CreateUser("owner", "pass", "user", 0)
	projA, _ := d.CreateProject("projA", "", "", owner.ID)
	projB, _ := d.CreateProject("projB", "", "", owner.ID)
	candidate, _ := d.CreateUser("candidate", "pass", "user", 0)

	for _, p := range []int64{projA.ID, projB.ID} {
		if err := d.AddProjectMember(p, owner.ID, "/", "rw"); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.AddProjectMember(projB.ID, candidate.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	h := &KnownMembersHandler{Database: d}

	// Sin invitación: el candidato aparece.
	rec := getKnownMembers(t, h, owner.ID, projA.ID)
	var listed []map[string]interface{}
	if err := json.NewDecoder(rec.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 {
		t.Fatalf("expected 1 candidate without a pending invite, got %+v", listed)
	}

	// Con invitación pendiente activa al proyecto consultado: desaparece.
	if _, err := d.CreateProjectInvite(projA.ID, owner.ID, &candidate.ID, "/", "rw", time.Now().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	rec = getKnownMembers(t, h, owner.ID, projA.ID)
	listed = nil
	if err := json.NewDecoder(rec.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 0 {
		t.Errorf("candidate with a pending invite must be excluded, got %+v", listed)
	}
}

// Fixture de "Mis conexiones" (22-20): owner con projA y projB.
//   - multi: miembro de projA (origen) y NO de projB → candidate a projB
//   - soloA: solo en projA → sin destinos, solo origen
//   - pending: miembro de projA con invitación pendiente a projB → projB no
//     es destino
type newConnectionsFixture struct {
	h         *ConnectionsHandler
	d         *db.Database
	ownerID   int64
	projAID   int64
	projBID   int64
	multiID   int64
	soloAID   int64
	pendingID int64
}

func newConnections(t *testing.T) newConnectionsFixture {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	projA, err := d.CreateProject("projA", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	projB, err := d.CreateProject("projB", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	users := map[string]int64{}
	for _, name := range []string{"multi", "soloA", "pending"} {
		u, err := d.CreateUser(name, "pass", "user", 0)
		if err != nil {
			t.Fatal(err)
		}
		users[name] = u.ID
	}
	for _, p := range []int64{projA.ID, projB.ID} {
		if err := d.AddProjectMember(p, owner.ID, "/", "rw"); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.AddProjectMember(projA.ID, users["multi"], "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(projA.ID, users["soloA"], "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(projA.ID, users["pending"], "/", "rw"); err != nil {
		t.Fatal(err)
	}
	// Invitación viva de projA hacia "pending": ya es miembro de projA, así
	// que la fila existe solo para exercised la exclusión por invite pendiente.
	pendingTarget := users["pending"]
	if _, err := d.CreateProjectInvite(projB.ID, owner.ID, &pendingTarget, "/", "rw", time.Now().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}

	return newConnectionsFixture{
		h:         &ConnectionsHandler{Database: d},
		d:         d,
		ownerID:   owner.ID,
		projAID:   projA.ID,
		projBID:   projB.ID,
		multiID:   users["multi"],
		soloAID:   users["soloA"],
		pendingID: users["pending"],
	}
}

func getConnections(t *testing.T, f newConnectionsFixture, userID int64) (*httptest.ResponseRecorder, []struct {
	UserID         int64  `json:"user_id"`
	DisplayName    string `json:"display_name"`
	LastActivity   string `json:"last_activity"`
	OriginProjects []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"origin_projects"`
	Targets []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"targets"`
}) {
	t.Helper()
	req := reqWithUser("GET", "/api/projects/connections", "", userID, "")
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	var out []struct {
		UserID         int64  `json:"user_id"`
		DisplayName    string `json:"display_name"`
		LastActivity   string `json:"last_activity"`
		OriginProjects []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"origin_projects"`
		Targets []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"targets"`
	}
	if rec.Code == http.StatusOK {
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
	}
	return rec, out
}

func TestKnownMembers_Connections_TargetsExcludeMembersAndPending(t *testing.T) {
	f := newConnections(t)

	rec, conns := getConnections(t, f, f.ownerID)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	byID := map[int64]int{}
	for i, c := range conns {
		byID[c.UserID] = i
	}

	// El owner no es su propia conexión.
	if _, ok := byID[f.ownerID]; ok {
		t.Error("owner must not appear as a connection")
	}

	multi, ok := byID[f.multiID]
	if !ok {
		t.Fatalf("multi should be a connection, got %+v", conns)
	}
	if len(conns[multi].OriginProjects) != 1 || conns[multi].OriginProjects[0].ID != f.projAID {
		t.Errorf("multi origin should be projA, got %+v", conns[multi].OriginProjects)
	}
	if len(conns[multi].Targets) != 1 || conns[multi].Targets[0].ID != f.projBID {
		t.Errorf("multi should be invitable to projB only, got %+v", conns[multi].Targets)
	}

	// soloA es miembro de projA y no tiene invitación viva: sí puede invitársele
	// a projB.
	soloA, ok := byID[f.soloAID]
	if !ok {
		t.Fatalf("soloA should be a connection, got %+v", conns)
	}
	if len(conns[soloA].Targets) != 1 || conns[soloA].Targets[0].ID != f.projBID {
		t.Errorf("soloA should be invitable to projB, got %+v", conns[soloA].Targets)
	}

	// pending tiene invitación viva a projB: deja de ser destino, pero sigue
	// apareciendo como conexión conocida.
	pend, ok := byID[f.pendingID]
	if !ok {
		t.Fatalf("pending should still appear as a connection, got %+v", conns)
	}
	for _, target := range conns[pend].Targets {
		if target.ID == f.projBID {
			t.Errorf("projB must not be a target while a pending invite exists: %+v", conns[pend].Targets)
		}
	}
}

func TestKnownMembers_Connections_OrderedByLastActivity(t *testing.T) {
	f := newConnections(t)

	if err := f.d.LogActivity(f.soloAID, "upload", "a.txt", ""); err != nil {
		t.Fatal(err)
	}
	_, first := getConnections(t, f, f.ownerID)
	if len(first) == 0 || first[0].UserID != f.soloAID || first[0].LastActivity == "" {
		t.Fatalf("soloA should lead with a last_activity, got %+v", first)
	}

	// multi pasa a ser el más activo y adelanta a soloA.
	if err := f.d.LogActivity(f.multiID, "upload", "b.txt", ""); err != nil {
		t.Fatal(err)
	}
	_, second := getConnections(t, f, f.ownerID)
	if len(second) == 0 || second[0].UserID != f.multiID {
		t.Fatalf("most recently active connection must come first, got %+v", second)
	}
}

func TestKnownMembers_Connections_EmptyAndMethod(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	owner, err := d.CreateUser("solo", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateProject("onlyproj", "", "", owner.ID); err != nil {
		t.Fatal(err)
	}
	f := newConnectionsFixture{h: &ConnectionsHandler{Database: d}, ownerID: owner.ID}

	rec, conns := getConnections(t, f, owner.ID)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(conns) != 0 {
		t.Errorf("expected no connections, got %+v", conns)
	}

	req := reqWithUser("POST", "/api/projects/connections", "", owner.ID, "")
	rec2 := httptest.NewRecorder()
	f.h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: expected 405, got %d", rec2.Code)
	}
}

// El endpoint de "Mis conexiones" pasa por el mux real (gate incluido): es la
// única forma de cazar que se registró la ruta y que el handler no quedó nil.
func TestKnownMembers_ConnectionsRouteWired(t *testing.T) {
	srv := bootReadinessServer(t)
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}

	// El gate resuelve el caller a operator_user_id; en una base recién
	// creada no existe, así que se fija aquí el mismo id que usa el middleware
	// como fallback.
	owner, err := srv.database.CreateUser("operator", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	operatorID, err := srv.database.GetOperatorUserID()
	if err != nil {
		t.Fatal(err)
	}
	projA, err := srv.database.CreateProject("projA", "", "", operatorID)
	if err != nil {
		t.Fatal(err)
	}
	projB, err := srv.database.CreateProject("projB", "", "", operatorID)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := srv.database.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []int64{projA.ID, projB.ID} {
		if err := srv.database.AddProjectMember(p, operatorID, "/", "rw"); err != nil {
			t.Fatal(err)
		}
	}
	if err := srv.database.AddProjectMember(projA.ID, collab.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/projects/connections", nil)
	req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from the registered route, got %d: %s", rec.Code, rec.Body.String())
	}
	var conns []struct {
		UserID  int64 `json:"user_id"`
		Targets []struct {
			ID int64 `json:"id"`
		} `json:"targets"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&conns); err != nil {
		t.Fatalf("invalid JSON: %v (%s)", err, rec.Body.String())
	}
	if len(conns) != 1 || conns[0].UserID != collab.ID {
		t.Fatalf("expected just the collaborator, got %+v", conns)
	}
	if len(conns[0].Targets) != 1 || conns[0].Targets[0].ID != projB.ID {
		t.Errorf("collaborator should be invitable to projB, got %+v", conns[0].Targets)
	}
}

func TestKnownMembers_NonOwner_403(t *testing.T) {
	h, _, projAID, collab1ID, _, _ := newKnownMembersFixture(t)

	// collab1 es miembro de projB pero NO owner de projA: el hub le responde
	// 403 — los candidatos se derivan de los proyectos del caller.
	rec := getKnownMembers(t, h, collab1ID, projAID)
	if rec.Code != http.StatusForbidden {
		t.Errorf("non-owner: expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestKnownMembers_Empty(t *testing.T) {
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	owner, err := d.CreateUser("solo", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("onlyproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	h := &KnownMembersHandler{Database: d}

	// Sin otros proyectos ni usuarios: lista vacía (no null).
	rec := getKnownMembers(t, h, owner.ID, proj.ID)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var members []map[string]interface{}
	if err := json.NewDecoder(rec.Body).Decode(&members); err != nil {
		t.Fatal(err)
	}
	if len(members) != 0 {
		t.Errorf("expected empty candidate list, got %v", members)
	}
}

func TestKnownMembers_BadRequest(t *testing.T) {
	h, ownerID, _, _, _, _ := newKnownMembersFixture(t)

	for name, qs := range map[string]string{
		"missing project_id": "",
		"bad project_id":     "project_id=abc",
	} {
		req := reqWithUser("GET", "/api/projects/known-members?"+qs, "", ownerID, "")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d: %s", name, rec.Code, rec.Body.String())
		}
	}

	// Método no soportado.
	req := reqWithUser("POST", "/api/projects/known-members?project_id=1", "", ownerID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: expected 405, got %d: %s", rec.Code, rec.Body.String())
	}
}
