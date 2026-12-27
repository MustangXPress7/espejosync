package server

import (
	"testing"

	"espejosync/internal/db"
)

// TestNoPullPathDependsOnTheRetiredToggle is a structural guard, not a
// behaviour test.
//
// The bug this whole change exists to kill was a decision that could sit
// undecided: app.js wrote auto_apply=true on every create and join, so the
// checkbox was one-way, and autoSyncEligible then skipped anything with the
// flag off — so the unattended loop that fixes "the invite needs Actualizar"
// switched itself off the moment anyone touched it.
//
// The protection against that regressing is a grep guard: no code path that
// decides what lands unattended may read rp.AutoApply. The flag survives in
// the schema so existing databases migrate, and SetRemoteProjectAutoApply
// still accepts writes so an old frontend posting to the retired endpoint does
// not error, but nothing consults it.
//
// This test would be caught by the compiler too if the field were deleted;
// its job is to fail loudly with a readable message rather than to be a
// mysterious behavioural failure three tracers later.
func TestNoPullPathDependsOnTheRetiredToggle(t *testing.T) {
	// A row with the flag explicitly off must behave exactly like one with it
	// on. If the field ever starts mattering again, this diverges.
	base := &db.RemoteProject{
		ID: 1, ServerURL: "http://owner:8080", ProjectID: 1,
		LocalPath: "C:\\x", Username: "u", Password: "p",
	}
	flagOn := *base
	flagOn.AutoApply = true
	flagOff := *base
	flagOff.AutoApply = false

	on := autoSyncEligible(&flagOn, false, false)
	off := autoSyncEligible(&flagOff, false, false)
	if on != off {
		t.Fatalf("autoSyncEligible depends on the retired toggle: flag on=%v flag off=%v", on, off)
	}
	if !on {
		t.Fatal("a fully configured share must be eligible for unattended sync")
	}
}
