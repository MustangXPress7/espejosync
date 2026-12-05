package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func TestProjectMembersHandler_List_Scoped(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// Create owner
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Create project
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Create member1
	member1, err := d.CreateUser("member1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	d.AddProjectMember(proj.ID, member1.ID, "/footage", "rw")

	// Create member2 (different project)
	member2, err := d.CreateUser("member2", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Create another project owned by member2
	_, err = d.CreateProject("proj2", "", "", member2.ID)
	if err != nil {
		t.Fatal(err)
	}

	h := &ProjectMembersHandler{Database: d}

	// Test 1: Owner can see members
	req := reqWithUser("GET", "/api/projects/members?project_id="+strconv.FormatInt(proj.ID, 10), "", owner.ID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("Owner list: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var members []db.ProjectMember
	json.NewDecoder(rec.Body).Decode(&members)
	if len(members) != 2 { // owner + member1
		t.Errorf("Owner should see 2 members, got %d", len(members))
	}

	// Test 2: Member can see members of their project
	req = reqWithUser("GET", "/api/projects/members?project_id="+strconv.FormatInt(proj.ID, 10), "", member1.ID, "")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("Member list: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	json.NewDecoder(rec.Body).Decode(&members)
	if len(members) != 2 {
		t.Errorf("Member should see 2 members, got %d", len(members))
	}

	// Test 3: Non-member cannot see members of another project
	req = reqWithUser("GET", "/api/projects/members?project_id="+strconv.FormatInt(proj.ID, 10), "", member2.ID, "")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("Non-member list: expected 403/404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestProjectInviteHandler_List_Scoped(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// Create owner
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Create project
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Create invite
	_, err = d.CreateProjectInvite(proj.ID, owner.ID, nil, "/footage", "rw", time.Now().AddDate(0, 0, 7))
	if err != nil {
		t.Fatal(err)
	}

	// Create non-owner user
	nonOwner, err := d.CreateUser("nonowner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	h := &ProjectInviteHandler{Database: d, JoinSecret: []byte("testsecret")}

	// Test 1: No project_id should be refused
	req := reqWithUser("GET", "/api/projects/invites", "", owner.ID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusForbidden {
		t.Errorf("No project_id: expected 400/403, got %d: %s", rec.Code, rec.Body.String())
	}

	// Test 2: Owner can see invites for their project
	req = reqWithUser("GET", "/api/projects/invites?project_id="+strconv.FormatInt(proj.ID, 10), "", owner.ID, "")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("Owner invites: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Test 3: Non-owner cannot see invites for another project
	req = reqWithUser("GET", "/api/projects/invites?project_id="+strconv.FormatInt(proj.ID, 10), "", nonOwner.ID, "")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("Non-owner invites: expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestProjectMembersHandler_Revoke_Self(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	member1, err := d.CreateUser("member1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	d.AddProjectMember(proj.ID, member1.ID, "/footage", "rw")

	h := &ProjectMembersHandler{Database: d}

	// Member can remove themselves
	req := reqWithUser("DELETE", "/api/projects/members?project_id="+strconv.FormatInt(proj.ID, 10)+"&user_id="+strconv.FormatInt(member1.ID, 10), "", member1.ID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("Self-revoke: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify member is removed
	members, err := d.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range members {
		if m.UserID == member1.ID {
			found = true
		}
	}
	if found {
		t.Error("Member should be removed after self-revoke")
	}

	// Verify user still exists
	user, err := d.GetUserByID(member1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != member1.ID {
		t.Error("User row should still exist after revoke")
	}
}

func TestProjectMembersHandler_Revoke_OwnerRemovesOther(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	member1, err := d.CreateUser("member1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	d.AddProjectMember(proj.ID, member1.ID, "/footage", "rw")

	h := &ProjectMembersHandler{Database: d}

	// Owner can remove another member
	req := reqWithUser("DELETE", "/api/projects/members?project_id="+strconv.FormatInt(proj.ID, 10)+"&user_id="+strconv.FormatInt(member1.ID, 10), "", owner.ID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("Owner revoke other: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify member is removed
	members, err := d.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range members {
		if m.UserID == member1.ID {
			found = true
		}
	}
	if found {
		t.Error("Member should be removed after owner revoke")
	}
}

func TestProjectMembersHandler_Revoke_MemberCannotRemoveThirdParty(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	member1, err := d.CreateUser("member1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	d.AddProjectMember(proj.ID, member1.ID, "/footage", "rw")

	member2, err := d.CreateUser("member2", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	d.AddProjectMember(proj.ID, member2.ID, "/audio", "ro")

	h := &ProjectMembersHandler{Database: d}

	// Member1 cannot remove member2
	req := reqWithUser("DELETE", "/api/projects/members?project_id="+strconv.FormatInt(proj.ID, 10)+"&user_id="+strconv.FormatInt(member2.ID, 10), "", member1.ID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("Member revoke third party: expected 403, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify member2 still exists
	members, err := d.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range members {
		if m.UserID == member2.ID {
			found = true
		}
	}
	if !found {
		t.Error("Member2 should still exist after failed revoke attempt")
	}
}

func TestProjectMembersHandler_Revoke_CannotRemoveOwner(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	member1, err := d.CreateUser("member1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	d.AddProjectMember(proj.ID, member1.ID, "/footage", "rw")

	h := &ProjectMembersHandler{Database: d}

	// Member cannot remove owner
	req := reqWithUser("DELETE", "/api/projects/members?project_id="+strconv.FormatInt(proj.ID, 10)+"&user_id="+strconv.FormatInt(owner.ID, 10), "", member1.ID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("Revoke owner: expected 403, got %d: %s", rec.Code, rec.Body.String())
	}

	// Owner should still be in members
	members, err := d.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range members {
		if m.UserID == owner.ID && m.Access == "owner" {
			found = true
		}
	}
	if !found {
		t.Error("Owner should still exist after failed revoke attempt")
	}
}

func TestProjectJoinAcceptHandler_DisplayName(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	joinSecret := []byte("testsecret")
	token, err := GenerateJoinToken(joinSecret, "http://localhost", "testproj", proj.ID, "/footage", "rw", time.Now().AddDate(0, 0, 7), "")
	if err != nil {
		t.Fatal(err)
	}

	h := &ProjectJoinAcceptHandler{Database: d, JoinSecret: joinSecret}

	// Test 1: Join with display_name
	reqBody := map[string]string{"token": token, "display_name": "Juan Pérez"}
	body, _ := json.Marshal(reqBody)
	req := reqWithUser("POST", "/api/project/join/accept", string(body), 0, "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("Join with display_name: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&resp)
	userID := int64(resp["user_id"].(float64))

	// Verify user was created with display_name
	user, err := d.GetUserByID(userID)
	if err != nil {
		t.Fatal(err)
	}
	if user.DisplayName.String != "Juan Pérez" {
		t.Errorf("Expected display_name 'Juan Pérez', got %q", user.DisplayName.String)
	}

	// Test 2: Join without display_name (should use username)
	token2, err := GenerateJoinToken(joinSecret, "http://localhost", "testproj", proj.ID, "/audio", "ro", time.Now().AddDate(0, 0, 7), "")
	if err != nil {
		t.Fatal(err)
	}

	reqBody = map[string]string{"token": token2}
	body, _ = json.Marshal(reqBody)
	req = reqWithUser("POST", "/api/project/join/accept", string(body), 0, "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("Join without display_name: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	json.NewDecoder(rec.Body).Decode(&resp)
	userID2 := int64(resp["user_id"].(float64))
	user2, err := d.GetUserByID(userID2)
	if err != nil {
		t.Fatal(err)
	}
	if user2.DisplayName.Valid {
		t.Errorf("Expected no display_name for user without one, got %q", user2.DisplayName.String)
	}
}

func TestProjectJoinAcceptHandler_ActivityLog(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	joinSecret := []byte("testsecret")
	token, err := GenerateJoinToken(joinSecret, "http://localhost", "testproj", proj.ID, "/footage", "rw", time.Now().AddDate(0, 0, 7), "")
	if err != nil {
		t.Fatal(err)
	}

	h := &ProjectJoinAcceptHandler{Database: d, JoinSecret: joinSecret}

	// Join with display_name
	reqBody := map[string]string{"token": token, "display_name": "Joan B"}
	body, _ := json.Marshal(reqBody)
	req := reqWithUser("POST", "/api/project/join/accept", string(body), 0, "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("Join with display_name: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&resp)
	userID := int64(resp["user_id"].(float64))

	// Verify activity log contains the join with correct display_name
	activities, err := d.GetActivity(owner.ID, 10, 0)
	if err != nil {
		t.Fatal(err)
	}

	found := false
	for _, a := range activities {
		if a.Action == "join" && a.UserID == userID {
			found = true
			if a.DisplayName != "Joan B" {
				t.Errorf("Expected activity display_name 'Joan B', got %q", a.DisplayName)
			}
			if !strings.Contains(a.Details, "Joan B") {
				t.Errorf("Expected activity details to contain 'Joan B', got %q", a.Details)
			}
			break
		}
	}
	if !found {
		t.Error("Join activity not found in activity log")
	}

	// Verify the activity is also visible to the joining user (they should see their own join)
	activities2, err := d.GetActivity(userID, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for _, a := range activities2 {
		if a.Action == "join" && a.UserID == userID {
			found = true
			if a.DisplayName != "Joan B" {
				t.Errorf("Expected activity display_name 'Joan B' for joining user, got %q", a.DisplayName)
			}
			break
		}
	}
	if !found {
		t.Error("Join activity not found in joining user's activity log")
	}
}