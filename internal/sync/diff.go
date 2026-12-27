package sync

import (
	"strings"
)

const maxDiffLines = 5000

func ComputeLineDiff(old, new string) []map[string]string {
	oldLines := normalizeLines(old)
	newLines := normalizeLines(new)

	if len(oldLines) == 0 && len(newLines) == 0 {
		return nil
	}

	return diffLines(oldLines, newLines)
}

func normalizeLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimRight(s, "\n")

	if s == "" {
		return nil
	}

	return strings.Split(s, "\n")
}

type diffOp struct {
	kind  string // "equal", "insert", "delete"
	value string
}

func diffLines(old, new []string) []map[string]string {
	if len(old) == 0 {
		result := make([]map[string]string, 0, min(len(new), maxDiffLines))
		for i, line := range new {
			if i >= maxDiffLines {
				break
			}
			result = append(result, map[string]string{"type": "insert", "value": line})
		}
		return result
	}

	if len(new) == 0 {
		result := make([]map[string]string, 0, min(len(old), maxDiffLines))
		for i, line := range old {
			if i >= maxDiffLines {
				break
			}
			result = append(result, map[string]string{"type": "delete", "value": line})
		}
		return result
	}

	ops := myersScript(old, new)
	ops = coalesceReplace(ops)

	result := make([]map[string]string, 0, min(len(ops), maxDiffLines))
	for i, op := range ops {
		if i >= maxDiffLines {
			break
		}
		result = append(result, map[string]string{"type": op.kind, "value": op.value})
	}
	return result
}

// myersScript computes the shortest edit script between old and new using
// the Myers O((N+M)D) diff algorithm and returns equal/insert/delete ops.
func myersScript(old, new []string) []diffOp {
	n, m := len(old), len(new)
	max := n + m
	if max == 0 {
		return nil
	}

	offset := max
	v := make([]int, 2*max+1)
	// trace holds a copy of v after each d iteration for backtracking.
	trace := make([][]int, 0, max+1)

	found := false
	finalD := 0
	for d := 0; d <= max; d++ {
		vc := make([]int, len(v))
		copy(vc, v)
		trace = append(trace, vc)

		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				// Move down: insert from new.
				x = v[offset+k+1]
			} else {
				// Move right: delete from old.
				x = v[offset+k-1] + 1
			}
			y := x - k
			// Follow diagonal (equal lines).
			for x < n && y < m && old[x] == new[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				found = true
				finalD = d
				break
			}
		}
		if found {
			break
		}
	}

	if !found {
		return fallbackScript(old, new)
	}
	return backtrack(trace, old, new, offset, finalD)
}

func backtrack(trace [][]int, old, new []string, offset, d int) []diffOp {
	x, y := len(old), len(new)
	rev := make([]diffOp, 0, len(old)+len(new))

	for step := d; step > 0; step-- {
		vPrev := trace[step]
		k := x - y

		var prevK int
		if k == -step || (k != step && vPrev[offset+k-1] < vPrev[offset+k+1]) {
			prevK = k + 1 // came down (insert)
		} else {
			prevK = k - 1 // came right (delete)
		}

		prevX := vPrev[offset+prevK]
		prevY := prevX - prevK

		// Midpoint after the single edit step (before snake).
		var xMid, yMid int
		if prevK == k+1 {
			// Down: (prevX, prevY) -> (prevX, prevY+1)
			xMid = prevX
			yMid = prevY + 1
		} else {
			// Right: (prevX, prevY) -> (prevX+1, prevY)
			xMid = prevX + 1
			yMid = prevY
		}

		// Snake (equals) from (xMid,yMid) to (x,y), emit in reverse.
		for x > xMid && y > yMid {
			x--
			y--
			rev = append(rev, diffOp{kind: "equal", value: old[x]})
		}

		// The edit step.
		if prevK == k+1 {
			// Insert: (prevX, prevY) -> (prevX, prevY+1)
			y = prevY + 1
			y--
			rev = append(rev, diffOp{kind: "insert", value: new[y]})
			x = prevX
			y = prevY
		} else {
			// Delete: (prevX, prevY) -> (prevX+1, prevY)
			x = prevX + 1
			x--
			rev = append(rev, diffOp{kind: "delete", value: old[x]})
			x = prevX
			y = prevY
		}
	}

	// Remaining diagonal from (0,0) to (x,y).
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, diffOp{kind: "equal", value: old[x]})
	}
	// If one side remains at d==0 (shouldn't happen when step==0 handled), drain.
	for x > 0 {
		x--
		rev = append(rev, diffOp{kind: "delete", value: old[x]})
	}
	for y > 0 {
		y--
		rev = append(rev, diffOp{kind: "insert", value: new[y]})
	}

	// Reverse.
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// coalesceReplace merges adjacent delete/insert runs into replace operations
// to preserve the existing diff output shape (equal/insert/delete/replace).
func coalesceReplace(ops []diffOp) []diffOp {
	if len(ops) == 0 {
		return ops
	}
	out := make([]diffOp, 0, len(ops))
	for i := 0; i < len(ops); {
		if ops[i].kind != "delete" && ops[i].kind != "insert" {
			out = append(out, ops[i])
			i++
			continue
		}
		// Collect a contiguous run of deletes and/or inserts.
		var deletes, inserts []diffOp
		for i < len(ops) && (ops[i].kind == "delete" || ops[i].kind == "insert") {
			if ops[i].kind == "delete" {
				deletes = append(deletes, ops[i])
			} else {
				inserts = append(inserts, ops[i])
			}
			i++
		}
		// Pair up as replaces.
		n := len(deletes)
		if len(inserts) < n {
			n = len(inserts)
		}
		for k := 0; k < n; k++ {
			out = append(out, diffOp{kind: "replace", value: deletes[k].value})
		}
		for k := n; k < len(deletes); k++ {
			out = append(out, deletes[k])
		}
		for k := n; k < len(inserts); k++ {
			out = append(out, inserts[k])
		}
	}
	return out
}

func fallbackScript(old, new []string) []diffOp {
	ops := make([]diffOp, 0, len(old)+len(new))
	n := len(old)
	if len(new) < n {
		n = len(new)
	}
	for i := 0; i < n; i++ {
		ops = append(ops, diffOp{kind: "replace", value: old[i]})
	}
	for i := n; i < len(old); i++ {
		ops = append(ops, diffOp{kind: "delete", value: old[i]})
	}
	for i := n; i < len(new); i++ {
		ops = append(ops, diffOp{kind: "insert", value: new[i]})
	}
	return ops
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
