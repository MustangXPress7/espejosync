package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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
// Returns true if the handle identity matches, false otherwise.
func VerifyHandleIdentity(root *os.Root, f *os.File, rootPath, relPath string) bool {
	// Canonicalize rootPath to match the canonical root used by OpenRoot
	canonRoot, err := filepath.EvalSymlinks(rootPath)
	if err != nil {
		return false
	}
	expectedPath := filepath.Join(canonRoot, relPath)

	if runtime.GOOS == "windows" {
		return verifyHandleIdentityWindows(f, expectedPath)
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
