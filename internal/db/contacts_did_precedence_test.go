package db

// DID-first contact precedence tests (22.12-01, D-07, owner verdict
// "merge-now (with backup)" — one-way: undoing the unification requires
// re-splitting merged rows).
//
// UpsertContactDIDFirst matches by (local_user_id, did) before
// (local_user_id, remote_user_id): inviting the same DID twice yields exactly
// one contact row even though every project join mints a fresh collab_* user
// id. Task 3 extends this file with the display-name matrix, the union match,
// and the address-less inheritance cases.

import (
	"path/filepath"
	"testing"
)

const (
	testDIDX = "did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	testDIDY = "did:ed25519:CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"
)

func TestIsDIDShape(t *testing.T) {
	if !IsDIDShape(testDIDX) {
		t.Errorf("IsDIDShape(%q) = false, want true", testDIDX)
	}
	for _, bad := range []string{"", "did:ed25519:", "did:ed25519", "did:key:abc", "  ", "operator"} {
		if IsDIDShape(bad) {
			t.Errorf("IsDIDShape(%q) = true, want false", bad)
		}
	}
}

func didRowCount(t *testing.T, d *Database, localUserID int64, did string) int {
	t.Helper()
	contacts, err := d.GetContacts(localUserID)
	if err != nil {
		t.Fatalf("GetContacts: %v", err)
	}
	n := 0
	for _, c := range contacts {
		if c.DID == did {
			n++
		}
	}
	return n
}

// TestUpsertContactDIDFirst_SingleRow: two different remote user ids invited
// with the same DID collapse into exactly one contact row; the already-bound
// positive remote id is never re-pointed by the second invite.
func TestUpsertContactDIDFirst_SingleRow(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "didfirst.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	id1, err := d.UpsertContactDIDFirst(1, 50, testDIDX, "Xavier", "", "")
	if err != nil {
		t.Fatalf("first UpsertContactDIDFirst: %v", err)
	}
	if id1 == 0 {
		t.Fatal("first UpsertContactDIDFirst returned id 0")
	}

	id2, err := d.UpsertContactDIDFirst(1, 51, testDIDX, "Xavier", "", "")
	if err != nil {
		t.Fatalf("second UpsertContactDIDFirst: %v", err)
	}
	if id2 != id1 {
		t.Errorf("same DID twice yielded rows %d and %d, want exactly one row", id1, id2)
	}
	if n := didRowCount(t, d, 1, testDIDX); n != 1 {
		t.Errorf("DID %s has %d rows, want exactly 1", testDIDX, n)
	}

	// The first-bound remote id wins: the second invite must not re-point it.
	contacts, err := d.GetContacts(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range contacts {
		if c.DID == testDIDX && c.RemoteUserID != 50 {
			t.Errorf("DID row re-pointed to remote_user_id %d, want 50", c.RemoteUserID)
		}
	}

	// A different DID still yields its own row.
	if _, err := d.UpsertContactDIDFirst(1, 52, testDIDY, "Yolanda", "", ""); err != nil {
		t.Fatalf("other-DID UpsertContactDIDFirst: %v", err)
	}
	if n := didRowCount(t, d, 1, testDIDY); n != 1 {
		t.Errorf("DID %s has %d rows, want exactly 1", testDIDY, n)
	}
}

// TestUpsertContactDIDFirst_AdoptsPlaceholder: an address-less DID row minted
// by UpsertContactByDID (negative placeholder remote id) adopts the real
// remote id when the triple arrives (D-10), staying a single row.
func TestUpsertContactDIDFirst_AdoptsPlaceholder(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "didadopt.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	placeholderID, err := d.UpsertContactByDID(1, testDIDX, "Xavier", "", "")
	if err != nil {
		t.Fatalf("UpsertContactByDID: %v", err)
	}

	id, err := d.UpsertContactDIDFirst(1, 60, testDIDX, "Xavier", "100.64.0.7:41641", "http://x:9091")
	if err != nil {
		t.Fatalf("UpsertContactDIDFirst: %v", err)
	}
	if id != placeholderID {
		t.Errorf("triple arrival created row %d, want the address-less row %d", id, placeholderID)
	}

	contacts, err := d.GetContacts(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range contacts {
		if c.DID != testDIDX {
			continue
		}
		if c.RemoteUserID != 60 {
			t.Errorf("placeholder not adopted: remote_user_id = %d, want 60", c.RemoteUserID)
		}
		if c.TailcatAddr != "100.64.0.7:41641" || c.ServerURL != "http://x:9091" {
			t.Errorf("triple not inherited: addr=%q url=%q", c.TailcatAddr, c.ServerURL)
		}
	}
}

// TestUpsertContactDIDFirst_EmptyDIDFallsBack: without a DID the legacy
// integer-pair path applies untouched (one row per remote id).
func TestUpsertContactDIDFirst_EmptyDIDFallsBack(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "didempty.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	id1, err := d.UpsertContactDIDFirst(1, 70, "", "Setenta", "", "")
	if err != nil {
		t.Fatal(err)
	}
	id2, err := d.UpsertContactDIDFirst(1, 71, "", "SetentaYUno", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if id1 == id2 {
		t.Errorf("empty-DID upserts collapsed to one row %d, want legacy one-row-per-remote behaviour", id1)
	}
}

func contactDisplayName(t *testing.T, d *Database, localUserID int64, did string, remoteUserID int64) string {
	t.Helper()
	contacts, err := d.GetContacts(localUserID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range contacts {
		if did != "" && c.DID == did {
			return c.DisplayName
		}
		if did == "" && c.RemoteUserID == remoteUserID {
			return c.DisplayName
		}
	}
	t.Fatalf("contact not found (did=%q remote=%d)", did, remoteUserID)
	return ""
}

// TestDisplayNameGuard_Matrix (22.12-01, D-06): a username-shaped incoming
// value (operator, collab_N_N) never overwrites a name already set, on both
// upsert paths. Full 4-cell matrix plus the two preserved behaviours
// (empty-takes-incoming, real-takes-incoming most-recent-wins).
func TestDisplayNameGuard_Matrix(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "didnames.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	const (
		realName = "María del Salón"
		realNew  = "María Nueva"
		userOp   = "operator"
		userCol  = "collab_7_123456789"
	)
	cases := []struct {
		name     string
		upsert   func(incoming string) error
		readback func() string
	}{
		{
			"integer-pair path",
			func(incoming string) error {
				_, err := d.UpsertContact(1, 80, incoming, "", "")
				return err
			},
			func() string { return contactDisplayName(t, d, 1, "", 80) },
		},
		{
			"DID path",
			func(incoming string) error {
				_, err := d.UpsertContactByDID(1, testDIDX, incoming, "", "")
				return err
			},
			func() string { return contactDisplayName(t, d, 1, testDIDX, 0) },
		},
	}

	for _, tc := range cases {
		// Cell 1: stored-real + incoming-username keeps stored.
		if err := tc.upsert(realName); err != nil {
			t.Fatalf("%s seed: %v", tc.name, err)
		}
		for _, uname := range []string{userOp, userCol} {
			if err := tc.upsert(uname); err != nil {
				t.Fatalf("%s upsert %q: %v", tc.name, uname, err)
			}
			if got := tc.readback(); got != realName {
				t.Errorf("%s: stored-real + incoming %q kept %q, want %q", tc.name, uname, got, realName)
			}
		}
		// 22.12-10 (G-22.12-1-2): a literal DID is never a display name —
		// stored-real + incoming-DID keeps stored.
		if err := tc.upsert(testDIDY); err != nil {
			t.Fatalf("%s upsert DID: %v", tc.name, err)
		}
		if got := tc.readback(); got != realName {
			t.Errorf("%s: stored-real + incoming-DID kept %q, want %q", tc.name, got, realName)
		}
		// Preserved: stored-real + incoming-real takes incoming.
		if err := tc.upsert(realNew); err != nil {
			t.Fatalf("%s upsert real: %v", tc.name, err)
		}
		if got := tc.readback(); got != realNew {
			t.Errorf("%s: stored-real + incoming-real kept %q, want most-recent %q", tc.name, got, realNew)
		}
		// Preserved: empty incoming never clobbers.
		if err := tc.upsert(""); err != nil {
			t.Fatalf("%s upsert empty: %v", tc.name, err)
		}
		if got := tc.readback(); got != realNew {
			t.Errorf("%s: empty incoming clobbered to %q, want %q", tc.name, got, realNew)
		}
	}

	// Cells 2-4 on fresh rows (integer path; DID path shares the helper).
	fresh, err := New(filepath.Join(t.TempDir(), "didnames2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()

	// Cell 3 (22.12-10, G-22.12-1-2): empty stored REFUSES a username-shaped
	// incoming — the row keeps an empty name for the neutral display
	// fallback instead of landing a machine string that renders as a DID.
	// (Pre-22.12-10 this took the placeholder verbatim; the tighten keeps
	// cells 1, 2 and 4 plus both preserved behaviours below intact.)
	if _, err := fresh.UpsertContact(1, 81, userOp, "", ""); err != nil {
		t.Fatal(err)
	}
	if got := contactDisplayName(t, fresh, 1, "", 81); got != "" {
		t.Errorf("cell 3: empty stored refused %q, want empty (got %q)", userOp, got)
	}
	if _, err := fresh.UpsertContactByDID(1, testDIDX, userCol, "", ""); err != nil {
		t.Fatal(err)
	}
	if got := contactDisplayName(t, fresh, 1, testDIDX, 0); got != "" {
		t.Errorf("cell 3 DID path: empty stored refused %q, want empty (got %q)", userCol, got)
	}
	// 22.12-10: empty stored REFUSES a DID-shaped incoming too — a literal
	// DID is never a display name (integer path covers the refusal, DID
	// path here for symmetry).
	if _, err := fresh.UpsertContactByDID(1, testDIDY, testDIDY, "", ""); err != nil {
		t.Fatal(err)
	}
	if got := contactDisplayName(t, fresh, 1, testDIDY, 0); got != "" {
		t.Errorf("cell 3 DID path: empty stored refused DID-shaped %q, want empty (got %q)", testDIDY, got)
	}
	// Cell 2: empty stored + incoming-real takes incoming (the machine
	// placeholder never landed per cell 3, so this is empty-takes-real).
	if _, err := fresh.UpsertContact(1, 81, realName, "", ""); err != nil {
		t.Fatal(err)
	}
	if got := contactDisplayName(t, fresh, 1, "", 81); got != realName {
		t.Errorf("cell 2: empty stored + incoming-real kept %q, want %q", got, realName)
	}
	// Cell 4: stored-real + incoming-username keeps stored.
	if _, err := fresh.UpsertContact(1, 81, userCol, "", ""); err != nil {
		t.Fatal(err)
	}
	if got := contactDisplayName(t, fresh, 1, "", 81); got != realName {
		t.Errorf("cell 4: stored-real + incoming-username kept %q, want stored %q", got, realName)
	}
}

// TestSharedProjects_UnionMatch (22.12-01, D-19, F-UAT-24b): a contact whose
// rows arrived with and without tailcat shows every shared project — the
// direction-2 match is the union of tailcat equality and server host
// equality. An unrelated row stays out; a both-keys-empty contact matches
// nothing (WHERE 1=0 preserved).
func TestSharedProjects_UnionMatch(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "didunion.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}

	const (
		tailA = "100.64.0.9:41641"
		hostA = "http://host-a:9091"
	)
	if _, err := d.UpsertContactByDID(owner.ID, testDIDX, "Xavier", tailA, hostA); err != nil {
		t.Fatal(err)
	}
	contactID := contactIDForDID(t, d, owner.ID, testDIDX)

	// Row 1: tailcat match, foreign host. Row 2: host match, no tailcat
	// (the tailcat-less arrival). Row 3: unrelated to both keys.
	if err := d.AddRemoteProject("http://other:9091", "Proyecto Tailcat", 11, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := d.conn.Exec(`UPDATE remote_projects SET tailcat_addr = ? WHERE project_name = ?`, tailA, "Proyecto Tailcat"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject(hostA, "Proyecto Host", 12, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://stranger:9091", "Proyecto Ajeno", 13, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}

	shared, err := d.GetContactSharedProjects(owner.ID, contactID)
	if err != nil {
		t.Fatalf("GetContactSharedProjects: %v", err)
	}
	names := map[string]bool{}
	for _, p := range shared.TheirProjectsWhereICollaborate {
		names[p.Name] = true
	}
	for _, want := range []string{"Proyecto Tailcat", "Proyecto Host"} {
		if !names[want] {
			t.Errorf("union match missing %q (got %v)", want, names)
		}
	}
	if names["Proyecto Ajeno"] {
		t.Errorf("union match leaked unrelated project (got %v)", names)
	}

	// Both-keys-empty contact: default WHERE 1=0, zero matches.
	if _, err := d.UpsertContactByDID(owner.ID, testDIDY, "Yolanda", "", ""); err != nil {
		t.Fatal(err)
	}
	emptyID := contactIDForDID(t, d, owner.ID, testDIDY)
	emptyShared, err := d.GetContactSharedProjects(owner.ID, emptyID)
	if err != nil {
		t.Fatal(err)
	}
	if len(emptyShared.TheirProjectsWhereICollaborate) != 0 {
		t.Errorf("both-keys-empty contact matched %d projects, want 0",
			len(emptyShared.TheirProjectsWhereICollaborate))
	}
}

func contactIDForDID(t *testing.T, d *Database, localUserID int64, did string) int64 {
	t.Helper()
	contacts, err := d.GetContacts(localUserID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range contacts {
		if c.DID == did {
			return c.ID
		}
	}
	t.Fatalf("contact %s not found", did)
	return 0
}

// TestAddresslessDID_Direction1Resolution (22.12-01, D-10): an address-less
// DID row matches no member rows on its own; once the member arrives with
// the same DID (the join-accept shape: DID-first upsert adopts the real user
// id into the placeholder row), direction 1 matches the owned project. The
// later triple arrival fills the same row (never an orphan row beside it).
func TestAddresslessDID_Direction1Resolution(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "diddir1.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	member, err := d.CreateUser("miembro", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("faro", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, member.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	// Address-less DID row: negative placeholder, no tunnel, no projects.
	if _, err := d.UpsertContactByDID(owner.ID, testDIDX, "Xavier", "", ""); err != nil {
		t.Fatal(err)
	}
	placeholderID := contactIDForDID(t, d, owner.ID, testDIDX)
	shared, err := d.GetContactSharedProjects(owner.ID, placeholderID)
	if err != nil {
		t.Fatal(err)
	}
	if len(shared.MyProjectsWhereTheyCollaborate) != 0 {
		t.Fatalf("placeholder row matched %d owned projects, want 0",
			len(shared.MyProjectsWhereTheyCollaborate))
	}

	// The member arrives carrying the same DID: the placeholder row adopts
	// the real id in place (no second row — the v37 partial unique index
	// forbids same-DID siblings), and direction 1 matches from then on.
	adoptedID, err := d.UpsertContactDIDFirst(owner.ID, member.ID, testDIDX, "Xavier", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if adoptedID != placeholderID {
		t.Fatalf("member arrival created row %d beside address-less row %d", adoptedID, placeholderID)
	}
	shared, err = d.GetContactSharedProjects(owner.ID, placeholderID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range shared.MyProjectsWhereTheyCollaborate {
		if p.ID == proj.ID {
			found = true
		}
	}
	if !found {
		t.Errorf("direction 1 did not match member %d after adoption (got %+v)",
			member.ID, shared.MyProjectsWhereTheyCollaborate)
	}

	// Later triple arrival fills the address-less row in place.
	tripleID, err := d.UpsertContactByDID(owner.ID, testDIDX, "", "100.64.0.9:41641", "http://host-a:9091")
	if err != nil {
		t.Fatal(err)
	}
	if tripleID != placeholderID {
		t.Errorf("triple arrival created row %d beside address-less row %d", tripleID, placeholderID)
	}
}


