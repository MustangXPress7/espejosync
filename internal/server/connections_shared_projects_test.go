package server

// Phase 23.19 plan 05 (D-10/D-11, T-23.19-04/05): the shared-projects
// endpoint must expose membership and ownership only for an accepted contact
// that belongs to the caller. Every assertion drives the registered mux with
// the real gate cookie so a 404/401 cannot hide behind a direct handler call.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"espejosync/internal/db"
)

type sharedProjectsTestRig struct {
	srv      *Server
	mux      http.Handler
	cookie   string
	operator int64
}

func newSharedProjectsTestRig(t *testing.T) *sharedProjectsTestRig {
	t.Helper()
	srv := bootReadinessServer(t)
	op, err := srv.database.CreateUser("operator_shared", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookie, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	return &sharedProjectsTestRig{srv: srv, mux: mux, cookie: cookie, operator: op.ID}
}

func (rig *sharedProjectsTestRig) get(t *testing.T, contactID int64, cookie string) *httptest.ResponseRecorder {
	t.Helper()
	path := "/api/contacts/" + strconv.FormatInt(contactID, 10) + "/shared-projects"
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	rig.mux.ServeHTTP(rec, req)
	return rec
}

func decodeSharedProjects(t *testing.T, rec *httptest.ResponseRecorder) *db.ContactSharedProjects {
	t.Helper()
	var shared db.ContactSharedProjects
	if err := json.Unmarshal(rec.Body.Bytes(), &shared); err != nil {
		t.Fatalf("invalid shared-projects JSON %q: %v", rec.Body.String(), err)
	}
	return &shared
}

// TestSharedProjectsAcceptedWithProjects pins the accepted-contact case in
// both directions: the operator's project where the contact collaborates and
// the contact's hosted project where the operator collaborates.
func TestSharedProjectsAcceptedWithProjects(t *testing.T) {
	rig := newSharedProjectsTestRig(t)
	d := rig.srv.database

	proj, err := d.CreateProject("Proyecto compartido", "", t.TempDir(), rig.operator)
	if err != nil {
		t.Fatal(err)
	}
	member, err := d.CreateUser("collab_shared_1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, member.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	const (
		did     = "did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		tcAddr  = "100.64.0.9:41641"
		baseURL = "https://peer.example:9091"
	)
	contactID, err := d.UpsertContactDIDFirst(rig.operator, member.ID, did, "Colaborador", tcAddr, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactVerified(rig.operator, did); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject(baseURL, "Proyecto remoto", 77, "/", "rw", "u", "p", tcAddr, 0); err != nil {
		t.Fatal(err)
	}

	rec := rig.get(t, contactID, rig.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("accepted contact: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	shared := decodeSharedProjects(t, rec)
	foundMine := false
	for _, p := range shared.MyProjectsWhereTheyCollaborate {
		if p.ID == proj.ID {
			foundMine = true
		}
	}
	if !foundMine {
		t.Errorf("accepted contact's ownership/membership missing: %+v", shared.MyProjectsWhereTheyCollaborate)
	}
	foundTheirs := false
	for _, p := range shared.TheirProjectsWhereICollaborate {
		if p.Name == "Proyecto remoto" {
			foundTheirs = true
		}
	}
	if !foundTheirs {
		t.Errorf("accepted contact's hosted project missing: %+v", shared.TheirProjectsWhereICollaborate)
	}
}

// TestSharedProjectsAcceptedWithoutProjects pins D-10's data side: an accepted
// contact with no shared projects returns both lists empty, so the UI can
// render the explicit "Sin proyectos" label instead of omitting the section.
func TestSharedProjectsAcceptedWithoutProjects(t *testing.T) {
	rig := newSharedProjectsTestRig(t)
	d := rig.srv.database

	const did = "did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	contactID, err := d.UpsertContactByDID(rig.operator, did, "Sin proyectos", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactVerified(rig.operator, did); err != nil {
		t.Fatal(err)
	}

	rec := rig.get(t, contactID, rig.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("accepted empty contact: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	shared := decodeSharedProjects(t, rec)
	if len(shared.MyProjectsWhereTheyCollaborate) != 0 || len(shared.TheirProjectsWhereICollaborate) != 0 {
		t.Fatalf("empty contact must expose no projects, got %+v", shared)
	}
}

// TestSharedProjectsPendingExposesNothing pins D-11: a pending contact never
// presents membership or ownership even when rows would otherwise match it.
func TestSharedProjectsPendingExposesNothing(t *testing.T) {
	rig := newSharedProjectsTestRig(t)
	d := rig.srv.database

	proj, err := d.CreateProject("Proyecto del pendiente", "", t.TempDir(), rig.operator)
	if err != nil {
		t.Fatal(err)
	}
	member, err := d.CreateUser("collab_pending_1", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, member.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	const (
		did     = "did:ed25519:CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"
		tcAddr  = "100.64.0.10:41641"
		baseURL = "https://pending.example:9091"
	)
	// A DID-first row with a positive remote id but no authenticated exchange
	// stays pending: only the join/accept path stamps verified_at.
	contactID, err := d.UpsertContactDIDFirst(rig.operator, member.ID, did, "Pendiente", tcAddr, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject(baseURL, "Proyecto del pendiente", 88, "/", "rw", "u", "p", tcAddr, 0); err != nil {
		t.Fatal(err)
	}

	rec := rig.get(t, contactID, rig.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("pending contact: want 200 with an empty payload, got %d (%s)", rec.Code, rec.Body.String())
	}
	shared := decodeSharedProjects(t, rec)
	if len(shared.MyProjectsWhereTheyCollaborate) != 0 || len(shared.TheirProjectsWhereICollaborate) != 0 {
		t.Fatalf("pending contact must not expose membership or ownership, got %+v", shared)
	}
}

// TestSharedProjectsMuxAuthScoping proves the real gate and the caller scope:
// a request without a cookie is 401 and another user's contact is 404, not a
// cross-user read (T-23.19-04).
func TestSharedProjectsMuxAuthScoping(t *testing.T) {
	rig := newSharedProjectsTestRig(t)
	d := rig.srv.database

	const did = "did:ed25519:DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD"
	contactID, err := d.UpsertContactByDID(rig.operator, did, "Propio", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactVerified(rig.operator, did); err != nil {
		t.Fatal(err)
	}

	unauthorized := rig.get(t, contactID, "")
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: want 401 through real gateMW, got %d", unauthorized.Code)
	}

	stranger, err := d.CreateUser("stranger_shared", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	const strangerDID = "did:ed25519:EEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEE"
	strangerContact, err := d.UpsertContactByDID(stranger.ID, strangerDID, "Ajeno", "", "")
	if err != nil {
		t.Fatal(err)
	}
	forbidden := rig.get(t, strangerContact, rig.cookie)
	if forbidden.Code != http.StatusNotFound {
		t.Fatalf("foreign contact: want 404, got %d (%s)", forbidden.Code, forbidden.Body.String())
	}
}

// TestSharedProjectsCollaboratorSeesCommonProjects pins the owner's 23.19-09
// report: the CALLER is a collaborator (not the owner) of a project and the
// contact collaborates on it too. The project must show up even though the
// caller owns nothing — previously only p.owner_id = localUserID was queried.
func TestSharedProjectsCollaboratorSeesCommonProjects(t *testing.T) {
	rig := newSharedProjectsTestRig(t)
	d := rig.srv.database

	authority, err := d.CreateUser("authority_common", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("Proyecto en comun", "", t.TempDir(), authority.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The authenticated caller and the contact are both approved members.
	if err := d.AddProjectMember(proj.ID, rig.operator, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	contactUser, err := d.CreateUser("companero_common", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, contactUser.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	const did = "did:ed25519:FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFF"
	contactID, err := d.UpsertContactDIDFirst(rig.operator, contactUser.ID, did, "Companero", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactVerified(rig.operator, did); err != nil {
		t.Fatal(err)
	}

	rec := rig.get(t, contactID, rig.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("collaborator caller: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	shared := decodeSharedProjects(t, rec)
	found := false
	for _, p := range shared.TheirProjectsWhereICollaborate {
		if p.ID == proj.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("collaborator must see the project in common: %+v", shared.TheirProjectsWhereICollaborate)
	}
}

// TestSharedProjectsCollaboratorMatchesContactByDID proves the collaborator
// join resolves the contact by DID through remote_project_members, not only by
// a positive remote_user_id in project_members (D-09 identity key).
func TestSharedProjectsCollaboratorMatchesContactByDID(t *testing.T) {
	rig := newSharedProjectsTestRig(t)
	d := rig.srv.database

	authority, err := d.CreateUser("authority_did_common", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("Proyecto por DID", "", t.TempDir(), authority.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, rig.operator, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	const did = "did:ed25519:111111111111111111111111111111111111111111111"
	contactID, err := d.UpsertContactByDID(rig.operator, did, "Companero DID", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactVerified(rig.operator, did); err != nil {
		t.Fatal(err)
	}
	// The contact participates in the same project by DID, approved.
	if err := d.AddRemoteProjectMember(proj.ID, &contactID, did, "collaborator", "approved"); err != nil {
		t.Fatal(err)
	}

	rec := rig.get(t, contactID, rig.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("DID collaborator caller: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	shared := decodeSharedProjects(t, rec)
	found := false
	for _, p := range shared.TheirProjectsWhereICollaborate {
		if p.ID == proj.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("DID-registered contact must resolve the shared project: %+v", shared.TheirProjectsWhereICollaborate)
	}
}

// TestSharedProjectsServerContactHostedProjects covers a server contact with a
// tailcat address: the hosted projects with a valid grant are exposed to the
// collaborator as shared projects, grouped by tailcat (never by server_url).
func TestSharedProjectsServerContactHostedProjects(t *testing.T) {
	rig := newSharedProjectsTestRig(t)
	d := rig.srv.database

	const (
		did     = "did:ed25519:222222222222222222222222222222222222222222222"
		tcAddr  = "100.64.0.77:41641"
		baseURL = "https://server.example:9091"
	)
	contactID, err := d.UpsertContactByDID(rig.operator, did, "Servidor", tcAddr, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactKind(rig.operator, did, db.ContactKindServer); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactVerified(rig.operator, did); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject(baseURL, "Alojado accesible", 91, "/", "rw", "u", "p", tcAddr, 0); err != nil {
		t.Fatal(err)
	}

	rec := rig.get(t, contactID, rig.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("server contact: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	shared := decodeSharedProjects(t, rec)
	found := false
	for _, p := range shared.TheirProjectsWhereICollaborate {
		if p.Name == "Alojado accesible" {
			found = true
			// Identity is the tailcat address, never the server URL (D-09).
			if strings.Contains(p.OwnerName, "server.example") {
				t.Errorf("hosted project owner must not be the server_url host: %q", p.OwnerName)
			}
		}
	}
	if !found {
		t.Fatalf("server contact must expose the hosted project: %+v", shared.TheirProjectsWhereICollaborate)
	}
}

// TestSharedProjectsServerContactByDIDGrant proves perspective (b) works with
// DID identity alone (no tailcat/server_url): a valid, non-revoked grant row
// on a hosted project resolves by the approved owner DID.
func TestSharedProjectsServerContactByDIDGrant(t *testing.T) {
	rig := newSharedProjectsTestRig(t)
	d := rig.srv.database

	const (
		did     = "did:ed25519:333333333333333333333333333333333333333333333"
		baseURL = "https://didsrv.example:9091"
	)
	contactID, err := d.UpsertContactByDID(rig.operator, did, "Servidor DID", "", baseURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactKind(rig.operator, did, db.ContactKindServer); err != nil {
		t.Fatal(err)
	}
	if err := d.MarkContactVerified(rig.operator, did); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject(baseURL, "Alojado por DID", 92, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	remote, err := d.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	var rpID int64
	for _, rp := range remote {
		if rp.ProjectID == 92 {
			rpID = int64(rp.ID)
		}
	}
	if rpID == 0 {
		t.Fatal("remote project row not found")
	}
	if err := d.AddRemoteProjectMember(rpID, nil, did, "owner", "approved"); err != nil {
		t.Fatal(err)
	}

	rec := rig.get(t, contactID, rig.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("DID server contact: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	shared := decodeSharedProjects(t, rec)
	found := false
	for _, p := range shared.TheirProjectsWhereICollaborate {
		if p.Name == "Alojado por DID" {
			found = true
		}
	}
	if !found {
		t.Fatalf("DID-identified server contact must expose the hosted project: %+v", shared.TheirProjectsWhereICollaborate)
	}
}

// TestSharedProjectsThreeNodeRoles is the 23.19-09 three-node integration: an
// authority node owns a project, a custodian node hosts it and a collaborator
// node holds contacts for both. Through real muxes and gate cookies the
// collaborator expands the SERVER contact (sees the hosted project with its
// grant) and the PERSON contact (sees the project they have in common). Every
// identity is DID/tailcat — server_url is metadata only (D-09).
func TestSharedProjectsThreeNodeRoles(t *testing.T) {
	const (
		authorityDID   = "did:ed25519:444444444444444444444444444444444444444444444"
		custodianDID   = "did:ed25519:555555555555555555555555555555555555555555555"
		companeroDID   = "did:ed25519:666666666666666666666666666666666666666666666"
		custodianTc    = "100.64.0.88:41641"
		custodianURL   = "https://custodian-3n.example:9091"
		hostedName     = "Alojado por custodio"
		commonName     = "Proyecto en comun 3n"
		hostedRemoteID = 77
	)

	// Node 1 — authority: owns the canonical project and binds its DID.
	authority := newSharedProjectsTestRig(t)
	owned, err := authority.srv.database.CreateProject(commonName, "", t.TempDir(), authority.operator)
	if err != nil {
		t.Fatal(err)
	}

	// Node 2 — custodian (servidor): hosts the project with a valid grant and
	// the authority's approved owner DID binding (same shape as a real accept).
	custodian := newSharedProjectsTestRig(t)
	if err := custodian.srv.database.AddRemoteProject(custodianURL, hostedName, hostedRemoteID, "/", "rw", "u", "p", custodianTc, 0); err != nil {
		t.Fatal(err)
	}
	remote, err := custodian.srv.database.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	var hostedRowID int64
	for _, rp := range remote {
		if rp.ProjectID == hostedRemoteID {
			hostedRowID = int64(rp.ID)
		}
	}
	if hostedRowID == 0 {
		t.Fatal("custodian hosted row not found")
	}
	if err := custodian.srv.database.AddRemoteProjectMember(hostedRowID, nil, authorityDID, "owner", "approved"); err != nil {
		t.Fatal(err)
	}

	// Node 3 — collaborator: the authenticated caller owns nothing. It holds a
	// server contact for the custodian and a person contact for a companion.
	collab := newSharedProjectsTestRig(t)
	cd := collab.srv.database

	// (a) server contact + hosted project reachable through tailcat/DID grant.
	serverContact, err := cd.UpsertContactByDID(collab.operator, custodianDID, "Servidor custodio", custodianTc, custodianURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := cd.MarkContactKind(collab.operator, custodianDID, db.ContactKindServer); err != nil {
		t.Fatal(err)
	}
	if err := cd.MarkContactVerified(collab.operator, custodianDID); err != nil {
		t.Fatal(err)
	}
	if err := cd.AddRemoteProject(custodianURL, hostedName, hostedRemoteID, "/", "rw", "u", "p", custodianTc, 0); err != nil {
		t.Fatal(err)
	}

	// (b) person contact + a project where BOTH the caller and the contact are
	// approved members (the authority owns it). The authority's own project id
	// ties node 1 to node 3 without ever keying on a URL.
	person, err := cd.CreateUser("companero_3n", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	sharedProject, err := cd.CreateProject(commonName, "", t.TempDir(), authority.operator)
	if err != nil {
		t.Fatal(err)
	}
	if sharedProject.Name != owned.Name {
		t.Fatalf("mirrored project drifted across nodes: %q vs %q", sharedProject.Name, owned.Name)
	}
	if err := cd.AddProjectMember(sharedProject.ID, collab.operator, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := cd.AddProjectMember(sharedProject.ID, person.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	personContact, err := cd.UpsertContactDIDFirst(collab.operator, person.ID, companeroDID, "Companero 3n", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := cd.MarkContactVerified(collab.operator, companeroDID); err != nil {
		t.Fatal(err)
	}

	// Expand the SERVER contact: the hosted project with a grant is visible.
	serverRec := collab.get(t, serverContact, collab.cookie)
	if serverRec.Code != http.StatusOK {
		t.Fatalf("server contact: want 200, got %d (%s)", serverRec.Code, serverRec.Body.String())
	}
	serverShared := decodeSharedProjects(t, serverRec)
	hostedFound := false
	for _, p := range serverShared.TheirProjectsWhereICollaborate {
		if p.Name == hostedName && !strings.Contains(p.OwnerName, "custodian-3n") {
			hostedFound = true
		}
	}
	if !hostedFound {
		t.Fatalf("collaborator must see the custodian's hosted project: %+v", serverShared.TheirProjectsWhereICollaborate)
	}

	// Expand the PERSON contact: the project in common is visible even though
	// the caller owns nothing on this node.
	personRec := collab.get(t, personContact, collab.cookie)
	if personRec.Code != http.StatusOK {
		t.Fatalf("person contact: want 200, got %d (%s)", personRec.Code, personRec.Body.String())
	}
	personShared := decodeSharedProjects(t, personRec)
	commonFound := false
	for _, p := range personShared.TheirProjectsWhereICollaborate {
		if p.ID == sharedProject.ID {
			commonFound = true
		}
	}
	if !commonFound {
		t.Fatalf("collaborator must see the project in common: %+v", personShared.TheirProjectsWhereICollaborate)
	}
}
