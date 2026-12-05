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