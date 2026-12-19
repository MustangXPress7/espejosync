package sync

import (
	"os"
	"path/filepath"
	"testing"
)

type fakeContentStoreDB struct {
	items map[string]struct {
		size int64
		path string
		refs int
	}
}

func newFakeContentStoreDB() *fakeContentStoreDB {
	return &fakeContentStoreDB{items: map[string]struct {
		size int64
		path string
		refs int
	}{}}
}

func (f *fakeContentStoreDB) ContentStoreInsert(hash string, size int64, path string) (string, bool, error) {
	if it, ok := f.items[hash]; ok {
		it.refs++
		f.items[hash] = it
		return hash, false, nil
	}
	f.items[hash] = struct {
		size int64
		path string
		refs int
	}{size: size, path: path, refs: 1}
	return hash, true, nil
}
func (f *fakeContentStoreDB) ContentStoreExists(hash string) (bool, error) {
	_, ok := f.items[hash]
	return ok, nil
}
func (f *fakeContentStoreDB) ContentStoreIncrementRef(hash string) error {
	it := f.items[hash]
	it.refs++
	f.items[hash] = it
	return nil
}
func (f *fakeContentStoreDB) ContentStoreDecrementRef(hash string) (bool, error) {
	it, ok := f.items[hash]
	if !ok {
		return false, nil
	}
	it.refs--
	if it.refs <= 0 {
		it.refs = 0
		f.items[hash] = it
		return true, nil
	}
	f.items[hash] = it
	return false, nil
}

func (f *fakeContentStoreDB) ContentStoreListUnreferenced() ([]string, error) {
	var out []string
	for h, it := range f.items {
		if it.refs <= 0 {
			out = append(out, h)
		}
	}
	return out, nil
}

func (f *fakeContentStoreDB) ContentStoreDelete(hash string) error {
	delete(f.items, hash)
	return nil
}

func TestStoreContentByHashDedup(t *testing.T) {
	root := t.TempDir()
	db := newFakeContentStoreDB()
	cs := NewContentStore(root, db)

	src := filepath.Join(root, "a.bin")
	if err := os.WriteFile(src, []byte("same-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	hash1, stored1, err := cs.StoreContentByHash(src)
	if err != nil {
		t.Fatal(err)
	}
	if !stored1 || hash1 == "" {
		t.Fatalf("expected first store to be new, got stored=%v hash=%q", stored1, hash1)
	}
	// store same content again from a different file name
	src2 := filepath.Join(root, "b.bin")
	if err := os.WriteFile(src2, []byte("same-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	hash2, stored2, err := cs.StoreContentByHash(src2)
	if err != nil {
		t.Fatal(err)
	}
	if stored2 {
		t.Fatalf("expected dedup (stored=false) on second store")
	}
	if hash2 != hash1 {
		t.Fatalf("hash mismatch: %s vs %s", hash2, hash1)
	}
	// only one physical file
	p := cs.contentPath(hash1)
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("stored file missing: %v", err)
	}
}

func TestStoreContentByHashDifferentContent(t *testing.T) {
	root := t.TempDir()
	db := newFakeContentStoreDB()
	cs := NewContentStore(root, db)

	a := filepath.Join(root, "a.bin")
	b := filepath.Join(root, "b.bin")
	_ = os.WriteFile(a, []byte("alpha"), 0o644)
	_ = os.WriteFile(b, []byte("beta"), 0o644)
	h1, _, err := cs.StoreContentByHash(a)
	if err != nil {
		t.Fatal(err)
	}
	h2, _, err := cs.StoreContentByHash(b)
	if err != nil {
		t.Fatal(err)
	}
	if h1 == h2 {
		t.Fatalf("different content should yield different hashes")
	}
	if _, err := os.Stat(cs.contentPath(h1)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cs.contentPath(h2)); err != nil {
		t.Fatal(err)
	}
}

func TestGarbageCollectUnreferencedContent(t *testing.T) {
	root := t.TempDir()
	db := newFakeContentStoreDB()
	cs := NewContentStore(root, db)

	src := filepath.Join(root, "a.bin")
	if err := os.WriteFile(src, []byte("orphan-me"), 0o644); err != nil {
		t.Fatal(err)
	}
	hash, _, err := cs.StoreContentByHash(src)
	if err != nil {
		t.Fatal(err)
	}
	p := cs.contentPath(hash)
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("expected stored file: %v", err)
	}

	// Decrement ref to zero (simula liberación).
	zero, err := cs.ReleaseContent(hash)
	if err != nil {
		t.Fatalf("ReleaseContent: %v", err)
	}
	if !zero {
		t.Fatalf("expected ref_count to reach zero")
	}
	// ReleaseContent ya borra el fichero físico al llegar a 0; recreamos un
	// huérfano para validar la ruta GC explícita.
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("orphan-me"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Reinyecta fila huérfana (ref_count=0) en el fake.
	db.items[hash] = struct {
		size int64
		path string
		refs int
	}{size: int64(len("orphan-me")), path: hash, refs: 0}

	removed, err := GarbageCollectUnreferencedContent(root, db)
	if err != nil {
		t.Fatalf("GarbageCollectUnreferencedContent: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed, got %d", removed)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("expected file to be deleted, stat err=%v", err)
	}
	if _, ok := db.items[hash]; ok {
		t.Fatalf("expected db row deleted")
	}
}
