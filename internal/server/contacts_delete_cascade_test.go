package server

// 22.12-13 (G-22.12-2-5) split-DB regression test for the delete-contact
// cascade: deleting a contact transactionally cuts every access entitlement
// that identity carried on the deleter's OWN instance — nothing else, and
// nothing on any peer.
//
// TestContactDeleteCascade drives two Database instances (owner DB + the
// collaborator's DB) and asserts:
//
//   - collaborator side: a delete revokes every active local remote_projects
//     row matched by the D-19 union rule (tailcat exact OR host of
//     server_url), so HasActiveRemoteProject flips false and the sentenciador
//     gate returns 403; an UNRELATED remote row stays active (T-22.12-13-03).
//   - owner side: the delete removes the contact's user from project_members
//     for projects the deleter owns (the "Revocar" path, replicated) and
//     cancels matching invites.
//   - the cascade makes ZERO cross-instance writes: the peer (owner) DB's
//     content digest is byte-identical before and after (T-22.12-13-02).
//   - a missing contact id returns ErrContactNotFound (the 404 source).

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func ownerDBPath(t *testing.T) string  { return filepath.Join(t.TempDir(), "owner.db") }
func collabDBPath(t *testing.T) string { return filepath.Join(t.TempDir(), "collab.db") }

// peerStateDigest renders a canonical, order-independent digest of the
// tables the cascade could ever touch. Used to prove the cascade on the
// deleter's DB leaves the PEER's DB logically identical (T-22.12-13-02).
func peerStateDigest(t *testing.T, d *db.Database, ownerUserID int64, projectID int64) string {
	t.Helper()
	var b strings.Builder

	rps, err := d.ListRemoteProjects()
	if err != nil {
		t.Fatalf("peer digest ListRemoteProjects: %v", err)
	}
	for _, rp := range rps {
		revoked := rp.RevokedAt != nil
		fmt.Fprintf(&b, "rp:%d:%s:%t|", rp.ID, rp.ServerURL, revoked)
	}

	shares, err := d.ListIncomingShares()
	if err != nil {
		t.Fatalf("peer digest ListIncomingShares: %v", err)
	}
	for _, s := range shares {
		fmt.Fprintf(&b, "is:%d:%s:%s|", s.ID, s.FromURL, s.Status)
	}

	invites, err := d.ListAllProjectInvites()
	if err != nil {
		t.Fatalf("peer digest ListAllProjectInvites: %v", err)
	}
	for _, inv := range invites {
		fmt.Fprintf(&b, "inv:%d:%d:%t|", inv.ID, inv.ProjectID, inv.Used)
	}

	members, err := d.GetProjectMembers(projectID, ownerUserID)
	if err != nil {
		t.Fatalf("peer digest GetProjectMembers: %v", err)
	}
	for _, m := range members {
		fmt.Fprintf(&b, "mem:%d:%s|", m.UserID, m.Username)
	}

	contacts, err := d.GetContacts(ownerUserID)
	if err != nil {
		t.Fatalf("peer digest GetContacts: %v", err)
	}
	for _, c := range contacts {
		fmt.Fprintf(&b, "c:%d:%s:%s|", c.RemoteUserID, c.DID, c.ServerURL)
	}

	return b.String()
}

// hasContact reports whether the given contact id is still present.
func hasContact(t *testing.T, d *db.Database, ownerUserID, contactID int64) bool {
	t.Helper()
	contacts, err := d.GetContacts(ownerUserID)
	if err != nil {
		t.Fatalf("GetContacts: %v", err)
	}
	for _, c := range contacts {
		if c.ID == contactID {
			return true
		}
	}
	return false
}

// remoteEntitlement reports HasActiveRemoteProject for the given project id.
func remoteEntitlement(t *testing.T, d *db.Database, projectID int64) bool {
	t.Helper()
	active, err := d.HasActiveRemoteProject(projectID)
	if err != nil {
		t.Fatalf("HasActiveRemoteProject(%d): %v", projectID, err)
	}
	return active
}

// TestContactDeleteCascade is the split-DB proof for gap G-22.12-2-5. It runs
// both role sides as subtests against separate Database instances and asserts
// the cascade cuts access locally with zero cross-instance writes.
func TestContactDeleteCascade(t *testing.T) {
	t.Run("collaborator side revokes remote shares and 403s the gate", func(t *testing.T) {
		// ---- Owner DB (the PEER): project + member rows, no remote rows ----
		ownerDB, err := db.New(ownerDBPath(t))
		if err != nil {
			t.Fatalf("New owner db: %v", err)
		}
		defer ownerDB.Close()

		owner, err := ownerDB.CreateUser("owner", "pass", "user", 0)
		if err != nil {
			t.Fatalf("CreateUser owner: %v", err)
		}
		projDirOwner := t.TempDir()
		proj, err := ownerDB.CreateProject("docu", "", projDirOwner, owner.ID)
		if err != nil {
			t.Fatalf("CreateProject: %v", err)
		}
		collabUser, err := ownerDB.CreateUser("collab", "pass", "user", 0)
		if err != nil {
			t.Fatalf("CreateUser collab: %v", err)
		}
		if err := ownerDB.AddProjectMember(proj.ID, collabUser.ID, "/", "rw"); err != nil {
			t.Fatalf("AddProjectMember: %v", err)
		}

		// ---- Collaborator DB (the DELETER): disjoint ----
		collabDB, err := db.New(collabDBPath(t))
		if err != nil {
			t.Fatalf("New collab db: %v", err)
		}
		defer collabDB.Close()

		me, err := collabDB.CreateUser("yo", "pass", "user", 0)
		if err != nil {
			t.Fatalf("CreateUser yo: %v", err)
		}

		// Remote row A: host match with the contact's server_url.
		if err := collabDB.AddRemoteProject("http://owner:9091", "docu", proj.ID, t.TempDir(), "rw", "sync_a", "pw", "", 0); err != nil {
			t.Fatalf("AddRemoteProject A: %v", err)
		}
		// Remote row B: tailcat match only (different host, same tailcat_addr).
		if err := collabDB.AddRemoteProject("http://192.168.1.50:9091", "tail", 222, t.TempDir(), "rw", "sync_b", "pw", "", 0); err != nil {
			t.Fatalf("AddRemoteProject B: %v", err)
		}
		rpB, err := collabDB.GetRemoteProjectByProjectID(222)
		if err != nil {
			t.Fatalf("GetRemoteProjectByProjectID B: %v", err)
		}
		if err := collabDB.UpdateRemoteProjectConnection(int64(rpB.ID), "http://192.168.1.50:9091", "tail", t.TempDir(), "rw", "sync_b", "pw", "tailcat-owner", 0); err != nil {
			t.Fatalf("UpdateRemoteProjectConnection B: %v", err)
		}
		// Remote row C: unrelated (different host AND tailcat) — must survive.
		if err := collabDB.AddRemoteProject("http://stranger:8080", "other", 333, t.TempDir(), "rw", "sync_c", "pw", "", 0); err != nil {
			t.Fatalf("AddRemoteProject C: %v", err)
		}
		rpC, err := collabDB.GetRemoteProjectByProjectID(333)
		if err != nil {
			t.Fatalf("GetRemoteProjectByProjectID C: %v", err)
		}
		if err := collabDB.UpdateRemoteProjectConnection(int64(rpC.ID), "http://stranger:8080", "other", t.TempDir(), "rw", "sync_c", "pw", "tailcat-stranger", 0); err != nil {
			t.Fatalf("UpdateRemoteProjectConnection C: %v", err)
		}

		// The contact representing the owner: server_url host + tailcat both
		// match rows A and B under the D-19 union rule.
		contactID, err := collabDB.UpsertContact(me.ID, proj.ID, "Owner", "tailcat-owner", "http://owner:9091")
		if err != nil {
			t.Fatalf("UpsertContact: %v", err)
		}
		// A second, unrelated contact (control) — must survive the delete.
		controlContactID, err := collabDB.UpsertContact(me.ID, 9999, "Stranger", "tailcat-stranger", "http://stranger:8080")
		if err != nil {
			t.Fatalf("UpsertContact control: %v", err)
		}

		// Pending incoming shares: one from the deleted contact's host (must
		// be cancelled), one unrelated (must stay pending).
		if _, err := collabDB.CreateIncomingShare("tok_a", "Owner", "http://owner:9091", proj.ID, "docu", "/", "rw", time.Now().Add(time.Hour), "", 0); err != nil {
			t.Fatalf("CreateIncomingShare A: %v", err)
		}
		if _, err := collabDB.CreateIncomingShare("tok_c", "Stranger", "http://stranger:8080", 333, "other", "/", "rw", time.Now().Add(time.Hour), "", 0); err != nil {
			t.Fatalf("CreateIncomingShare C: %v", err)
		}

		// Snapshot the PEER (owner) DB before the cascade on the collaborator.
		peerBefore := peerStateDigest(t, ownerDB, owner.ID, proj.ID)

		// Entitlement is live before the delete.
		if !remoteEntitlement(t, collabDB, proj.ID) {
			t.Fatal("collaborator DB must report an active remote share before delete")
		}

		// ---- The cascade ----
		report, err := collabDB.DeleteContactWithCleanup(me.ID, contactID)
		if err != nil {
			t.Fatalf("DeleteContactWithCleanup: %v", err)
		}
		if report.RemoteProjectsRevoked != 2 {
			t.Errorf("RemoteProjectsRevoked = %d, want 2 (host match A + tailcat match B)", report.RemoteProjectsRevoked)
		}
		if report.MembersRevoked != 0 {
			t.Errorf("MembersRevoked = %d, want 0 on the collaborator side", report.MembersRevoked)
		}
		if report.InvitesCancelled != 1 {
			t.Errorf("InvitesCancelled = %d, want 1 (the incoming share from owner:9091)", report.InvitesCancelled)
		}

		// ---- Access is dead on every gate that keys on revoked_at ----
		if remoteEntitlement(t, collabDB, proj.ID) {
			t.Error("HasActiveRemoteProject(project) must be false after cascade")
		}
		if remoteEntitlement(t, collabDB, 222) {
			t.Error("tailcat-matched remote row (222) must be revoked")
		}
		if !remoteEntitlement(t, collabDB, 333) {
			t.Error("unrelated remote row (333) must remain active (T-22.12-13-03)")
		}

		// Sentenciador gate: the collaborator matrix now 403s.
		h := &SyncHandler{Database: collabDB}
		req := reqWithUser("GET", "/api/sync/decision-matrix?project_id="+itoa(proj.ID)+"&role=collaborator", "", me.ID, "")
		rec := httptest.NewRecorder()
		h.handleDecisionMatrix(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("collaborator matrix after cascade: status = %d, want 403 (body: %s)", rec.Code, rec.Body.String())
		}

		// ---- Controls: contact row gone, unrelated rows untouched ----
		if hasContact(t, collabDB, me.ID, contactID) {
			t.Error("deleted contact row must be gone")
		}
		if !hasContact(t, collabDB, me.ID, controlContactID) {
			t.Error("unrelated contact must survive the delete")
		}
		shares, err := collabDB.ListIncomingShares()
		if err != nil {
			t.Fatalf("ListIncomingShares: %v", err)
		}
		pendingStranger := false
		cancelledOwner := false
		for _, s := range shares {
			if s.FromURL == "http://stranger:8080" && s.Status == "pending" {
				pendingStranger = true
			}
			if s.FromURL == "http://owner:9091" && s.Status == "cancelled" {
				cancelledOwner = true
			}
		}
		if !pendingStranger {
			t.Error("unrelated incoming share must stay pending")
		}
		if !cancelledOwner {
			t.Error("incoming share from the deleted contact's host must be cancelled")
		}

		// ---- Cross-instance safety: the peer DB is logically identical ----
		peerAfter := peerStateDigest(t, ownerDB, owner.ID, proj.ID)
		if peerBefore != peerAfter {
			t.Errorf("PEER (owner) DB changed across the cascade (T-22.12-13-02):\nbefore: %s\nafter:  %s", peerBefore, peerAfter)
		}
	})

	t.Run("owner side removes membership and cancels invites", func(t *testing.T) {
		// Single owner DB: the deleter here is the OWNER. No peer needed.
		ownerDB, err := db.New(ownerDBPath(t))
		if err != nil {
			t.Fatalf("New owner db: %v", err)
		}
		defer ownerDB.Close()

		owner, err := ownerDB.CreateUser("owner", "pass", "user", 0)
		if err != nil {
			t.Fatalf("CreateUser owner: %v", err)
		}
		collabUser, err := ownerDB.CreateUser("collab", "pass", "user", 0)
		if err != nil {
			t.Fatalf("CreateUser collab: %v", err)
		}
		projDir := t.TempDir()
		proj, err := ownerDB.CreateProject("docu", "", projDir, owner.ID)
		if err != nil {
			t.Fatalf("CreateProject: %v", err)
		}
		if err := ownerDB.AddProjectMember(proj.ID, collabUser.ID, "/", "rw"); err != nil {
			t.Fatalf("AddProjectMember: %v", err)
		}

		// Contact for the collaborator (remote_user_id = collab's local user id).
		contactID, err := ownerDB.UpsertContact(owner.ID, collabUser.ID, "Collab", "", "")
		if err != nil {
			t.Fatalf("UpsertContact: %v", err)
		}
		// A pending invite targeted at the same user — must be cancelled.
		if _, err := ownerDB.CreateProjectInvite(proj.ID, owner.ID, &collabUser.ID, "/", "rw", time.Now().Add(time.Hour)); err != nil {
			t.Fatalf("CreateProjectInvite: %v", err)
		}

		report, err := ownerDB.DeleteContactWithCleanup(owner.ID, contactID)
		if err != nil {
			t.Fatalf("DeleteContactWithCleanup: %v", err)
		}
		if report.MembersRevoked != 1 {
			t.Errorf("MembersRevoked = %d, want 1 (the owner-side membership)", report.MembersRevoked)
		}
		if report.RemoteProjectsRevoked != 0 {
			t.Errorf("RemoteProjectsRevoked = %d, want 0 on the owner side", report.RemoteProjectsRevoked)
		}
		if report.InvitesCancelled != 1 {
			t.Errorf("InvitesCancelled = %d, want 1 (the pending project invite)", report.InvitesCancelled)
		}

		// The member row is gone (the Revocar path, replicated).
		if _, err := ownerDB.GetProjectMember(proj.ID, collabUser.ID); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("GetProjectMember after cascade: err = %v, want sql.ErrNoRows", err)
		}
		// The pending invite was deleted.
		invites, err := ownerDB.ListProjectInvites(proj.ID)
		if err != nil {
			t.Fatalf("ListProjectInvites: %v", err)
		}
		if len(invites) != 0 {
			t.Errorf("pending invite must be cancelled, still have %d", len(invites))
		}
		// Contact row gone.
		if hasContact(t, ownerDB, owner.ID, contactID) {
			t.Error("deleted contact row must be gone")
		}
	})

	t.Run("missing contact id is reported as not found", func(t *testing.T) {
		collabDB, err := db.New(collabDBPath(t))
		if err != nil {
			t.Fatalf("New db: %v", err)
		}
		defer collabDB.Close()
		me, err := collabDB.CreateUser("yo", "pass", "user", 0)
		if err != nil {
			t.Fatalf("CreateUser: %v", err)
		}
		if _, err := collabDB.DeleteContactWithCleanup(me.ID, 99999); !errors.Is(err, db.ErrContactNotFound) {
			t.Errorf("DeleteContactWithCleanup(missing): err = %v, want ErrContactNotFound", err)
		}
	})
}

// TestContactDeleteResponse is the HTTP-contract regression for handleDelete
// (G-22.12-2-5, 22.12-13 task 2): a delete seeded with one active remote row
// plus one membership returns per-surface counts matching the seed and a
// truthful Spanish message; a missing/again-deleted id returns 404 (rows-
// affected truth, not unconditional success).
func TestContactDeleteResponse(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	me, err := d.CreateUser("me", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	peer, err := d.CreateUser("peer", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	// Owner side: a project I own with the peer as a member.
	ownDir := t.TempDir()
	own, err := d.CreateProject("own", "", ownDir, me.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(own.ID, peer.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	// Collaborator side: one active remote row whose host matches the contact.
	if err := d.AddRemoteProject("http://peer:9091", "rem", 777, t.TempDir(), "rw", "sync_p", "pw", "", 0); err != nil {
		t.Fatal(err)
	}
	// The contact tying them together: server_url host matches the remote row.
	contactID, err := d.UpsertContact(me.ID, peer.ID, "Peer", "", "http://peer:9091")
	if err != nil {
		t.Fatal(err)
	}

	mux := newContactsRenameMux(d)

	del := func(id string) *httptest.ResponseRecorder {
		t.Helper()
		// Trailing-slash path = the 307 redirect target the production route
		// (/api/contacts/) resolves to; reaches handleDelete directly.
		req := httptest.NewRequest("DELETE", "/api/contacts/?id="+id, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, withUserID(req, me.ID))
		return rec
	}

	// ---- 200 with per-surface counts matching the seed ----
	rec := del(strconv.FormatInt(contactID, 10))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete contact: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		Message               string `json:"message"`
		RemoteProjectsRevoked int    `json:"remote_projects_revoked"`
		MembersRevoked        int    `json:"members_revoked"`
		InvitesCancelled      int    `json:"invites_cancelled"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode delete response: %v", err)
	}
	if resp.RemoteProjectsRevoked != 1 {
		t.Errorf("remote_projects_revoked = %d, want 1", resp.RemoteProjectsRevoked)
	}
	if resp.MembersRevoked != 1 {
		t.Errorf("members_revoked = %d, want 1", resp.MembersRevoked)
	}
	if resp.InvitesCancelled != 0 {
		t.Errorf("invites_cancelled = %d, want 0", resp.InvitesCancelled)
	}
	// The Spanish message must state the surfaces that were actually cut.
	if !strings.Contains(resp.Message, "proyecto remoto desvinculado") {
		t.Errorf("message must mention the revoked remote project, got %q", resp.Message)
	}
	if !strings.Contains(resp.Message, "miembro revocado") {
		t.Errorf("message must mention the revoked member, got %q", resp.Message)
	}

	// The access really was cut on the deleter's own DB (not just reported).
	if active, err := d.HasActiveRemoteProject(777); err != nil || active {
		t.Errorf("remote row 777 after delete: active=%v err=%v, want revoked", active, err)
	}
	if _, err := d.GetProjectMember(own.ID, peer.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("membership after delete: err = %v, want sql.ErrNoRows", err)
	}

	// ---- 404 on an id that does not exist ----
	rec = del("99999")
	if rec.Code != http.StatusNotFound {
		t.Errorf("delete unknown id: status = %d, want 404 (body: %s)", rec.Code, rec.Body.String())
	}
	// ---- 404 on re-deleting the same (now gone) contact ----
	rec = del(strconv.FormatInt(contactID, 10))
	if rec.Code != http.StatusNotFound {
		t.Errorf("delete already-deleted id: status = %d, want 404", rec.Code)
	}
}

