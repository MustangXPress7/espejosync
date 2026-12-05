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

// Fixture para los tests de invitaciones: owner + proyecto + una invitación
// persistida directamente en la base (mismo camino que POST /api/projects/invites
// usa por debajo: AddShareInvite). Devuelve el handler y el invite.
func newInviteDeleteFixture(t *testing.T) (*db.Database, *ProjectInviteHandler, *db.User, *db.Project, *db.ProjectInvite) {
	t.Helper()
	d := newTestDB(t)
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	invite, err := d.CreateProjectInvite(proj.ID, owner.ID, nil, "/footage", "rw", time.Now().AddDate(0, 0, 7))
	if err != nil {
		t.Fatal(err)
	}
	h := &ProjectInviteHandler{Database: d, JoinSecret: []byte("testsecret")}
	return d, h, owner, proj, invite
}

func listInviteIDs(t *testing.T, d *db.Database, projectID int64) map[int64]bool {
	t.Helper()
	invites, err := d.ListProjectInvites(projectID)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[int64]bool{}
	for _, inv := range invites {
		ids[inv.ID] = true
	}
	return ids
}

func TestInviteDelete_Pending_OK(t *testing.T) {
	d, h, owner, proj, invite := newInviteDeleteFixture(t)
	defer d.Close()

	req := reqWithUser("DELETE", "/api/projects/invites?project_id="+strconv.FormatInt(proj.ID, 10)+"&invite_id="+strconv.FormatInt(invite.ID, 10), "", owner.ID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("delete pending: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if ids := listInviteIDs(t, d, proj.ID); ids[invite.ID] {
		t.Error("invite should be gone after successful delete")
	}
}

func TestInviteDelete_Accepted_409(t *testing.T) {
	d, h, owner, proj, invite := newInviteDeleteFixture(t)
	defer d.Close()

	// El colaborador aceptó: la invitación queda registrada como usada y el
	// owner no puede borrarla silenciosamente (loop de auditoría, R22-06).
	acceptor, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkProjectInviteUsed(invite.Token, acceptor.ID); err != nil {
		t.Fatal(err)
	}

	req := reqWithUser("DELETE", "/api/projects/invites?project_id="+strconv.FormatInt(proj.ID, 10)+"&invite_id="+strconv.FormatInt(invite.ID, 10), "", owner.ID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Errorf("delete accepted: expected 409, got %d: %s", rec.Code, rec.Body.String())
	}

	if ids := listInviteIDs(t, d, proj.ID); !ids[invite.ID] {
		t.Error("accepted invite must remain in the list (audit trail preserved)")
	}
}

func TestInviteDelete_NonOwner_403(t *testing.T) {
	d, h, _, proj, invite := newInviteDeleteFixture(t)
	defer d.Close()

	other, err := d.CreateUser("other", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	req := reqWithUser("DELETE", "/api/projects/invites?project_id="+strconv.FormatInt(proj.ID, 10)+"&invite_id="+strconv.FormatInt(invite.ID, 10), "", other.ID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("non-owner delete: expected 403, got %d: %s", rec.Code, rec.Body.String())
	}

	if ids := listInviteIDs(t, d, proj.ID); !ids[invite.ID] {
		t.Error("invite must survive a forbidden delete attempt")
	}
}

func TestInviteDelete_ForeignOrMissing_404(t *testing.T) {
	d, h, owner, proj, invite := newInviteDeleteFixture(t)
	defer d.Close()

	// Otra invitación perteneciente a OTRO proyecto del mismo owner: consultada
	// con project_id=proj debe responder 404 (el lookup está scopeado al
	// proyecto, sin sondeo de ids).
	projB, err := d.CreateProject("projB", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	otherInvite, err := d.CreateProjectInvite(projB.ID, owner.ID, nil, "/", "rw", time.Now().AddDate(0, 0, 7))
	if err != nil {
		t.Fatal(err)
	}

	for name, qs := range map[string]string{
		"cross-project id": "project_id=" + strconv.FormatInt(proj.ID, 10) + "&invite_id=" + strconv.FormatInt(otherInvite.ID, 10),
		"missing invite":   "project_id=" + strconv.FormatInt(proj.ID, 10) + "&invite_id=999999",
	} {
		req := reqWithUser("DELETE", "/api/projects/invites?"+qs, "", owner.ID, "")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: expected 404, got %d: %s", name, rec.Code, rec.Body.String())
		}
	}

	if ids := listInviteIDs(t, d, proj.ID); !ids[invite.ID] {
		t.Error("invite must survive failed delete attempts")
	}
}

func TestInviteDelete_MissingParams_400(t *testing.T) {
	d, h, owner, proj, invite := newInviteDeleteFixture(t)
	defer d.Close()

	for name, qs := range map[string]string{
		"no project_id":  "invite_id=" + strconv.FormatInt(invite.ID, 10),
		"no invite_id":   "project_id=" + strconv.FormatInt(proj.ID, 10),
		"both missing":   "",
		"bad project_id": "project_id=abc&invite_id=" + strconv.FormatInt(invite.ID, 10),
		"bad invite_id":  "project_id=" + strconv.FormatInt(proj.ID, 10) + "&invite_id=abc",
	} {
		req := reqWithUser("DELETE", "/api/projects/invites?"+qs, "", owner.ID, "")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d: %s", name, rec.Code, rec.Body.String())
		}
	}
}

// TestInviteUsedBy_RecordedOnAccept es el loop de auditoría completo: el owner
// crea una invitación (POST), un colaborador la acepta (join/accept) y la
// invitación queda marcada como usada con used_by/used_at = quién y cuándo.
func TestInviteUsedBy_RecordedOnAccept(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("auditproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	const joinSecret = "auditsecret"
	inviteHandler := &ProjectInviteHandler{Database: d, JoinSecret: []byte(joinSecret), ServerURL: "http://localhost:8080"}

	// 1) Owner crea la invitación share-link.
	createBody, _ := json.Marshal(map[string]interface{}{
		"project_id":  proj.ID,
		"folder_path": "/footage",
		"access":      "rw",
	})
	req := reqWithUser("POST", "/api/projects/invites", string(createBody), owner.ID, "application/json")
	rec := httptest.NewRecorder()
	inviteHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invite: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.Token == "" {
		t.Fatal("create invite returned empty token")
	}

	// 2) El colaborador acepta vía join/accept (caminos públicos sin gate).
	acceptBody, _ := json.Marshal(map[string]string{"token": created.Token, "display_name": "PC-Collab"})
	acceptRec := httptest.NewRecorder()
	joinHandler := &ProjectJoinAcceptHandler{Database: d, JoinSecret: []byte(joinSecret)}
	joinHandler.ServeHTTP(acceptRec, reqWithUser("POST", "/api/project/join/accept", string(acceptBody), 0, "application/json"))
	if acceptRec.Code != http.StatusOK {
		t.Fatalf("join/accept: expected 200, got %d: %s", acceptRec.Code, acceptRec.Body.String())
	}
	var joined struct {
		UserID int64 `json:"user_id"`
	}
	if err := json.NewDecoder(acceptRec.Body).Decode(&joined); err != nil {
		t.Fatal(err)
	}

	// 3) El listado del owner muestra used=true + used_by/used_at poblados.
	invites, err := d.ListProjectInvites(proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	var usedInvite *db.ProjectInvite
	for i := range invites {
		if invites[i].Token == created.Token {
			usedInvite = &invites[i]
			break
		}
	}
	if usedInvite == nil {
		t.Fatal("accepted invite not found in owner list")
	}
	if !usedInvite.Used {
		t.Error("invite must be marked used after accept")
	}
	if usedInvite.UsedBy == nil || *usedInvite.UsedBy != joined.UserID {
		t.Errorf("used_by must be the accepting user (%d), got %v", joined.UserID, usedInvite.UsedBy)
	}
	if usedInvite.UsedAt == nil {
		t.Error("used_at must be populated after accept")
	}

	// 4) La misma invitación aceptada no se puede borrar (409).
	delReq := reqWithUser("DELETE", "/api/projects/invites?project_id="+strconv.FormatInt(proj.ID, 10)+"&invite_id="+strconv.FormatInt(usedInvite.ID, 10), "", owner.ID, "")
	delRec := httptest.NewRecorder()
	inviteHandler.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusConflict {
		t.Errorf("delete accepted (full chain): expected 409, got %d: %s", delRec.Code, delRec.Body.String())
	}
}