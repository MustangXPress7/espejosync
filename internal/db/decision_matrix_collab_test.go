package db

import (
	"path/filepath"
	"testing"
)

func hasAction(actions []string, want string) bool {
	for _, a := range actions {
		if a == want {
			return true
		}
	}
	return false
}

// Bug B: el propietario debe poder rechazar un envío y el colaborador debe
// conservar «Guardar copia» también en recursos (vídeos), no solo en archivos
// de proyecto. INV-07/INV-08: el trabajo local nunca se descarta sin copia.
func TestDecisionMatrixOwnerRejectAndCollaboratorSaveCopy(t *testing.T) {
	ownerPath := filepath.Join(t.TempDir(), "owner.db")
	ownerDB, err := New(ownerPath)
	if err != nil {
		t.Fatal(err)
	}
	defer ownerDB.Close()

	owner, err := ownerDB.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collabHuman, err := ownerDB.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := ownerDB.CreateProject("media", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := ownerDB.AddProjectMember(proj.ID, collabHuman.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := ownerDB.CreatePendingChange(proj.ID, collabHuman.ID, "upload", "clips/a.mp4", "clips/a.mp4", ""); err != nil {
		t.Fatal(err)
	}

	ownerRows, err := ownerDB.GetDecisionMatrix(proj.ID, owner.ID, "owner", "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range ownerRows {
		if row.Path == "clips/a.mp4" {
			found = true
			if !hasAction(row.AllowedActions, "accept") || !hasAction(row.AllowedActions, "reject") {
				t.Fatalf("owner actions = %v, want accept and reject", row.AllowedActions)
			}
		}
	}
	if !found {
		t.Fatalf("owner matrix has no pending row: %+v", ownerRows)
	}

	// 23.19-10 (owner): «Guardar copia» solo para archivos de proyecto.
	// Un vídeo/recurso y un archivo sin categoría se aplican sin copia.
	collabPath := filepath.Join(t.TempDir(), "collab.db")
	collabDB, err := New(collabPath)
	if err != nil {
		t.Fatal(err)
	}
	defer collabDB.Close()
	me, err := collabDB.CreateUser("yo", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := collabDB.AddRemoteProject("http://owner:9091", "media", proj.ID, t.TempDir(), "rw", "sync_abc", "secret", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := collabDB.GetRemoteProjectByProjectID(proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	// 23.19-11: the copy decision follows the effective classification. The
	// .mp4 is marked project_file (transported from the owner), so it offers
	// save_copy even though its extension is a media resource.
	if err := collabDB.MarkPersistentWithKind(int64(rp.ID), "clips/b.mp4", PersistentKindProjectFile, true, me.ID); err != nil {
		t.Fatal(err)
	}
	incoming := []struct {
		path     string
		wantCopy bool
		hash     string
	}{
		{"clips/b.mp4", true, "hashvideo"},
		{"clip.mov", false, "hashunmarked"},
		{"secuencia.xyz", false, "hashunknown"},
		{"proyecto.prproj", true, "hashproject"},
	}
	for _, tc := range incoming {
		if _, err := collabDB.CreateIncomingChange(int64(rp.ID), "upload", tc.path, tc.path, 4096, 1700000000, tc.hash); err != nil {
			t.Fatal(err)
		}
	}
	collabRows, err := collabDB.GetDecisionMatrix(proj.ID, me.ID, "collaborator", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(collabRows) != len(incoming) {
		t.Fatalf("expected %d incoming rows, got %d: %+v", len(incoming), len(collabRows), collabRows)
	}
	byPath := make(map[string]ChangeRow, len(collabRows))
	for _, row := range collabRows {
		byPath[row.Path] = row
	}
	for _, tc := range incoming {
		actions := byPath[tc.path].AllowedActions
		if !hasAction(actions, "apply") {
			t.Fatalf("collaborator actions for %s = %v, want apply", tc.path, actions)
		}
		if got := hasAction(actions, "save_copy"); got != tc.wantCopy {
			t.Fatalf("save_copy for %s = %v, want %v (actions %v)", tc.path, got, tc.wantCopy, actions)
		}
		if hasAction(actions, "reject") {
			t.Fatalf("collaborator must not reject an owner change, got %v", actions)
		}
	}
}

// Two-disjoint-DB regression test (G-22.12-1-1, G-22.12-1-4 part 4b): the
// owner seeds member rows on its own DB only; the collaborator holds just the
// machine-credential remote_projects row (as accept stores it: sync username,
// never the human username) plus one incoming_changes row. The collaborator
// matrix call must succeed with the incoming row visible.
//
// Pre-fix this fails twice: sql.ErrNoRows at the local projects lookup, and
// — past that — zero rows from the incoming SELECT (nonexistent columns
// ic.details/ic.content_hash/ic.created_at plus a human-username predicate
// that never matches machine credentials).
func TestDecisionMatrixCollaborator(t *testing.T) {
	// ---- Owner DB: project + member rows, no remote rows ----
	ownerPath := filepath.Join(t.TempDir(), "owner.db")
	ownerDB, err := New(ownerPath)
	if err != nil {
		t.Fatalf("New owner db: %v", err)
	}
	defer ownerDB.Close()

	owner, err := ownerDB.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser owner: %v", err)
	}
	collabHuman, err := ownerDB.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser collab: %v", err)
	}
	projDir := t.TempDir()
	proj, err := ownerDB.CreateProject("docu", "", projDir, owner.ID)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	// Membership minted owner-side only (server_invites.go): this row never
	// exists on the collaborator machine.
	if err := ownerDB.AddProjectMember(proj.ID, collabHuman.ID, "/", "rw"); err != nil {
		t.Fatalf("AddProjectMember: %v", err)
	}

	// ---- Collaborator DB: disjoint — local user + machine-credential row ----
	collabPath := filepath.Join(t.TempDir(), "collab.db")
	collabDB, err := New(collabPath)
	if err != nil {
		t.Fatalf("New collab db: %v", err)
	}
	defer collabDB.Close()

	me, err := collabDB.CreateUser("yo", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser yo: %v", err)
	}
	// Machine credentials as accept stores them: deliberately different from
	// any human username on either DB.
	if err := collabDB.AddRemoteProject("http://owner:9091", proj.Name, proj.ID, t.TempDir(), "rw", "sync_abc123", "secret", "", 0); err != nil {
		t.Fatalf("AddRemoteProject: %v", err)
	}
	rp, err := collabDB.GetRemoteProjectByProjectID(proj.ID)
	if err != nil {
		t.Fatalf("GetRemoteProjectByProjectID: %v", err)
	}
	if _, err := collabDB.CreateIncomingChange(int64(rp.ID), "upload", "clips/a.mp4", "clips/a.mp4", 1234, 1700000000, "hashabc"); err != nil {
		t.Fatalf("CreateIncomingChange: %v", err)
	}

	// ---- The collaborator matrix call: must be 200-equivalent ----
	changes, err := collabDB.GetDecisionMatrix(proj.ID, me.ID, "collaborator", "")
	if err != nil {
		t.Fatalf("GetDecisionMatrix collaborator: %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("expected 1 incoming change, got %d: %+v", len(changes), changes)
	}
	row := changes[0]
	if row.Path != "clips/a.mp4" {
		t.Fatalf("row path = %q, want clips/a.mp4", row.Path)
	}
	if row.Type != "upload" {
		t.Fatalf("row type = %q, want upload", row.Type)
	}
	if row.IsMine {
		t.Fatal("owner-sent row must be is_mine=false for the collaborator")
	}
	if row.DefaultAction != "apply" {
		t.Fatalf("default action = %q, want apply", row.DefaultAction)
	}
	hasApply := false
	for _, a := range row.AllowedActions {
		if a == "apply" {
			hasApply = true
		}
	}
	if !hasApply {
		t.Fatalf("allowed actions = %v, want [apply]", row.AllowedActions)
	}

	// ---- Entitlement helper mirrors the HTTP gate ----
	entitled, err := collabDB.HasActiveRemoteProject(proj.ID)
	if err != nil {
		t.Fatalf("HasActiveRemoteProject: %v", err)
	}
	if !entitled {
		t.Fatal("collaborator DB must report an active remote share")
	}
	ownerEntitled, err := ownerDB.HasActiveRemoteProject(proj.ID)
	if err != nil {
		t.Fatalf("HasActiveRemoteProject owner db: %v", err)
	}
	if ownerEntitled {
		t.Fatal("owner DB holds no remote row: must not report entitlement")
	}
}

// Revoked-row regression (G-22.12-1-1/G-22.12-1-4): a remote_projects row with
// revoked_at set is dead entitlement — the helper reports false and the
// collaborator matrix call fails loudly instead of returning a silent empty
// branch. Also pins the real-column mapping (size/hash through real DDL
// columns, not the retired ic.details/ic.content_hash/ic.created_at names).
func TestDecisionMatrixCollaboratorRevokedDenied(t *testing.T) {
	collabPath := filepath.Join(t.TempDir(), "collab-revoked.db")
	collabDB, err := New(collabPath)
	if err != nil {
		t.Fatalf("New collab db: %v", err)
	}
	defer collabDB.Close()

	me, err := collabDB.CreateUser("yo", "pass", "user", 0)
	if err != nil {
		t.Fatalf("CreateUser yo: %v", err)
	}
	const projectID = int64(7)
	if err := collabDB.AddRemoteProject("http://owner:9091", "docu", projectID, t.TempDir(), "rw", "sync_machine", "secret", "", 0); err != nil {
		t.Fatalf("AddRemoteProject: %v", err)
	}
	rp, err := collabDB.GetRemoteProjectByProjectID(projectID)
	if err != nil {
		t.Fatalf("GetRemoteProjectByProjectID: %v", err)
	}
	if _, err := collabDB.CreateIncomingChange(int64(rp.ID), "upload", "clips/b.mp4", "clips/b.mp4", 4321, 1700000001, "hashrev"); err != nil {
		t.Fatalf("CreateIncomingChange: %v", err)
	}

	// Before revocation: the machine-credential row resolves and the incoming
	// row is visible with its real columns mapped.
	changes, err := collabDB.GetDecisionMatrix(projectID, me.ID, "collaborator", "")
	if err != nil {
		t.Fatalf("GetDecisionMatrix before revoke: %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("expected 1 incoming change, got %d", len(changes))
	}
	if changes[0].Size != 4321 {
		t.Fatalf("row size = %d, want 4321 (real-column mapping)", changes[0].Size)
	}

	// Revoke the share: entitlement dies at once.
	if err := collabDB.MarkRemoteProjectRevoked(int64(rp.ID)); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	entitled, err := collabDB.HasActiveRemoteProject(projectID)
	if err != nil {
		t.Fatalf("HasActiveRemoteProject: %v", err)
	}
	if entitled {
		t.Fatal("revoked row must not report entitlement")
	}
	if _, err := collabDB.GetDecisionMatrix(projectID, me.ID, "collaborator", ""); err == nil {
		t.Fatal("revoked share must fail the collaborator matrix loudly, got nil error")
	}
}

// Integer-collision regression (owner UAT): this node OWNS project A (local
// id 1) where a collaborator change was rejected, and COLLABORATES in
// project B whose owner-side integer is also 1. Opening B's panel as
// collaborator must never show A's rejected row (it arrived with no actions
// because rejected rows carry none). The pending section is scoped by the
// stable global identity, not the colliding integer.
func TestDecisionMatrixCollaboratorIntegerCollision(t *testing.T) {
	collabPath := filepath.Join(t.TempDir(), "collab-collision.db")
	collabDB, err := New(collabPath)
	if err != nil {
		t.Fatalf("New collab db: %v", err)
	}
	defer collabDB.Close()

	me, err := collabDB.CreateUser("yo", "pass", "admin", 0)
	if err != nil {
		t.Fatalf("CreateUser yo: %v", err)
	}
	projA, err := collabDB.CreateProject("proyectoA", "", t.TempDir(), me.ID)
	if err != nil {
		t.Fatalf("CreateProject A: %v", err)
	}
	if err := collabDB.CreatePendingChange(projA.ID, me.ID, "upload", "secreto/rechazado.txt", "secreto/rechazado.txt", ""); err != nil {
		t.Fatalf("CreatePendingChange A: %v", err)
	}
	if _, err := collabDB.conn.Exec(`UPDATE parking SET raw_status = 'rejected' WHERE project_id = ?`, projA.ID); err != nil {
		t.Fatalf("reject A row: %v", err)
	}

	// Project B: remote row carrying the SAME integer, distinct global id.
	gidB := GenerateGlobalProjectID()
	if err := collabDB.AddRemoteProject("http://ownerb:9091", "proyectoB", projA.ID, t.TempDir(), "rw", "sync_machine_b", "secret", "", 0); err != nil {
		t.Fatalf("AddRemoteProject B: %v", err)
	}
	if _, err := collabDB.conn.Exec(`UPDATE remote_projects SET global_project_id = ? WHERE project_id = ?`, gidB, projA.ID); err != nil {
		t.Fatalf("set B global id: %v", err)
	}
	rpB, err := collabDB.GetRemoteProjectByGlobalID(gidB)
	if err != nil || rpB == nil {
		t.Fatalf("resolve B by global id: %v err=%v", rpB, err)
	}
	if _, err := collabDB.CreateIncomingChange(int64(rpB.ID), "upload", "clips/ok.mp4", "clips/ok.mp4", 99, 1700000002, "hashb"); err != nil {
		t.Fatalf("CreateIncomingChange B: %v", err)
	}

	changes, err := collabDB.GetDecisionMatrix(projA.ID, me.ID, "collaborator", gidB)
	if err != nil {
		t.Fatalf("GetDecisionMatrix B by global id: %v", err)
	}
	for _, row := range changes {
		if row.Path == "secreto/rechazado.txt" {
			t.Fatalf("project A rejected row leaked into project B panel: %+v", changes)
		}
	}
	if len(changes) != 1 || changes[0].Path != "clips/ok.mp4" {
		t.Fatalf("B panel must show only B's incoming row, got %+v", changes)
	}
	if !hasAction(changes[0].AllowedActions, "apply") {
		t.Fatalf("B incoming row must be actionable, got %v", changes[0].AllowedActions)
	}
}

