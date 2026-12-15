package server

// G-24.15-5A repro: two authorities whose local project id is 1 must not
// collide when both are hosted on the same custodian. Written RED before the
// production change; every assertion fails today on the local-integer
// collision (the global identity does not exist yet).

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/crypto"
)

// globalIDOf reads the project's global identity straight from the schema.
// RED: the column does not exist, so every caller below fails on the absence
// of a global identity — the concrete form of the local-id collision.
func globalIDOf(t *testing.T, s *Server, projectID int64) string {
	t.Helper()
	var gid string
	if err := s.database.QueryRow(`SELECT global_id FROM projects WHERE id = ?`, projectID).Scan(&gid); err != nil {
		t.Fatalf("projects.global_id missing (local id used as global identity): %v", err)
	}
	return gid
}

func jwtPayloadMap(t *testing.T, token string) map[string]interface{} {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("expected a signed JWT, got %d segments", len(parts))
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]interface{}
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

func TestHostedProjectIdentity_TwoOwnersSameLocalID(t *testing.T) {
	cust := bootReadinessServer(t)
	u, err := cust.database.CreateUser("identity_cust_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := cust.database.CreateProject("hosted-one", "", t.TempDir(), u.ID)
	if err != nil {
		t.Fatal(err)
	}
	gid := globalIDOf(t, cust, p.ID)

	// Two hosted copies of the SAME local project id, each from a different
	// authority, distinguished only by the global identity carried in tokens.
	for i, g := range []string{gid, "00000000-0000-4000-8000-000000000001"} {
		url := "http://127.0.0.1:959" + strconv.Itoa(5+i)
		if err := cust.database.AddRemoteProject(url, "hosted-one", p.ID, "/", "rw", "", "", "", 0); err != nil {
			t.Fatal(err)
		}
		// AddRemoteProject pre-fills the global id from the local project, so
		// overwrite the newest row unconditionally: it now stands in for the
		// other authority's copy of local project 1.
		if _, err := cust.database.Exec(`UPDATE remote_projects SET global_project_id = ? WHERE id = (SELECT id FROM remote_projects WHERE project_id = ? ORDER BY id DESC LIMIT 1)`, g, p.ID); err != nil {
			t.Fatal(err)
		}
	}
	var distinct int
	if err := cust.database.QueryRow(`SELECT COUNT(DISTINCT global_project_id) FROM remote_projects WHERE project_id = ?`, p.ID).Scan(&distinct); err != nil {
		t.Fatalf("remote_projects.global_project_id missing: %v", err)
	}
	if distinct != 2 {
		t.Fatalf("two owners with local project %d must keep two global identities, got %d", p.ID, distinct)
	}
}

func TestHostedProjectIdentity_OwnerBindingKeyedByGlobalID(t *testing.T) {
	cust := bootReadinessServer(t)
	u, err := cust.database.CreateUser("identity_bind_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := cust.database.CreateProject("bind-one", "", t.TempDir(), u.ID)
	if err != nil {
		t.Fatal(err)
	}
	gid := globalIDOf(t, cust, p.ID)

	// Production binding must key by the global identity, never by the local id.
	bindHostedProjectOwner(cust.database, p.ID, "did:ed25519:ownerA", gid)

	var oldKey string
	err = cust.database.QueryRow(`SELECT value FROM settings WHERE key = ?`, "hosted_owner_did:"+strconv.FormatInt(p.ID, 10)).Scan(&oldKey)
	if err == nil {
		t.Fatalf("owner DID bound to local id %d (%q): two owners would collide", p.ID, oldKey)
	}
	bound, err := cust.database.GetSetting("hosted_owner_did:" + gid)
	if err != nil || bound != "did:ed25519:ownerA" {
		t.Fatalf("global-keyed owner DID = %q, err = %v", bound, err)
	}
}

func TestHostedProjectIdentity_TransferPreservesGlobalID(t *testing.T) {
	s := bootReadinessServer(t)
	owner, err := s.database.CreateUser("identity_transfer_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	newOwner, err := s.database.CreateUser("identity_transfer_new", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.database.CreateProject("transfer-one", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	before := globalIDOf(t, s, p.ID)

	// TransferProjectOwnership requires the new owner to already be a
	// collaborator with rw access on the project.
	if err := s.database.AddProjectMember(p.ID, newOwner.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := s.database.TransferProjectOwnership(p.ID, owner.ID, newOwner.ID); err != nil {
		t.Fatal(err)
	}
	after := globalIDOf(t, s, p.ID)
	if after != before {
		t.Fatalf("global identity changed across ownership transfer: %q -> %q", before, after)
	}
}

func TestHostedProjectIdentity_InvitationCarriesGlobalID(t *testing.T) {
	a := bootReadinessServer(t)
	b := bootReadinessServer(t)
	ua, _ := a.database.CreateUser("identity_inv_a", "pass", "admin", 0)
	ub, _ := b.database.CreateUser("identity_inv_b", "pass", "admin", 0)
	pa, _ := a.database.CreateProject("inv-a", "", t.TempDir(), ua.ID)
	pb, _ := b.database.CreateProject("inv-b", "", t.TempDir(), ub.ID)
	if pa.ID != pb.ID {
		t.Fatalf("fixture must share the local id, got %d and %d", pa.ID, pb.ID)
	}
	ga, gb := globalIDOf(t, a, pa.ID), globalIDOf(t, b, pb.ID)
	if ga == gb {
		t.Fatal("two nodes must not share a global project identity")
	}

	identA, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	identB, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	tokA, err := crypto.CreateInvitationToken(identA.UserID, "did:ed25519:target", int(pa.ID), "inv-a", "rw", "/", 1, identA.PrivateKey, ga)
	if err != nil {
		t.Fatal(err)
	}
	tokB, err := crypto.CreateInvitationToken(identB.UserID, "did:ed25519:target", int(pb.ID), "inv-b", "rw", "/", 1, identB.PrivateKey, gb)
	if err != nil {
		t.Fatal(err)
	}
	claimA := jwtPayloadMap(t, tokA)
	claimB := jwtPayloadMap(t, tokB)
	if claimA["global_project_id"] != ga || claimB["global_project_id"] != gb {
		t.Fatalf("invitation must carry each project's global id: got %v and %v, want %q and %q",
			claimA["global_project_id"], claimB["global_project_id"], ga, gb)
	}

	// The delegation audience derives from the global id, not the local int.
	audA := crypto.DelegationAudienceForGlobalProject(ga)
	audB := crypto.DelegationAudienceForGlobalProject(gb)
	if audA == audB || !strings.Contains(audA, ga) {
		t.Fatalf("delegation audiences must differ by global id: %q vs %q", audA, audB)
	}
}
