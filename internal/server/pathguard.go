package server

import (
	"espejosync/internal/sync"
	"os"
)

// ResolvePath delegates to the canonical implementation in internal/sync.
func ResolvePath(root, targetRel string) (absTarget, relPath string, err error) {
	return sync.ResolvePath(root, targetRel)
}

// OpenRoot delegates to the canonical implementation in internal/sync.
func OpenRoot(root string) (*os.Root, error) {
	return sync.OpenRoot(root)
}

// VerifyHandleIdentity delegates to the canonical implementation in internal/sync.
func VerifyHandleIdentity(root *os.Root, f *os.File, rootPath, relPath string) bool {
	return sync.VerifyHandleIdentity(root, f, rootPath, relPath)
}
