package sync

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// TrashRoot is the per-project directory that parks a deleted file until the
// retention window expires. It lives inside .espejosync, which ComputeManifest
// already excludes, so a trashed file can never be re-uploaded as live content.
const TrashRoot = ".espejosync/trash"

// trashPathSegment is the marker a path must carry before a purge is allowed to
// unlink it. Rows in the trash table store an absolute path; without this check
// a corrupted row would turn the purge job into an arbitrary-file deleter.
const trashPathSegment = "/.espejosync/trash/"

// TrashedFile describes a file an apply batch preserved instead of deleting.
type TrashedFile struct {
	OriginalPath string // slash path relative to the project root
	TrashPath    string // slash path relative to the project root, under TrashRoot
	Size         int64
}

// IsTrashPath reports whether an absolute path lies inside a project trash.
// The purge job calls it before unlinking anything.
func IsTrashPath(abs string) bool {
	return strings.Contains(filepath.ToSlash(abs), trashPathSegment)
}

// uniqueTrashRel picks a destination inside the trash for originalRel that
// nothing occupies yet. Two deletions of the same path must not overwrite each
// other: the older entry is still inside its retention window and restorable.
// The paths it takes and returns are OS-native; callers convert at the edge.
func uniqueTrashRel(root, originalRel string) string {
	candidate := filepath.Join(TrashRoot, originalRel)
	_, err := os.Stat(filepath.Join(root, candidate))
	if os.IsNotExist(err) {
		return candidate
	}
	ext := filepath.Ext(originalRel)
	stem := strings.TrimSuffix(originalRel, ext)
	for i := 1; i < 10000; i++ {
		candidate = filepath.Join(TrashRoot, fmt.Sprintf("%s.%d%s", stem, i, ext))
		if _, err := os.Stat(filepath.Join(root, candidate)); os.IsNotExist(err) {
			return candidate
		}
	}
	return filepath.Join(TrashRoot, fmt.Sprintf("%s.%d%s", stem, os.Getpid(), ext))
}

// uniqueRestoreRel returns originalRel when nothing occupies it, or a sibling
// with a numeric suffix when it does. A restore must never overwrite content
// that arrived in the meantime.
func uniqueRestoreRel(root, originalRel string) string {
	_, err := os.Stat(filepath.Join(root, originalRel))
	if os.IsNotExist(err) {
		return originalRel
	}
	ext := filepath.Ext(originalRel)
	stem := strings.TrimSuffix(originalRel, ext)
	for i := 1; i < 10000; i++ {
		candidate := fmt.Sprintf("%s.%d%s", stem, i, ext)
		if _, err := os.Stat(filepath.Join(root, candidate)); os.IsNotExist(err) {
			return candidate
		}
	}
	return fmt.Sprintf("%s.%d%s", stem, os.Getpid(), ext)
}

// copyWithinRoot copies root/srcRel to root/dstRel through the root handle, so
// both ends stay inside the canonical project root.
func copyWithinRoot(root *os.Root, srcRel, dstRel string) error {
	in, err := root.OpenFile(srcRel, os.O_RDONLY, 0)
	if err != nil {
		return err
	}
	defer in.Close()

	if err := root.MkdirAll(filepath.Dir(dstRel), 0o755); err != nil {
		return err
	}
	out, err := root.OpenFile(dstRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := CopyLarge(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// moveWithinRoot moves srcRel to dstRel inside root, preferring a rename (same
// volume, no byte copy) and falling back to copy+remove when the rename is
// refused. srcRel is pruned from disk afterwards so empty parent directories do
// not linger in the tree.
func moveWithinRoot(root, srcRel, dstRel string) error {
	handle, err := OpenRoot(root)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer handle.Close()

	if err := handle.MkdirAll(filepath.Dir(dstRel), 0o755); err != nil {
		return err
	}
	if err := handle.Rename(srcRel, dstRel); err == nil {
		pruneEmptyParents(root, srcRel)
		return nil
	}
	if err := copyWithinRoot(handle, srcRel, dstRel); err != nil {
		return err
	}
	if err := handle.Remove(srcRel); err != nil {
		return err
	}
	pruneEmptyParents(root, srcRel)
	return nil
}

// TrashFile moves rel out of root and into the project's trash, preserving its
// bytes for the retention window. A nil result with a nil error means the file
// was already absent, which satisfies the delete op without leaving an entry.
func TrashFile(root, rel string) (*TrashedFile, error) {
	absTarget, relPath, err := ResolvePath(root, rel)
	if err != nil {
		return nil, err
	}

	info, err := os.Stat(absTarget)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	dstRel := uniqueTrashRel(root, relPath)
	if err := moveWithinRoot(root, relPath, dstRel); err != nil {
		return nil, err
	}
	return &TrashedFile{
		OriginalPath: filepath.ToSlash(relPath),
		TrashPath:    filepath.ToSlash(dstRel),
		Size:         info.Size(),
	}, nil
}

// RestoreFromTrash moves a trashed file back under root and returns the relative
// path it landed on, which differs from originalPath when something already
// occupies it and the restore had to land beside it.
func RestoreFromTrash(root, trashRel, originalRel string) (string, error) {
	_, cleanTrash, err := ResolvePath(root, trashRel)
	if err != nil {
		return "", err
	}
	_, cleanOriginal, err := ResolvePath(root, originalRel)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(cleanTrash))); err != nil {
		return "", err
	}
	dstRel := uniqueRestoreRel(root, cleanOriginal)
	if err := moveWithinRoot(root, cleanTrash, dstRel); err != nil {
		return "", err
	}
	return filepath.ToSlash(dstRel), nil
}

// PurgeFromTrash deletes a trashed file for good, refusing any path that does
// not sit inside a project trash.
func PurgeFromTrash(absTrashPath string) error {
	if !IsTrashPath(absTrashPath) {
		return fmt.Errorf("refusing to purge a path outside the trash: %s", absTrashPath)
	}
	if err := os.Remove(absTrashPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
