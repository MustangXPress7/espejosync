package server

// Phase 23.15 plan 02, must-have truth 4 (D-06 / INV-08): INVARIANTS.md must
// record, in the same PR as the code, that B abides by the authority's approved
// change, may keep the rejected version as a workspace "Copia", and re-enqueues
// a NEW change learned from it, with the documented reason.
//
// Before this test the only verification was an ad-hoc grep in the plan verify
// block (summary coverage D3, kind: other). This is the durable, runnable guard
// for that truth: it fails if the required wording regresses from INV-08.

import (
	"os"
	"strings"
	"testing"
)

func TestINV08DocumentsAcatoCopiaNewChange(t *testing.T) {
	data, err := os.ReadFile("../../INVARIANTS.md")
	if err != nil {
		t.Fatalf("read INVARIANTS.md: %v", err)
	}
	doc := string(data)

	start := strings.Index(doc, "### INV-08")
	if start < 0 {
		t.Fatal("INV-08 section not found in INVARIANTS.md")
	}
	rest := doc[start:]

	// The section ends at the next heading of the same or a higher level.
	end := len(rest)
	for _, marker := range []string{"\n### INV-09", "\n## "} {
		if i := strings.Index(rest, marker); i >= 0 && i < end {
			end = i
		}
	}
	section := rest[:end]

	required := []struct {
		label  string
		needle string
	}{
		{"acato (B acata lo aprobado)", "acata"},
		{"Copia en el workspace", "Copia"},
		{"cambio nuevo reenviado", "cambio nuevo"},
		{"razon documentada", "no se negocia con un inbox local"},
	}
	for _, r := range required {
		if !strings.Contains(section, r.needle) {
			t.Errorf("INV-08 must contain %q (%s); section was:\n%s", r.needle, r.label, section)
		}
	}
}
