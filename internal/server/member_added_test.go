package server

import (
	"strconv"
	"strings"
	"testing"
)

// TestMemberAddedEnqueueIdempotent locks 24.7-02: enqueueMemberAdded creates
// exactly one member_added parking row per member per project and is a no-op
// on repeat (no duplicate notifications to the owner).
func TestMemberAddedEnqueueIdempotent(t *testing.T) {
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("member-added-proj", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	memberDID := "did:ed25519:alice"
	enqueueMemberAdded(srv.database, project.ID, memberDID, "Alice")
	enqueueMemberAdded(srv.database, project.ID, memberDID, "Alice") // duplicate: no-op

	var count int
	if err := srv.database.QueryRow(
		`SELECT COUNT(*) FROM parking WHERE project_id=? AND kind='member_added' AND origin_did=?`,
		project.ID, memberDID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("member_added rows = %d, want 1", count)
	}
	var payload string
	if err := srv.database.QueryRow(
		`SELECT payload FROM parking WHERE project_id=? AND kind='member_added' AND origin_did=?`,
		project.ID, memberDID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload, `"project_id":`) ||
		!strings.Contains(payload, `"member_did":"did:ed25519:alice"`) ||
		!strings.Contains(payload, `"member_name":"Alice"`) {
		t.Fatalf("member_added payload missing fields: %s", payload)
	}
}

// TestMemberAddedOnRegisterRedeemedToken locks 24.7-02: registering a
// collaborator via authority-signed token (registerRedeemedTokenMember) enqueues
// a member_added notification addressed to the project owner.
func TestMemberAddedOnRegisterRedeemedToken(t *testing.T) {
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("member-added-token-proj", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	registerRedeemedTokenMember(srv.database, project.ID, "did:ed25519:bob", "rw")

	var count int
	if err := srv.database.QueryRow(
		`SELECT COUNT(*) FROM parking WHERE project_id=? AND kind='member_added' AND origin_did='did:ed25519:bob'`,
		project.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("member_added rows = %d, want 1", count)
	}
}
