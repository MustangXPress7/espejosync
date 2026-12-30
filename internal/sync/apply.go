package sync

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
)

// ResolvePath canonicalizes the root and target, ensuring the target
// resolves to a path within the canonical root. Returns the resolved
// absolute target path and the relative path from the canonical root.
// Fail-closed: any error during resolution causes the operation to be rejected.
func ResolvePath(root, targetRel string) (absTarget, relPath string, err error) {
	// 1. Canonicalize the root via EvalSymlinks
	canonRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", fmt.Errorf("resolve root: %w", err)
	}

	// 2. Build absolute target path
	absTarget = filepath.Join(canonRoot, filepath.FromSlash(targetRel))

	// 3. Walk to nearest existing ancestor
	existingAncestor := absTarget
	for {
		_, err := os.Stat(existingAncestor)
		if err == nil {
			break // found existing ancestor
		}
		if !os.IsNotExist(err) {
			return "", "", fmt.Errorf("stat ancestor %q: %w", existingAncestor, err)
		}
		parent := filepath.Dir(existingAncestor)
		if parent == existingAncestor {
			return "", "", errors.New("resolve path: reached filesystem root without finding existing ancestor")
		}
		existingAncestor = parent
	}

	// 4. Canonicalize the existing ancestor
	canonAncestor, err := filepath.EvalSymlinks(existingAncestor)
	if err != nil {
		return "", "", fmt.Errorf("resolve ancestor: %w", err)
	}

	// 5. Rejoin the missing suffix (the part that didn't exist)
	suffix, err := filepath.Rel(existingAncestor, absTarget)
	if err != nil {
		return "", "", fmt.Errorf("compute suffix: %w", err)
	}
	absTarget = filepath.Join(canonAncestor, suffix)

	// 6. Compare with canonical root using filepath.Rel
	relPath, err = filepath.Rel(canonRoot, absTarget)
	if err != nil {
		return "", "", fmt.Errorf("rel to root: %w", err)
	}

	// 7. Fail-closed: ensure target is under root (no ".." escape)
	if relPath == ".." || (len(relPath) >= 3 && relPath[:3] == ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("path escapes root: %s", targetRel)
	}

	return absTarget, relPath, nil
}

// OpenRoot opens the canonical root directory as an os.Root for scoped operations.
func OpenRoot(root string) (*os.Root, error) {
	canonRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("open root: %w", err)
	}
	return os.OpenRoot(canonRoot)
}

// VerifyHandleIdentity performs a post-open identity check to ensure
// the opened file handle resolves to the expected path under the root.
// On Windows, uses GetFinalPathNameByHandleW. On Unix, uses os.SameFile.
func VerifyHandleIdentity(root *os.Root, f *os.File, rootPath, relPath string) bool {
	canonRoot, err := filepath.EvalSymlinks(rootPath)
	if err != nil {
		return false
	}
	expectedPath := filepath.Join(canonRoot, relPath)

	if runtime.GOOS == "windows" {
		return verifyHandleIdentityPlatform(f, expectedPath)
	}
	return verifyHandleIdentityUnix(f, expectedPath)
}

// verifyHandleIdentityUnix uses os.SameFile to compare the opened file
// with the expected path resolved from the root.
func verifyHandleIdentityUnix(f *os.File, expectedPath string) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	expectedFi, err := os.Stat(expectedPath)
	if err != nil {
		return false
	}
	return os.SameFile(fi, expectedFi)
}

// Op is a single file operation produced by ComputeDelta.
type Op struct {
	Type       string `json:"type"`                  // "upload" | "delete" | "move"
	Path       string `json:"path"`                  // destination relative path (slash)
	TargetPath string `json:"target_path,omitempty"` // for move: original path
	Size       int64  `json:"size,omitempty"`
}

// opTypeRank groups ops into the order they must be applied in: move, then
// upload, then delete. A move is its own group and is never folded in with the
// creates; that distinction is the fix, not a detail.
func opTypeRank(typ string) int {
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

// sortOps returns the op list in a strict total order: type group first
// (move, upload, delete), then destination path, then source path.
//
// The order is load-bearing, not cosmetic. ApplyDelta implements a move as
// "copy the new path, then remove the old path", and a move's old path can be
// the same string as another op's destination. If "upload a.txt" runs before
// "move b.txt <- a.txt", the move's removal step deletes the bytes the upload
// just wrote and the newer content is gone. Running moves first means every
// move removes a path that still holds the old bytes, and every upload that
// follows writes into a path nothing later removes. The inverse order (creates
// before deletes) is what makes a rename that recreates its old path lose data.
//
// Both ComputeDelta and ApplyDelta call it: the caller's op list and the
// applier's op list are built independently, and a caller that hand-builds the
// slice in the wrong order (the pull path does) must be protected as well. The
// call sites are outside the write loop on purpose â€” ordering is a property of
// the whole batch, not of each op.
//
// It returns a sorted copy so the caller's slice is never mutated.
func sortOps(ops []Op) []Op {
	ordered := make([]Op, len(ops))
	copy(ordered, ops)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if ra, rb := opTypeRank(a.Type), opTypeRank(b.Type); ra != rb {
			return ra < rb
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.TargetPath < b.TargetPath
	})
	return ordered
}

// ComputeDelta compares a local manifest against the last known remote
// manifest and returns the operations needed to bring the remote tree to
// match the local one. Paths are relative slash paths.
func ComputeDelta(local, remote Manifest) []Op {
	var ops []Op

	contentToPath := map[string]string{}
	for path, fm := range remote {
		contentToPath[fm.Hash+":"+fmt.Sprint(fm.Size)] = path
	}
	claimedMoves := map[string]bool{}

	for path, fm := range local {
		if old, ok := remote[path]; ok && old.Hash == fm.Hash && old.Size == fm.Size {
			continue
		}
		if _, ok := remote[path]; ok {
			// Same path exists but content differs.
			ops = append(ops, Op{Type: "upload", Path: path, Size: fm.Size})
			continue
		}
		// New path: could be a rename of an existing remote file.
		if src, ok := contentToPath[fm.Hash+":"+fmt.Sprint(fm.Size)]; ok && src != path && !claimedMoves[src] {
			ops = append(ops, Op{Type: "move", Path: path, TargetPath: src, Size: fm.Size})
			claimedMoves[src] = true
		} else {
			ops = append(ops, Op{Type: "upload", Path: path, Size: fm.Size})
		}
	}

	for path := range remote {
		if _, stillLocal := local[path]; stillLocal {
			continue
		}
		if claimedMoves[path] {
			continue
		}
		// Skip paths that were moved away (their new path is an upload of the
		// same content, handled above; the old entry is simply gone).
		ops = append(ops, Op{Type: "delete", Path: path})
	}

	return sortOps(ops)
}

// ApplyDelta applies ops to root using files staged under sourceDir (relative
// slash paths). Upload and move ops copy the staged file into root; delete
// ops park the target in the project trash instead of destroying it.
//
// The op list is ordered on entry, not assumed to arrive in order.
func ApplyDelta(root, sourceDir string, ops []Op) error {
	_, err := applyDeltaTracked(root, sourceDir, ops)
	return err
}

// ApplyDeltaWithTrash is ApplyDelta plus the list of files the delete branch
// preserved. An owner delete must never be the last word on a collaborator's
// bytes: the file moves to <root>/.espejosync/trash and the caller registers
// each entry so the Papelera can offer it back inside the retention window.
//
// A delete op for a path that is already gone yields no entry â€” the op is
// satisfied and there is nothing to restore.
func ApplyDeltaWithTrash(root, sourceDir string, ops []Op) ([]TrashedFile, error) {
	_, trashed, err := applyDeltaFull(root, sourceDir, ops)
	return trashed, err
}

// applyDeltaTracked is ApplyDelta plus the content-location bookkeeping the
// post-write audit runs over. contentLocation mirrors, on the applying side,
// the contentToPath lookup ComputeDelta built the batch from: for every
// content relocation the batch performs it records where that content is
// supposed to live once the write loop finishes (move: TargetPath -> Path,
// upload: staged Path -> Path). Op carries no hash, so the content's origin
// path is the bookkeeping key â€” the audit guarantees no entry survives
// pointing at a path with no file on disk.
func applyDeltaTracked(root, sourceDir string, ops []Op) (map[string]string, error) {
	contentLocation, _, err := applyDeltaFull(root, sourceDir, ops)
	return contentLocation, err
}

// applyDeltaFull is the single write loop: it produces both the content-location
// bookkeeping the post-write audit runs over and the list of files the delete
// branch preserved in the trash.
func applyDeltaFull(root, sourceDir string, ops []Op) (map[string]string, []TrashedFile, error) {
	contentLocation := map[string]string{}
	var trashed []TrashedFile
	for _, op := range sortOps(ops) {
		switch op.Type {
		case "upload":
			if err := copyStaged(sourceDir, root, op.Path); err != nil {
				return nil, trashed, fmt.Errorf("upload %s: %w", op.Path, err)
			}
			contentLocation[op.Path] = op.Path
		case "move":
			if err := copyStaged(sourceDir, root, op.Path); err != nil {
				return nil, trashed, fmt.Errorf("move-in %s: %w", op.Path, err)
			}
			if err := removeSafe(root, op.TargetPath); err != nil {
				return nil, trashed, fmt.Errorf("move-out %s: %w", op.TargetPath, err)
			}
			contentLocation[op.TargetPath] = op.Path
		case "delete":
			tf, err := TrashFile(root, op.Path)
			if err != nil {
				return nil, trashed, fmt.Errorf("delete %s: %w", op.Path, err)
			}
			if tf != nil {
				trashed = append(trashed, *tf)
			}
		}
	}

	// Post-write audit: the bookkeeping must never claim content lives at a
	// path the batch did not leave a file at. A hand-built op list (the pull
	// path builds one) can delete a path another op just wrote into â€” the
	// entry then describes content that is no longer on disk, which is
	// exactly the "partial path in the local maps that was never written"
	// this package must not leave behind. Drop the stale entry and continue
	// rather than failing the whole apply: the write loop already committed
	// everything it could, and the audited map is the report of what the
	// batch actually delivered.
	for from, to := range contentLocation {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(to))); err != nil {
			delete(contentLocation, from)
		}
	}
	return contentLocation, trashed, nil
}

// copyStaged copies sourceDir/rel into root/rel, creating parent dirs.
// Uses pathguard for canonical root boundary and post-open identity verification.
func copyStaged(sourceDir, root, rel string) error {
	// Validate source path
	_, srcRelPath, err := ResolvePath(sourceDir, rel)
	if err != nil {
		return fmt.Errorf("resolve source path: %w", err)
	}

	// Validate destination path
	_, dstRelPath, err := ResolvePath(root, rel)
	if err != nil {
		return fmt.Errorf("resolve dest path: %w", err)
	}

	srcRoot, err := OpenRoot(sourceDir)
	if err != nil {
		return fmt.Errorf("open source root: %w", err)
	}
	defer srcRoot.Close()

	dstRoot, err := OpenRoot(root)
	if err != nil {
		return fmt.Errorf("open dest root: %w", err)
	}
	defer dstRoot.Close()

	// Open source through source root
	in, err := srcRoot.OpenFile(srcRelPath, os.O_RDONLY, 0)
	if err != nil {
		return err
	}
	defer in.Close()

	// Create parent directories in destination
	if err := dstRoot.MkdirAll(filepath.Dir(dstRelPath), 0o755); err != nil {
		return err
	}

	// Open destination through dest root
	out, err := dstRoot.OpenFile(dstRelPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}

	// Post-open identity verification for critical write
	if !VerifyHandleIdentity(dstRoot, out, root, dstRelPath) {
		out.Close()
		return fmt.Errorf("post-open identity mismatch")
	}

	if _, err := CopyLarge(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// removeSafe deletes a file (not a dir) inside root and prunes empty parents.
// Uses pathguard for canonical root boundary.
func removeSafe(root, rel string) error {
	rootHandle, err := OpenRoot(root)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer rootHandle.Close()

	_, targetRelPath, err := ResolvePath(root, rel)
	if err != nil {
		return err
	}

	absTarget, err := filepath.EvalSymlinks(filepath.Join(root, targetRelPath))
	if err != nil {
		return err
	}

	if _, err := os.Stat(absTarget); os.IsNotExist(err) {
		return nil
	}

	if err := rootHandle.Remove(targetRelPath); err != nil {
		return err
	}

	pruneEmptyParents(root, targetRelPath)
	return nil
}

// pruneEmptyParents walks up from a removed file's directory and drops the
// directories the removal left empty, stopping at the project root.
func pruneEmptyParents(root, relPath string) {
	dir := filepath.Dir(relPath)
	for dir != "." && dir != "" {
		absDir := filepath.Join(root, dir)
		entries, err := os.ReadDir(absDir)
		if err != nil {
			break
		}
		if len(entries) > 0 {
			break
		}
		if err := os.Remove(absDir); err != nil {
			break
		}
		dir = filepath.Dir(dir)
	}
}

