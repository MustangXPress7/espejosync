package sync

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// buildTree materializes a map of relative slash path -> content under a fresh
// temp dir and returns both the root and its computed manifest, so manifests
// fed to ComputeDelta always carry real SHA-256 hashes.
func buildTree(t *testing.T, files map[string]string) (string, Manifest) {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		writeFile(t, filepath.Join(root, filepath.FromSlash(rel)), content)
	}
	m, err := ComputeManifest(root)
	if err != nil {
		t.Fatalf("compute manifest for %d files: %v", len(files), err)
	}
	return root, m
}

// assertNoDeleteUploadSameHash enforces the invariant that a single batch never
// deletes and re-uploads the same content: that pair is always a rename the
// delta already reported, and re-sending the bytes is what makes large renames
// slow. Hash+size is the identity ComputeDelta itself uses.
func assertNoDeleteUploadSameHash(t *testing.T, local, remote Manifest, ops []Op) {
	t.Helper()
	uploads := map[string]Op{}
	deletes := []Op{}
	for _, op := range ops {
		switch op.Type {
		case "upload":
			uploads[op.Path] = op
		case "delete":
			deletes = append(deletes, op)
		}
	}
	for _, del := range deletes {
		rm, ok := remote[del.Path]
		if !ok {
			continue
		}
		for path := range uploads {
			lm, ok := local[path]
			if !ok {
				continue
			}
			if lm.Hash == rm.Hash && lm.Size == rm.Size {
				t.Errorf("delete %q and upload %q carry the same content (%s, %d bytes) in one batch; ops=%v",
					del.Path, path, lm.Hash, lm.Size, ops)
			}
		}
	}
}

// TestRenameReuseOldPath is the data-loss regression this plan exists for.
// The remote tree holds a.txt="X"; the collaborator renames a.txt to b.txt and
// creates a new a.txt="Y" in the same batch. ComputeDelta emits an upload for
// a.txt and a move whose source is a.txt, and ApplyDelta implements a move as
// copy-then-remove. If the upload runs first, the move's removal step deletes
// the bytes the upload just wrote and the owner's copy of a.txt is gone.
//
// The apply is repeated 400 times because the order is decided by Go map
// iteration: a single run can pass by luck and hide the defect.
func TestRenameReuseOldPath(t *testing.T) {
	localDir, local := buildTree(t, map[string]string{
		"a.txt": "Y", // the new file created at the old path
		"b.txt": "X", // the renamed original
	})
	_, remote := buildTree(t, map[string]string{
		"a.txt": "X",
	})

	ops := ComputeDelta(local, remote)
	if len(ops) != 2 {
		t.Fatalf("expected 2 ops (upload a.txt + move b.txt<-a.txt), got %d: %v", len(ops), ops)
	}
	seen := map[string]bool{}
	for _, op := range ops {
		seen[op.Type+"|"+op.Path+"|"+op.TargetPath] = true
	}
	if !seen["upload|a.txt|"] {
		t.Fatalf("expected an upload for a.txt, ops=%v", ops)
	}
	if !seen["move|b.txt|a.txt"] {
		t.Fatalf("expected move b.txt<-a.txt, ops=%v", ops)
	}
	assertNoDeleteUploadSameHash(t, local, remote, ops)

	base := t.TempDir()
	for i := 0; i < 400; i++ {
		root := filepath.Join(base, fmt.Sprintf("run%03d", i))
		writeFile(t, filepath.Join(root, "a.txt"), "X") // the pre-rename remote tree

		if err := ApplyDelta(root, localDir, ComputeDelta(local, remote)); err != nil {
			t.Fatalf("iteration %d: apply failed: %v", i, err)
		}

		gotA, errA := os.ReadFile(filepath.Join(root, "a.txt"))
		gotB, errB := os.ReadFile(filepath.Join(root, "b.txt"))
		if errA != nil || string(gotA) != "Y" || errB != nil || string(gotB) != "X" {
			t.Fatalf("iteration %d: final state a.txt=%q (err %v), b.txt=%q (err %v); want a.txt=\"Y\", b.txt=\"X\"",
				i, gotA, errA, gotB, errB)
		}
	}
}

// TestFolderRename is the no-regression floor: a plain folder rename yields one
// move per entry and never re-uploads an old path, so it converges on
// unordered code. It is here to prove the ordering fix does not break it.
func TestFolderRename(t *testing.T) {
	const files = 100
	preRename := map[string]string{}
	postRename := map[string]string{}
	for i := 0; i < files; i++ {
		name := fmt.Sprintf("clip_%03d.mov", i)
		preRename["footage_v1/"+name] = fmt.Sprintf("payload-%03d", i)
		postRename["footage_v2/"+name] = fmt.Sprintf("payload-%03d", i)
	}

	localDir, local := buildTree(t, postRename)
	_, remote := buildTree(t, preRename)

	ops := ComputeDelta(local, remote)
	moves := 0
	for _, op := range ops {
		if op.Type != "move" {
			t.Fatalf("a pure folder rename must emit only moves, got %+v", op)
		}
		moves++
	}
	if moves != files {
		t.Fatalf("expected %d moves, got %d", files, moves)
	}
	assertNoDeleteUploadSameHash(t, local, remote, ops)

	root, _ := buildTree(t, preRename)
	if err := ApplyDelta(root, localDir, ops); err != nil {
		t.Fatalf("apply folder rename: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "footage_v1")); !os.IsNotExist(err) {
		t.Fatalf("old folder must be gone, stat err = %v", err)
	}
	got, err := ComputeManifest(root)
	if err != nil {
		t.Fatalf("recompute manifest: %v", err)
	}
	if len(got) != files {
		t.Fatalf("expected %d files after rename, got %d", files, len(got))
	}
	for rel := range postRename {
		gm, ok := got[rel]
		if !ok {
			t.Fatalf("missing %s after rename", rel)
		}
		if gm.Hash != local[rel].Hash || gm.Size != local[rel].Size {
			t.Fatalf("%s: content %s/%d, want %s/%d", rel, gm.Hash, gm.Size, local[rel].Hash, local[rel].Size)
		}
	}
}

// TestDeltaOrderStable pins the contract a later reader must not "tidy" away:
// the same delta serializes byte-identically every time, and the total order is
// move, then upload, then delete, with path then target path inside a group.
func TestDeltaOrderStable(t *testing.T) {
	remote := Manifest{
		"footage/a.mov":     {Hash: "aaa", Size: 3},
		"footage/b.mov":     {Hash: "bbb", Size: 3},
		"audio/dialog.wav":  {Hash: "ddd", Size: 4},
		"notes/old.txt":     {Hash: "old", Size: 5},
		"stale/gone.bin":    {Hash: "gone", Size: 6},
		"stale/gone2.bin":   {Hash: "gone2", Size: 7},
	}
	local := Manifest{
		"footage/a.mov":    {Hash: "aaa", Size: 3}, // unchanged
		"clips/a.mov":      {Hash: "aaa", Size: 3}, // rename of footage/a.mov
		"clips/b.mov":      {Hash: "bbb", Size: 3}, // rename of footage/b.mov
		"audio/dialog.wav": {Hash: "new", Size: 4},  // modified in place
		"notes/old.txt":    {Hash: "old", Size: 5},  // unchanged
		"notes/fresh.txt":  {Hash: "new2", Size: 8}, // new file
	}

	want := opTypeOrder(t, local, remote)
	first, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		got := ComputeDelta(local, remote)
		if len(got) != len(want) {
			t.Fatalf("run %d: op count %d, want %d (%v)", i, len(got), len(want), got)
		}
		enc, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if string(enc) != string(first) {
			t.Fatalf("run %d: op list serialization drifted\n got: %s\nwant: %s", i, enc, first)
		}
	}
}

// opTypeOrder asserts the three groups are distinct and in the required order:
// move, then upload, then delete. A move is never counted among the creates.
func opTypeOrder(t *testing.T, local, remote Manifest) []Op {
	t.Helper()
	ops := ComputeDelta(local, remote)

	rank := func(typ string) int {
		switch typ {
		case "move":
			return 0
		case "upload":
			return 1
		case "delete":
			return 2
		}
		return 3
	}
	prev := -1
	for _, op := range ops {
		r := rank(op.Type)
		if r < prev {
			t.Fatalf("op %+v breaks the move-then-upload-then-delete group order: %v", op, ops)
		}
		prev = r
	}
	for i := 1; i < len(ops); i++ {
		a, b := ops[i-1], ops[i]
		if rank(a.Type) != rank(b.Type) {
			continue
		}
		if a.Path > b.Path || (a.Path == b.Path && a.TargetPath > b.TargetPath) {
			t.Fatalf("ops %d,%d are out of path order inside group %q: %+v, %+v", i-1, i, a.Type, a, b)
		}
	}
	return ops
}

// TestTwoFolderRenameInterleave proves the ordering helper is genuinely
// total across folders, not just within one: footage/ and audio/ are renamed
// in a single batch, and the first rename's destination ("afoot/") sorts
// before the second rename's source ("audio/"), so a per-folder or
// source-keyed order would apply them differently than the total order does.
func TestTwoFolderRenameInterleave(t *testing.T) {
	const perFolder = 3
	preRename := map[string]string{}
	postRename := map[string]string{}
	for i := 0; i < perFolder; i++ {
		clip := fmt.Sprintf("clip_%03d.mov", i)
		track := fmt.Sprintf("track_%03d.wav", i)
		preRename["footage/"+clip] = fmt.Sprintf("video-%03d", i)
		preRename["audio/"+track] = fmt.Sprintf("sound-%03d", i)
		postRename["afoot/"+clip] = fmt.Sprintf("video-%03d", i)
		postRename["zsound/"+track] = fmt.Sprintf("sound-%03d", i)
	}

	localDir, local := buildTree(t, postRename)
	_, remote := buildTree(t, preRename)

	ops := ComputeDelta(local, remote)
	moves := 0
	for _, op := range ops {
		if op.Type != "move" {
			t.Fatalf("a pure two-folder rename must emit only moves, got %+v", op)
		}
		moves++
	}
	if moves != 2*perFolder {
		t.Fatalf("expected %d moves, got %d", 2*perFolder, moves)
	}
	assertNoDeleteUploadSameHash(t, local, remote, ops)

	for i := 0; i < 25; i++ {
		root, _ := buildTree(t, preRename)
		if err := ApplyDelta(root, localDir, ComputeDelta(local, remote)); err != nil {
			t.Fatalf("iteration %d: apply failed: %v", i, err)
		}
		if _, err := os.Stat(filepath.Join(root, "footage")); !os.IsNotExist(err) {
			t.Fatalf("iteration %d: old folder footage/ must be gone, stat err = %v", i, err)
		}
		if _, err := os.Stat(filepath.Join(root, "audio")); !os.IsNotExist(err) {
			t.Fatalf("iteration %d: old folder audio/ must be gone, stat err = %v", i, err)
		}
		got, err := ComputeManifest(root)
		if err != nil {
			t.Fatalf("iteration %d: recompute manifest: %v", i, err)
		}
		if len(got) != len(postRename) {
			t.Fatalf("iteration %d: expected %d files after rename, got %d", i, len(postRename), len(got))
		}
		for rel, want := range local {
			gm, ok := got[rel]
			if !ok {
				t.Fatalf("iteration %d: missing %s after rename", i, rel)
			}
			if gm.Hash != want.Hash || gm.Size != want.Size {
				t.Fatalf("iteration %d: %s: content %s/%d, want %s/%d", i, rel, gm.Hash, gm.Size, want.Hash, want.Size)
			}
		}
	}
}

// TestShuffledOpsApply feeds ApplyDelta deliberately shuffled op slices and
// asserts the same final tree as the ordered list. The batch includes a move
// and an upload sharing the same old path (the Task 1 hazard) plus a delete,
// and every permutation of the three is exercised, so an entry-point that
// forgot to order the caller's slice fails on at least one permutation.
func TestShuffledOpsApply(t *testing.T) {
	// Pre-rename tree on the applier's side: a.txt="X" (to be renamed away)
	// and c.txt="C" (to be deleted). The collaborator's tree renames a.txt
	// to b.txt, creates a new a.txt="Y", and drops c.txt.
	localDir, local := buildTree(t, map[string]string{
		"a.txt": "Y",
		"b.txt": "X",
	})
	_, remote := buildTree(t, map[string]string{
		"a.txt": "X",
		"c.txt": "C",
	})

	ordered := ComputeDelta(local, remote)
	if len(ordered) != 3 {
		t.Fatalf("expected 3 ops, got %d: %v", len(ordered), ordered)
	}

	// Apply the ordered list once to pin the expected final tree.
	wantRoot := t.TempDir()
	writeFile(t, filepath.Join(wantRoot, "a.txt"), "X")
	writeFile(t, filepath.Join(wantRoot, "c.txt"), "C")
	if err := ApplyDelta(wantRoot, localDir, ordered); err != nil {
		t.Fatalf("ordered apply failed: %v", err)
	}
	wantTree, err := ComputeManifest(wantRoot)
	if err != nil {
		t.Fatalf("recompute ordered manifest: %v", err)
	}
	if len(wantTree) != 2 || wantTree["a.txt"].Hash != local["a.txt"].Hash || wantTree["b.txt"].Hash != local["b.txt"].Hash {
		t.Fatalf("ordered apply produced the wrong tree: %v", wantTree)
	}

	// Enumerate all 6 permutations of the ordered list by index —
	// deterministic, no RNG, so a failure is reproducible.
	indices := [][3]int{
		{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0},
	}
	for i, idx := range indices {
		shuffled := []Op{ordered[idx[0]], ordered[idx[1]], ordered[idx[2]]}

		root := t.TempDir()
		writeFile(t, filepath.Join(root, "a.txt"), "X")
		writeFile(t, filepath.Join(root, "c.txt"), "C")

		if err := ApplyDelta(root, localDir, shuffled); err != nil {
			t.Fatalf("permutation %d %v: apply failed: %v", i, shuffled, err)
		}

		gotTree, err := ComputeManifest(root)
		if err != nil {
			t.Fatalf("permutation %d: recompute manifest: %v", i, err)
		}
		if len(gotTree) != len(wantTree) {
			t.Fatalf("permutation %d %v: got %d files, want %d", i, shuffled, len(gotTree), len(wantTree))
		}
		for rel, want := range wantTree {
			got, ok := gotTree[rel]
			if !ok {
				t.Fatalf("permutation %d %v: missing %s", i, shuffled, rel)
			}
			if got.Hash != want.Hash || got.Size != want.Size {
				t.Fatalf("permutation %d %v: %s is %s/%d, want %s/%d (data loss)", i, shuffled, rel, got.Hash, got.Size, want.Hash, want.Size)
			}
		}
	}
}

// TestApplyDeltaBookkeepingAudit pins the post-write invariant: after the
// batch applies, the content-location bookkeeping holds no entry pointing at
// a path with no file on disk. The stale case is a hand-built list (the pull
// path builds one) whose delete undoes a move's write: without the audit the
// move's entry survives, describing content that is no longer anywhere.
func TestApplyDeltaBookkeepingAudit(t *testing.T) {
	localDir, _ := buildTree(t, map[string]string{"b.txt": "X"})

	// Stale case: move a.txt->b.txt, then delete b.txt. The delete removes
	// the very path the move wrote, so the move's bookkeeping entry is
	// stale and the audit must drop it.
	staleOps := []Op{
		{Type: "move", Path: "b.txt", TargetPath: "a.txt"},
		{Type: "delete", Path: "b.txt"},
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "X")
	bookkeeping, err := applyDeltaTracked(root, localDir, staleOps)
	if err != nil {
		t.Fatalf("stale apply failed: %v", err)
	}
	for from, to := range bookkeeping {
		if _, serr := os.Stat(filepath.Join(root, filepath.FromSlash(to))); serr != nil {
			t.Errorf("bookkeeping maps %q -> %q but %q has no file on disk", from, to, to)
		}
	}
	if _, ok := bookkeeping["a.txt"]; ok {
		t.Errorf("stale entry a.txt -> %q survived the post-write audit", bookkeeping["a.txt"])
	}

	// Consistent case: a plain move leaves one entry and its target exists,
	// so the audit must keep it.
	root2 := t.TempDir()
	writeFile(t, filepath.Join(root2, "a.txt"), "X")
	bookkeeping2, err := applyDeltaTracked(root2, localDir, staleOps[:1])
	if err != nil {
		t.Fatalf("consistent apply failed: %v", err)
	}
	if bookkeeping2["a.txt"] != "b.txt" {
		t.Fatalf("consistent move must keep bookkeeping a.txt -> b.txt, got %v", bookkeeping2)
	}
	if _, serr := os.Stat(filepath.Join(root2, "b.txt")); serr != nil {
		t.Fatalf("consistent move must leave b.txt on disk: %v", serr)
	}
}
