package sync

import (
	"strings"
	"testing"
)

func TestComputeLineDiff(t *testing.T) {
	tests := []struct {
		name     string
		old      string
		new      string
		wantLen  int
		wantType []string
	}{
		{
			name:     "equal files",
			old:      "line1\nline2\nline3",
			new:      "line1\nline2\nline3",
			wantLen:  3,
			wantType: []string{"equal", "equal", "equal"},
		},
		{
			name:     "insert lines",
			old:      "line1\nline3",
			new:      "line1\nline2\nline3",
			wantLen:  3,
			wantType: []string{"equal", "insert", "equal"},
		},
		{
			name:     "delete lines",
			old:      "line1\nline2\nline3",
			new:      "line1\nline3",
			wantLen:  3,
			wantType: []string{"equal", "delete", "equal"},
		},
		{
			name:     "replace lines",
			old:      "line1\nline2\nline3",
			new:      "line1\nmodified\nline3",
			wantLen:  3,
			wantType: []string{"equal", "replace", "equal"},
		},
		{
			name:     "empty to content",
			old:      "",
			new:      "line1\nline2",
			wantLen:  2,
			wantType: []string{"insert", "insert"},
		},
		{
			name:     "content to empty",
			old:      "line1\nline2",
			new:      "",
			wantLen:  2,
			wantType: []string{"delete", "delete"},
		},
		{
			name:     "mixed changes",
			old:      "a\nb\nc\nd\ne",
			new:      "a\nx\nc\ny\ne",
			wantLen:  5,
			wantType: []string{"equal", "replace", "equal", "replace", "equal"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ComputeLineDiff(tt.old, tt.new)

			if len(got) != tt.wantLen {
				t.Errorf("ComputeLineDiff() length = %d, want %d", len(got), tt.wantLen)
			}

			for i, want := range tt.wantType {
				if i >= len(got) {
					break
				}
				if got[i]["type"] != want {
					t.Errorf("ComputeLineDiff()[%d] type = %s, want %s", i, got[i]["type"], want)
				}
			}
		})
	}
}

func TestComputeLineDiffCRLF(t *testing.T) {
	old := "line1\r\nline2\r\nline3"
	new := "line1\nline2\nline3"

	got := ComputeLineDiff(old, new)

	if len(got) == 0 {
		t.Error("expected non-empty diff")
	}

	for _, item := range got {
		if item["type"] != "equal" {
			t.Errorf("expected equal for CRLF-normalized content, got %s", item["type"])
		}
	}
}

func TestComputeLineDiffMaxLines(t *testing.T) {
	var old, new strings.Builder
	for i := 0; i < 10000; i++ {
		old.WriteString("line\n")
	}

	for i := 0; i < 10000; i++ {
		new.WriteString("line\n")
	}

	got := ComputeLineDiff(old.String(), new.String())

	if len(got) > maxDiffLines {
		t.Errorf("diff should be limited to %d lines, got %d", maxDiffLines, len(got))
	}
}
func TestDiffInsertAtBeginning(t *testing.T) {
	old := "line1\nline2\nline3"
	new := "new1\nnew2\nline1\nline2\nline3"

	got := ComputeLineDiff(old, new)

	want := []string{"insert", "insert", "equal", "equal", "equal"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i]["type"] != w {
			t.Fatalf("index %d type = %s, want %s (full: %+v)", i, got[i]["type"], w, got)
		}
	}
	if got[0]["value"] != "new1" || got[1]["value"] != "new2" {
		t.Fatalf("inserted values = %q, %q; want new1,new2", got[0]["value"], got[1]["value"])
	}
	// Ensure the rest of the file is NOT marked as replace.
	for i := 2; i < len(got); i++ {
		if got[i]["type"] == "replace" {
			t.Fatalf("index %d unexpectedly marked as replace: %+v", i, got)
		}
	}
}

func TestDiffInsertAtEnd(t *testing.T) {
	old := "line1\nline2\nline3"
	new := "line1\nline2\nline3\nnew4\nnew5"

	got := ComputeLineDiff(old, new)

	want := []string{"equal", "equal", "equal", "insert", "insert"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i]["type"] != w {
			t.Fatalf("index %d type = %s, want %s (full: %+v)", i, got[i]["type"], w, got)
		}
	}
	if got[3]["value"] != "new4" || got[4]["value"] != "new5" {
		t.Fatalf("inserted values at end = %q, %q; want new4,new5", got[3]["value"], got[4]["value"])
	}
}

func TestDiffDeleteAtBeginning(t *testing.T) {
	old := "old1\nold2\nline1\nline2\nline3"
	new := "line1\nline2\nline3"

	got := ComputeLineDiff(old, new)

	want := []string{"delete", "delete", "equal", "equal", "equal"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i]["type"] != w {
			t.Fatalf("index %d type = %s, want %s (full: %+v)", i, got[i]["type"], w, got)
		}
	}
	if got[0]["value"] != "old1" || got[1]["value"] != "old2" {
		t.Fatalf("deleted values = %q, %q; want old1,old2", got[0]["value"], got[1]["value"])
	}
}

func TestDiffMixedInsertDelete(t *testing.T) {
	old := "a\nb\nc\nd"
	new := "a\nx\nc\nd\ne"

	got := ComputeLineDiff(old, new)

	// Minimal: delete/replace b->x at position 1, keep c,d equal, insert e at end.
	// Accept either replace(b,x) or delete(b)+insert(x) coalesced as replace.
	if len(got) == 0 {
		t.Fatal("expected non-empty diff")
	}
	// Verify anchors and end.
	if got[0]["type"] != "equal" || got[0]["value"] != "a" {
		t.Fatalf("first op = %+v, want equal a", got[0])
	}
	last := got[len(got)-1]
	if last["type"] != "insert" || last["value"] != "e" {
		t.Fatalf("last op = %+v, want insert e (full: %+v)", last, got)
	}
	// Must contain an insert of 'e' and no spurious replace of c or d.
	for _, op := range got {
		if op["type"] == "replace" && (op["value"] == "c" || op["value"] == "d") {
			t.Fatalf("c/d should not be replaced: %+v", got)
		}
	}
	// Ensure c and d appear as equals.
	equalCD := 0
	for _, op := range got {
		if op["type"] == "equal" && (op["value"] == "c" || op["value"] == "d") {
			equalCD++
		}
	}
	if equalCD != 2 {
		t.Fatalf("expected c and d to remain equal, got %d equal(c/d) in %+v", equalCD, got)
	}
	// Total edit distance should be minimal: 2 edits (one replace/delete+insert at b, one insert e) => 5 ops.
	if len(got) != 5 {
		t.Fatalf("len = %d, want 5 minimal ops: %+v", len(got), got)
	}
}

func TestDiffIdentical(t *testing.T) {
	old := "line1\nline2\nline3"
	new := "line1\nline2\nline3"

	got := ComputeLineDiff(old, new)

	if len(got) != 3 {
		t.Fatalf("len = %d, want 3: %+v", len(got), got)
	}
	for i, op := range got {
		if op["type"] != "equal" {
			t.Fatalf("index %d type = %s, want equal (full: %+v)", i, op["type"], got)
		}
	}
}

func TestDiffEmptyOld(t *testing.T) {
	old := ""
	new := "line1\nline2"

	got := ComputeLineDiff(old, new)

	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(got), got)
	}
	for i, op := range got {
		if op["type"] != "insert" {
			t.Fatalf("index %d type = %s, want insert (full: %+v)", i, op["type"], got)
		}
	}
	if got[0]["value"] != "line1" || got[1]["value"] != "line2" {
		t.Fatalf("values = %q,%q want line1,line2", got[0]["value"], got[1]["value"])
	}
}

func TestDiffEmptyNew(t *testing.T) {
	old := "line1\nline2"
	new := ""

	got := ComputeLineDiff(old, new)

	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(got), got)
	}
	for i, op := range got {
		if op["type"] != "delete" {
			t.Fatalf("index %d type = %s, want delete (full: %+v)", i, op["type"], got)
		}
	}
	if got[0]["value"] != "line1" || got[1]["value"] != "line2" {
		t.Fatalf("values = %q,%q want line1,line2", got[0]["value"], got[1]["value"])
	}
}

func TestDiffMaxLines(t *testing.T) {
	var oldBuilder, newBuilder strings.Builder
	for i := 0; i < 10000; i++ {
		oldBuilder.WriteString("line\n")
		newBuilder.WriteString("line\n")
	}

	got := ComputeLineDiff(oldBuilder.String(), newBuilder.String())

	if len(got) > maxDiffLines {
		t.Fatalf("diff should be limited to %d lines, got %d", maxDiffLines, len(got))
	}
}
