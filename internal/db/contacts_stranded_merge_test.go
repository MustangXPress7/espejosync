package db

// Stranded-row merge tests (22.12-08, G-22.12-1-5, D-07 one-way: undoing a
// merge requires re-splitting the rows).
//
// A pre-fix DID-less accept minted a permanently DID-less row beside the
// pre-existing LAN-leg DID row. MergeStrandedContactIntoDID folds the orphan
// into the true-DID survivor using the two existing keys only — survivor by
// (local_user_id, did), orphan by (local_user_id, remote_user_id) with an
// empty DID — so DID-first stays the unification key.

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// TestContactsV38_StrandedRowMergesIntoDID: a DID-less row minted by a legacy
// accept, followed by a DID arrival for the same membership, converges to
// exactly one row — correct name kept per the D-06 guard, tunnel filled,
// live membership adopted from the placeholder, orphan deleted, audit row
// written with both row ids (T-22.12-08-03).
func TestContactsV38_StrandedRowMergesIntoDID(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "stranded.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}

	// LAN-leg survivor: the joiner's TRUE DID with an odd FromName-derived
	// name and no addresses yet (address-less DID row, D-10 shape).
	survivorID, err := d.UpsertContactByDID(owner.ID, testDIDX, "operator", "", "")
	if err != nil {
		t.Fatalf("seed survivor: %v", err)
	}

	// Legacy DID-less accept mints the stranded row for the live membership.
	orphanID, err := d.UpsertContact(owner.ID, 51, "Maria Correcta", "100.64.0.9:41641", "http://colab:9091")
	if err != nil {
		t.Fatalf("seed orphan: %v", err)
	}

	// The DID arrives for that same membership (post-fix accept shape).
	keptID, merged, err := d.MergeStrandedContactIntoDID(owner.ID, 51, testDIDX)
	if err != nil {
		t.Fatalf("MergeStrandedContactIntoDID: %v", err)
	}
	if !merged {
		t.Error("merge reported no merge, want a stranded row folded")
	}
	if keptID != survivorID {
		t.Errorf("merge kept row %d, want the DID survivor %d (never delete the DID row)", keptID, survivorID)
	}

	contacts, err := d.GetContacts(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(contacts) != 1 {
		t.Fatalf("after merge: %d contact rows, want exactly 1", len(contacts))
	}
	c := contacts[0]
	if c.DID != testDIDX {
		t.Errorf("survivor did = %q, want %q", c.DID, testDIDX)
	}
	if c.DisplayName != "Maria Correcta" {
		t.Errorf("survivor name = %q, want the correct orphan name (D-06 guard)", c.DisplayName)
	}
	if c.TailcatAddr != "100.64.0.9:41641" || c.ServerURL != "http://colab:9091" {
		t.Errorf("survivor tunnel not filled from orphan: addr=%q url=%q", c.TailcatAddr, c.ServerURL)
	}
	if c.RemoteUserID != 51 {
		t.Errorf("survivor remote_user_id = %d, want the live membership 51 adopted from the placeholder", c.RemoteUserID)
	}
	if c.VerifiedAt != "" {
		t.Errorf("merge invented verified_at %q: an unverified orphan must never verify the keeper", c.VerifiedAt)
	}

	// Audit trail carries both row ids.
	acts, err := d.GetActivity(owner.ID, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	wantOrphan, wantSurvivor := fmt.Sprintf("%d", orphanID), fmt.Sprintf("%d", survivorID)
	found := false
	for _, a := range acts {
		if a.Action == "contact_merged" && strings.Contains(a.Details, wantOrphan) && strings.Contains(a.Details, wantSurvivor) {
			found = true
		}
	}
	if !found {
		t.Errorf("no contact_merged activity row with both ids %d and %d (got %+v)", orphanID, survivorID, acts)
	}

	// Re-running the merge is a no-op: the orphan is gone.
	if keptID2, merged2, err := d.MergeStrandedContactIntoDID(owner.ID, 51, testDIDX); err != nil {
		t.Fatalf("second merge: %v", err)
	} else if merged2 || keptID2 != survivorID {
		t.Errorf("second merge = (%d, %v), want (%d, false)", keptID2, merged2, survivorID)
	}

	// A malformed or empty DID never merges and never errors.
	if _, merged3, err := d.MergeStrandedContactIntoDID(owner.ID, 51, "not-a-did"); err != nil || merged3 {
		t.Errorf("malformed DID merge = (_, %v, %v), want (_, false, nil)", merged3, err)
	}
	if _, merged4, err := d.MergeStrandedContactIntoDID(owner.ID, 51, ""); err != nil || merged4 {
		t.Errorf("empty DID merge = (_, %v, %v), want (_, false, nil)", merged4, err)
	}
}

// TestContactsV38_StrandedMergeKeepsSetNameAndAddresses: when the survivor
// already carries a real name and tunnel, the merge fills nothing over them —
// the username-shaped orphan name never clobbers (D-06 guard), the survivor
// keeps its tunnel (fill-empty-only), and an already-bound positive member
// id is never re-pointed (DIDFirst rule mirrored).
func TestContactsV38_StrandedMergeKeepsSetNameAndAddresses(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "strandedkeep.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}

	survivorID, err := d.UpsertContactDIDFirst(owner.ID, 50, testDIDY, "Maria del Salon", "100.64.0.5:41641", "http://owner-lan:9091")
	if err != nil {
		t.Fatalf("seed survivor: %v", err)
	}
	if _, err := d.UpsertContact(owner.ID, 51, "operator", "100.64.0.9:41641", "http://colab:9091"); err != nil {
		t.Fatalf("seed orphan: %v", err)
	}

	keptID, merged, err := d.MergeStrandedContactIntoDID(owner.ID, 51, testDIDY)
	if err != nil {
		t.Fatalf("MergeStrandedContactIntoDID: %v", err)
	}
	if !merged || keptID != survivorID {
		t.Fatalf("merge = (%d, %v), want (%d, true)", keptID, merged, survivorID)
	}

	contacts, err := d.GetContacts(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(contacts) != 1 {
		t.Fatalf("after merge: %d contact rows, want exactly 1", len(contacts))
	}
	c := contacts[0]
	if c.DisplayName != "Maria del Salon" {
		t.Errorf("survivor name = %q, want the set name kept (username-shaped orphan must not clobber)", c.DisplayName)
	}
	if c.TailcatAddr != "100.64.0.5:41641" || c.ServerURL != "http://owner-lan:9091" {
		t.Errorf("survivor tunnel clobbered: addr=%q url=%q", c.TailcatAddr, c.ServerURL)
	}
	if c.RemoteUserID != 50 {
		t.Errorf("survivor remote_user_id = %d, want the bound 50 kept (never re-point positive)", c.RemoteUserID)
	}
}

// TestContactsV38_NoSurvivorDegradesToBind: when no DID row exists yet, the
// merge degrades to the BindContactDID backfill onto this membership's row —
// reported as no merge, exactly one row, DID bound.
func TestContactsV38_NoSurvivorDegradesToBind(t *testing.T) {
	d, err := New(filepath.Join(t.TempDir(), "strandedbind.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}

	rowID, err := d.UpsertContact(owner.ID, 51, "Maria Correcta", "", "")
	if err != nil {
		t.Fatalf("seed row: %v", err)
	}

	keptID, merged, err := d.MergeStrandedContactIntoDID(owner.ID, 51, testDIDX)
	if err != nil {
		t.Fatalf("MergeStrandedContactIntoDID: %v", err)
	}
	if merged {
		t.Error("bind-only path reported a merge, want merged=false")
	}
	if keptID != rowID {
		t.Errorf("bind-only path kept row %d, want the bound row %d", keptID, rowID)
	}

	contacts, err := d.GetContacts(owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(contacts) != 1 || contacts[0].DID != testDIDX {
		t.Errorf("after bind: %+v, want exactly one row with the DID bound", contacts)
	}
}
