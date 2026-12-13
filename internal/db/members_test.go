package db

import (
	"path/filepath"
	"testing"
	"time"
)

func TestGetProjectMembers_DisplayName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "members_displayname.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	// Create owner
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser owner failed: %v", err)
	}

	// Create project
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// Create a member with a display name
	memberUser, err := d.CreateUserWithDisplayName("member1", "Juan Pérez", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUserWithDisplayName failed: %v", err)
	}

	// Add member to project
	if err := d.AddProjectMember(proj.ID, memberUser.ID, "/footage", "rw"); err != nil {
		t.Fatalf("AddProjectMember failed: %v", err)
	}

	// Get project members
	members, err := d.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatalf("GetProjectMembers failed: %v", err)
	}

	// Find the member (not the owner)
	var foundMember *ProjectMember
	for _, m := range members {
		if m.UserID == memberUser.ID {
			foundMember = &m
			break
		}
	}

	if foundMember == nil {
		t.Fatal("Member not found in GetProjectMembers result")
	}

	// The member should have their display name
	if foundMember.DisplayName != "Juan Pérez" {
		t.Errorf("Expected display_name 'Juan Pérez', got %q", foundMember.DisplayName)
	}
}

func TestGetProjectMembers_OwnerRowUserID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "members_owner.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	// Create owner
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser owner failed: %v", err)
	}

	// Create project
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// Create a member
	memberUser, err := d.CreateUser("member1", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser member failed: %v", err)
	}

	// Add member to project
	if err := d.AddProjectMember(proj.ID, memberUser.ID, "/footage", "rw"); err != nil {
		t.Fatalf("AddProjectMember failed: %v", err)
	}

	// Get project members
	members, err := d.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatalf("GetProjectMembers failed: %v", err)
	}

	// Find the owner row
	var foundOwner *ProjectMember
	for _, m := range members {
		if m.Access == "owner" {
			foundOwner = &m
			break
		}
	}

	if foundOwner == nil {
		t.Fatal("Owner row not found in GetProjectMembers result")
	}

	// The owner row's UserID should be the owner's user ID, NOT the project ID
	if foundOwner.UserID != owner.ID {
		t.Errorf("Expected owner row UserID to be owner's user ID (%d), got %d", owner.ID, foundOwner.UserID)
	}

	// Owner should appear exactly once
	ownerCount := 0
	for _, m := range members {
		if m.Access == "owner" {
			ownerCount++
		}
	}
	if ownerCount != 1 {
		t.Errorf("Expected owner to appear exactly once, got %d times", ownerCount)
	}
}

func TestGetProjectMembers_OwnerAlsoExplicitMember(t *testing.T) {
	path := filepath.Join(t.TempDir(), "members_owner_explicit.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	// Create owner
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser owner failed: %v", err)
	}

	// Create project
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// Add owner as explicit member (should not duplicate)
	if err := d.AddProjectMember(proj.ID, owner.ID, "/footage", "rw"); err != nil {
		t.Fatalf("AddProjectMember owner failed: %v", err)
	}

	// Get project members
	members, err := d.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatalf("GetProjectMembers failed: %v", err)
	}

	// Owner should appear exactly once (the UNION branch should be suppressed when owner is explicit member)
	ownerCount := 0
	for _, m := range members {
		if m.UserID == owner.ID {
			ownerCount++
		}
	}
	if ownerCount != 1 {
		t.Errorf("Expected owner to appear exactly once when also explicit member, got %d times", ownerCount)
	}
}

func TestGetProjectMembers_UsernameFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "members_fallback.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	// Create owner
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser owner failed: %v", err)
	}

	// Create project
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// Create a member WITHOUT a display name
	memberUser, err := d.CreateUser("member_no_dn", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser member failed: %v", err)
	}

	// Add member to project
	if err := d.AddProjectMember(proj.ID, memberUser.ID, "/footage", "rw"); err != nil {
		t.Fatalf("AddProjectMember failed: %v", err)
	}

	// Get project members
	members, err := d.GetProjectMembers(proj.ID, owner.ID)
	if err != nil {
		t.Fatalf("GetProjectMembers failed: %v", err)
	}

	// Find the member
	var foundMember *ProjectMember
	for _, m := range members {
		if m.UserID == memberUser.ID {
			foundMember = &m
			break
		}
	}

	if foundMember == nil {
		t.Fatal("Member not found in GetProjectMembers result")
	}

	// The member should fall back to username when no display name
	if foundMember.DisplayName != "member_no_dn" {
		t.Errorf("Expected username fallback 'member_no_dn', got %q", foundMember.DisplayName)
	}
}

func TestRemoveProjectMember_LeavesUserRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "members_revoke.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	// Create owner
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser owner failed: %v", err)
	}

	// Create project
	proj, err := d.CreateProject("testproj", "", "", owner.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// Create a member
	memberUser, err := d.CreateUser("member1", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser member failed: %v", err)
	}

	// Add member to project
	if err := d.AddProjectMember(proj.ID, memberUser.ID, "/footage", "rw"); err != nil {
		t.Fatalf("AddProjectMember failed: %v", err)
	}

	// Remove the member
	if err := d.RemoveProjectMember(proj.ID, memberUser.ID, nil); err != nil {
		t.Fatalf("RemoveProjectMember failed: %v", err)
	}

	// Verify the user still exists in users table
	user, err := d.GetUserByID(memberUser.ID)
	if err != nil {
		t.Fatalf("GetUserByID after revoke failed: %v", err)
	}
	if user.ID != memberUser.ID {
		t.Errorf("User row should still exist after revoke, got ID %d", user.ID)
	}
}

func TestMarkProjectInviteUsed_RecordsWhoAndWhen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invite_audit.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser owner failed: %v", err)
	}
	proj, err := d.CreateProject("auditproj", "", "", owner.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	const token = "signed-token-1"
	if err := d.AddShareInvite(token, proj.ID, owner.ID, "/footage", "rw", time.Now().AddDate(0, 0, 7), "http://localhost:8080"); err != nil {
		t.Fatalf("AddShareInvite failed: %v", err)
	}

	acceptor, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser collab failed: %v", err)
	}

	// Antes de usarla: los campos de auditoría están NULL.
	invites, err := d.ListProjectInvites(proj.ID)
	if err != nil {
		t.Fatalf("ListProjectInvites failed: %v", err)
	}
	if len(invites) != 1 {
		t.Fatalf("expected 1 invite, got %d", len(invites))
	}
	if invites[0].Used || invites[0].UsedBy != nil || invites[0].UsedAt != nil {
		t.Error("fresh invite must have used=false and NULL used_by/used_at")
	}

	if err := d.MarkProjectInviteUsed(token, acceptor.ID); err != nil {
		t.Fatalf("MarkProjectInviteUsed failed: %v", err)
	}

	invites, err = d.ListProjectInvites(proj.ID)
	if err != nil {
		t.Fatalf("ListProjectInvites failed: %v", err)
	}
	pi := invites[0]
	if !pi.Used {
		t.Error("invite must be marked used after MarkProjectInviteUsed")
	}
	if pi.UsedBy == nil || *pi.UsedBy != acceptor.ID {
		t.Errorf("used_by must be the accepting user (%d), got %v", acceptor.ID, pi.UsedBy)
	}
	if pi.UsedAt == nil {
		t.Error("used_at must be populated after MarkProjectInviteUsed")
	}

	// Idempotente: volver a marcar el mismo token no pisa el rastro del primero.
	other, err := d.CreateUser("other", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser other failed: %v", err)
	}
	if err := d.MarkProjectInviteUsed(token, other.ID); err != nil {
		t.Fatalf("second MarkProjectInviteUsed failed: %v", err)
	}
	invites, err = d.ListProjectInvites(proj.ID)
	if err != nil {
		t.Fatalf("ListProjectInvites failed: %v", err)
	}
	if invites[0].UsedBy == nil || *invites[0].UsedBy != acceptor.ID {
		t.Errorf("second mark must not clobber used_by (first consumer %d), got %v", acceptor.ID, invites[0].UsedBy)
	}
}

func TestDeleteProjectInvite_OnlyPending(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invite_delete.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser owner failed: %v", err)
	}
	proj, err := d.CreateProject("delproj", "", "", owner.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// La pendiente se borra (1 fila).
	pending, err := d.CreateProjectInvite(proj.ID, owner.ID, nil, "/", "rw", time.Now().AddDate(0, 0, 7))
	if err != nil {
		t.Fatalf("CreateProjectInvite pending failed: %v", err)
	}
	affected, err := d.DeleteProjectInvite(proj.ID, pending.ID)
	if err != nil {
		t.Fatalf("DeleteProjectInvite pending failed: %v", err)
	}
	if affected != 1 {
		t.Errorf("expected 1 row deleted for pending invite, got %d", affected)
	}

	// La usada NO se borra (0 filas) — el guard used=0 protege la auditoría.
	used, err := d.CreateProjectInvite(proj.ID, owner.ID, nil, "/", "rw", time.Now().AddDate(0, 0, 7))
	if err != nil {
		t.Fatalf("CreateProjectInvite used failed: %v", err)
	}
	if err := d.MarkProjectInviteUsed(used.Token, owner.ID); err != nil {
		t.Fatalf("MarkProjectInviteUsed failed: %v", err)
	}
	affected, err = d.DeleteProjectInvite(proj.ID, used.ID)
	if err != nil {
		t.Fatalf("DeleteProjectInvite used failed: %v", err)
	}
	if affected != 0 {
		t.Errorf("expected 0 rows deleted for used invite, got %d", affected)
	}

	// Y el par (project_id, invite_id) ajeno responde como inexistente.
	otherOwner, err := d.CreateUser("otherowner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser otherowner failed: %v", err)
	}
	otherProj, err := d.CreateProject("otherproj", "", "", otherOwner.ID)
	if err != nil {
		t.Fatalf("CreateProject otherproj failed: %v", err)
	}
	foreign, err := d.CreateProjectInvite(otherProj.ID, otherOwner.ID, nil, "/", "rw", time.Now().AddDate(0, 0, 7))
	if err != nil {
		t.Fatalf("CreateProjectInvite foreign failed: %v", err)
	}
	affected, err = d.DeleteProjectInvite(proj.ID, foreign.ID)
	if err != nil {
		t.Fatalf("DeleteProjectInvite foreign failed: %v", err)
	}
	if affected != 0 {
		t.Errorf("expected 0 rows deleted for foreign invite, got %d", affected)
	}
}

func TestGetProjectInvite_Scoped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invite_get.db")
	d, err := New(path)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser owner failed: %v", err)
	}
	proj, err := d.CreateProject("getproj", "", "", owner.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}
	invite, err := d.CreateProjectInvite(proj.ID, owner.ID, nil, "/footage", "rw", time.Now().AddDate(0, 0, 7))
	if err != nil {
		t.Fatalf("CreateProjectInvite failed: %v", err)
	}

	got, err := d.GetProjectInvite(proj.ID, invite.ID)
	if err != nil {
		t.Fatalf("GetProjectInvite own pair failed: %v", err)
	}
	if got.ID != invite.ID || got.ProjectID != proj.ID || got.FolderPath != "/footage" || got.Access != "rw" {
		t.Errorf("GetProjectInvite returned wrong invite: %+v", got)
	}

	otherOwner, err := d.CreateUser("otherowner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser otherowner failed: %v", err)
	}
	otherProj, err := d.CreateProject("otherproj", "", "", otherOwner.ID)
	if err != nil {
		t.Fatalf("CreateProject otherproj failed: %v", err)
	}
	if _, err := d.GetProjectInvite(otherProj.ID, invite.ID); err == nil {
		t.Error("foreign (project_id, invite_id) pair must return an error (no id probing)")
	}
}

// TestCheckProjectAccess_SubtreeSemantics pins the member-grant contract the
// HTTP handlers rely on: a grant on a folder covers its subtree (slash
// boundary), "/" covers the whole tree, "" is a project-level check any
// membership satisfies, and the most permissive matching row wins. The
// 24.8-02 extraction refactor narrowed this to exact folder equality and
// silently denied collaborators every file inside their section.
func TestCheckProjectAccess_SubtreeSemantics(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "check_access.db"))
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser owner failed: %v", err)
	}
	proj, err := d.CreateProject("accessproj", "", "", owner.ID)
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}
	sectioned, err := d.CreateUser("sectioned", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser sectioned failed: %v", err)
	}
	rooted, err := d.CreateUser("rooted", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser rooted failed: %v", err)
	}
	outsider, err := d.CreateUser("outsider", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser outsider failed: %v", err)
	}
	for _, m := range []struct {
		userID int64
		folder string
		access string
	}{
		{sectioned.ID, "/sectionA", "rw"},
		{sectioned.ID, "/sectionB", "ro"},
		{rooted.ID, "/", "ro"},
		{rooted.ID, "/sectionB", "rw"},
	} {
		if err := d.AddProjectMember(proj.ID, m.userID, m.folder, m.access); err != nil {
			t.Fatalf("AddProjectMember(%d, %q) failed: %v", m.userID, m.folder, err)
		}
	}

	cases := []struct {
		name     string
		userID   int64
		path     string
		write    bool
		want     bool
	}{
		{"owner always passes", owner.ID, "/anywhere/file.txt", true, true},
		{"file inside granted section, read", sectioned.ID, "sectionA/auto_sync_file.txt", false, true},
		{"file inside granted section, write via rw", sectioned.ID, "/sectionA/deep/clip.mp4", true, true},
		{"ro section denies write", sectioned.ID, "/sectionB/clip.mp4", true, false},
		{"ro section allows read", sectioned.ID, "/sectionB/clip.mp4", false, true},
		{"prefix without slash boundary does not leak", sectioned.ID, "/sectionAB/file.txt", false, false},
		{"other section denied", sectioned.ID, "/sectionC/file.txt", false, false},
		{"root grant covers whole tree (read)", rooted.ID, "/sectionA/file.txt", false, true},
		{"root grant covers whole tree (nested write needs rw row)", rooted.ID, "/sectionA/file.txt", true, false},
		{"most permissive row wins for write", rooted.ID, "/sectionB/file.txt", true, true},
		{"empty path is project-level: any membership reads", sectioned.ID, "", false, true},
		{"empty path write still needs an rw row", outsider.ID, "", true, false},
		{"non-member denied everywhere", outsider.ID, "/sectionA/file.txt", false, false},
	}
	for _, tc := range cases {
		if got := d.CheckProjectAccess(tc.userID, proj.ID, tc.path, tc.write); got != tc.want {
			t.Errorf("%s: CheckProjectAccess(user=%d, path=%q, write=%v) = %v, want %v", tc.name, tc.userID, tc.path, tc.write, got, tc.want)
		}
	}
}