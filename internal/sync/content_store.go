package sync

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

// ContentStoreDB is the minimal interface needed by the sync content store.
// It is implemented by *db.Database.
type ContentStoreDB interface {
	ContentStoreInsert(hash string, size int64, path string) (string, bool, error)
	ContentStoreExists(hash string) (bool, error)
	ContentStoreIncrementRef(hash string) error
	ContentStoreDecrementRef(hash string) (bool, error)
	ContentStoreListUnreferenced() ([]string, error)
	ContentStoreDelete(hash string) error
}

// ContentStore manages the physical content-addressable store under
// dataRoot/storage/content/<hash[:2]>/<hash>.
type ContentStore struct {
	dataRoot string
	db       ContentStoreDB
}

// NewContentStore creates a store rooted at dataRoot/storage/content.
func NewContentStore(dataRoot string, db ContentStoreDB) *ContentStore {
	return &ContentStore{
		dataRoot: filepath.Join(dataRoot, "storage", "content"),
		db:       db,
	}
}

// storeRoot returns the root directory of the content store.
func (cs *ContentStore) storeRoot() string {
	return cs.dataRoot
}

// contentPath returns the filesystem path for a content hash:
// <storeRoot>/<hash[:2]>/<hash>.
func (cs *ContentStore) contentPath(hash string) string {
	return filepath.Join(cs.storeRoot(), hash[0:2], hash)
}

// ensureStoreDir creates the per-hash subdirectory if missing.
func (cs *ContentStore) ensureStoreDir(hash string) error {
	dir := filepath.Join(cs.storeRoot(), hash[0:2])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}
	return nil
}

// StoreContentByHash stores a file's content in the content-addressable store,
// identified by its SHA-256 hash. If the hash already exists in the DB, the
// file is not copied again (deduplication). Returns the hash, whether it was
// newly stored, and any error.
//
// Fallback: if the DB or filesystem operation fails, returns stored=false and
// lets the caller decide what to do (never blocks a user operation).
func (cs *ContentStore) StoreContentByHash(absPath string) (string, bool, error) {
	// Compute SHA-256 of the file.
	hash, size, err := hashAndSizeFile(absPath)
	if err != nil {
		return "", false, fmt.Errorf("hash file: %w", err)
	}

	// Check if already in the store.
	exists, err := cs.db.ContentStoreExists(hash)
	if err != nil {
		slog.Warn("content store: exists check failed, falling back to copy", "hash", hash, "error", err)
		return hash, false, nil
	}
	if exists {
		// Already stored; increment reference count.
		if err := cs.db.ContentStoreIncrementRef(hash); err != nil {
			slog.Warn("content store: increment ref failed", "hash", hash, "error", err)
		}
		return hash, false, nil
	}

	// Not stored yet: copy the file into the content store.
	if err := cs.ensureStoreDir(hash); err != nil {
		slog.Warn("content store: mkdir failed, falling back", "hash", hash, "error", err)
		return hash, false, nil
	}
	dest := cs.contentPath(hash)
	if err := copyFile(absPath, dest); err != nil {
		slog.Warn("content store: copy failed, falling back", "hash", hash, "error", err)
		return hash, false, nil
	}

	// Record in the DB.
	relPath, err := filepath.Rel(cs.storeRoot(), dest)
	if err != nil {
		relPath = dest
	}
	if _, _, err := cs.db.ContentStoreInsert(hash, size, relPath); err != nil {
		slog.Warn("content store: db insert failed, file already on disk", "hash", hash, "error", err)
		// File is on disk but not in DB. Next time it will be re-copied (harmless).
		return hash, true, nil
	}

	slog.Info("content store: stored new content", "hash", hash, "size", size, "path", dest)
	return hash, true, nil
}

// ReferenceContent increments the reference count for a stored hash.
func (cs *ContentStore) ReferenceContent(hash string) error {
	if hash == "" {
		return fmt.Errorf("content store: empty hash")
	}
	if err := cs.db.ContentStoreIncrementRef(hash); err != nil {
		return fmt.Errorf("content store increment ref: %w", err)
	}
	return nil
}

// ReleaseContent decrements the reference count for a stored hash.
// Returns true if the count reached zero and the physical file was deleted.
func (cs *ContentStore) ReleaseContent(hash string) (bool, error) {
	if hash == "" {
		return false, fmt.Errorf("content store: empty hash")
	}
	zero, err := cs.db.ContentStoreDecrementRef(hash)
	if err != nil {
		return false, fmt.Errorf("content store decrement ref: %w", err)
	}
	if zero {
		// Delete the physical file.
		path := cs.contentPath(hash)
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			slog.Warn("content store: failed to delete unreferenced file", "hash", hash, "path", path, "error", err)
			// File may remain on disk; not critical.
		} else {
			// Try to remove the now-empty subdirectory.
			dir := filepath.Join(cs.storeRoot(), hash[0:2])
			os.Remove(dir) // best effort
		}
		if err := cs.db.ContentStoreDelete(hash); err != nil {
			slog.Warn("content store: could not delete db row after release", "hash", hash, "error", err)
		}
		slog.Info("content store: deleted unreferenced content", "hash", hash)
	}
	return zero, nil
}

// GarbageCollectUnreferenced deletes physical files in the content store whose
// ref_count has reached 0. It is safe to call on demand or periodically; it
// never blocks user operations (best-effort).
func (cs *ContentStore) GarbageCollectUnreferenced() (int, error) {
	hashes, err := cs.db.ContentStoreListUnreferenced()
	if err != nil {
		return 0, fmt.Errorf("list unreferenced: %w", err)
	}
	removed := 0
	for _, hash := range hashes {
		if len(hash) < 2 {
			_ = cs.db.ContentStoreDelete(hash)
			continue
		}
		p := cs.contentPath(hash)
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			slog.Warn("content store gc: could not delete file", "hash", hash, "path", p, "error", err)
			continue
		}
		// best-effort cleanup of empty shard dir
		_ = os.Remove(filepath.Join(cs.storeRoot(), hash[0:2]))
		if err := cs.db.ContentStoreDelete(hash); err != nil {
			slog.Warn("content store gc: could not delete db row", "hash", hash, "error", err)
			continue
		}
		removed++
	}
	if removed > 0 {
		slog.Info("content store gc: removed unreferenced content", "count", removed)
	}
	return removed, nil
}

// GarbageCollectUnreferencedContent is a convenience wrapper that builds a
// ContentStore rooted at dataRoot and removes unreferenced physical content.
func GarbageCollectUnreferencedContent(dataRoot string, db ContentStoreDB) (int, error) {
	return NewContentStore(dataRoot, db).GarbageCollectUnreferenced()
}

// hashAndSizeFile computes the SHA-256 hash and size of a file.
func hashAndSizeFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	size := info.Size()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), size, nil
}

// copyFile copies src to dst, creating parent directories as needed.
func copyFile(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	// Preserve mode.
	return os.Chmod(dst, srcInfo.Mode())
}
