package sync

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestComputeManifestIgnoresSyncDirs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "hola")
	writeFile(t, filepath.Join(root, ".pending", "x"), "ignored")
	writeFile(t, filepath.Join(root, ".espejosync", "y"), "ignored")

	m, err := ComputeManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m[".pending/x"]; ok {
		t.Error("manifest must not include .pending")
	}
	if _, ok := m[".espejosync/y"]; ok {
		t.Error("manifest must not include .espejosync")
	}
	if len(m) != 1 {
		t.Fatalf("expected 1 file, got %d", len(m))
	}
}

func TestComputeDeltaUploadModifiedDelete(t *testing.T) {
	local := Manifest{
		"nuevo.txt": {Hash: "aaa", Size: 1},
		"mod.txt":   {Hash: "bbb", Size: 1},
	}
	remote := Manifest{
		"mod.txt":    {Hash: "ccc", Size: 1},
		"viejo.txt":  {Hash: "ddd", Size: 1},
		"renamed.txt": {Hash: "mmm", Size: 1},
	}
	ops := ComputeDelta(local, remote)

	got := map[string]string{}
	for _, op := range ops {
		got[op.Type+"|"+op.Path] = op.TargetPath
	}
	if _, ok := got["upload|nuevo.txt"]; !ok {
		t.Errorf("expected upload nuevo.txt, ops=%v", ops)
	}
	if _, ok := got["upload|mod.txt"]; !ok {
		t.Errorf("expected upload mod.txt (modified), ops=%v", ops)
	}
	if _, ok := got["delete|viejo.txt"]; !ok {
		t.Errorf("expected delete viejo.txt, ops=%v", ops)
	}
	if _, ok := got["delete|renamed.txt"]; !ok {
		t.Errorf("renamed.txt has no local counterpart, expected delete, ops=%v", ops)
	}
}

func TestComputeDeltaMove(t *testing.T) {
	local := Manifest{
		"nueva/carpeta.txt": {Hash: "abc", Size: 5},
	}
	remote := Manifest{
		"vieja/ubicacion.txt": {Hash: "abc", Size: 5},
	}
	ops := ComputeDelta(local, remote)
	if len(ops) != 1 || ops[0].Type != "move" {
		t.Fatalf("expected single move, ops=%v", ops)
	}
	if ops[0].Path != "nueva/carpeta.txt" || ops[0].TargetPath != "vieja/ubicacion.txt" {
		t.Fatalf("move targets wrong: %v", ops[0])
	}
}

func TestApplyDeltaUploadMoveDelete(t *testing.T) {
	root := t.TempDir()
	staged := filepath.Join(t.TempDir(), "pending")
	writeFile(t, filepath.Join(staged, "nuevo.txt"), "nuevo contenido")
	writeFile(t, filepath.Join(staged, "renamed.txt"), "movido")
	writeFile(t, filepath.Join(root, "viejo.txt"), "sobra")
	writeFile(t, filepath.Join(root, "borrar.txt"), "eliminar")

	ops := []Op{
		{Type: "upload", Path: "nuevo.txt"},
		{Type: "move", Path: "renamed.txt", TargetPath: "viejo.txt"},
		{Type: "delete", Path: "borrar.txt"},
	}
	if err := ApplyDelta(root, staged, ops); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "nuevo.txt")); err != nil || string(data) != "nuevo contenido" {
		t.Fatalf("upload failed: %v %q", err, data)
	}
	if data, err := os.ReadFile(filepath.Join(root, "renamed.txt")); err != nil || string(data) != "movido" {
		t.Fatalf("move-in failed: %v %q", err, data)
	}
	if _, err := os.Stat(filepath.Join(root, "viejo.txt")); !os.IsNotExist(err) {
		t.Fatalf("move should have removed source: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "borrar.txt")); !os.IsNotExist(err) {
		t.Fatalf("delete failed: %v", err)
	}
}

func TestApplyDeltaRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	staged := filepath.Join(t.TempDir(), "pending")
	writeFile(t, filepath.Join(staged, "..\\outside"), "x")
	if err := ApplyDelta(root, staged, []Op{{Type: "upload", Path: "../outside"}}); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
}

func TestComputeDeltaRename(t *testing.T) {
	local := Manifest{
		"escenas/final_v2.mp4": {Hash: "9f8e7d6c", Size: 1024},
	}
	remote := Manifest{
		"escenas/final_v1.mp4": {Hash: "9f8e7d6c", Size: 1024},
	}
	ops := ComputeDelta(local, remote)
	if len(ops) != 1 {
		t.Fatalf("expected exactly 1 op, got %d: %v", len(ops), ops)
	}
	op := ops[0]
	if op.Type != "move" {
		t.Fatalf("rename detected by hash+size must be a move (no re-upload), got %q", op.Type)
	}
	if op.Path != "escenas/final_v2.mp4" || op.TargetPath != "escenas/final_v1.mp4" {
		t.Fatalf("move targets wrong path: %+v", op)
	}
}

func TestApplyDeltaPathTraversal(t *testing.T) {
	root := t.TempDir()
	staged := t.TempDir()
	cases := []struct {
		op Op
	}{
		{Op{Type: "upload", Path: "../../etc/passwd"}},
		{Op{Type: "delete", Path: "../../etc/passwd"}},
		{Op{Type: "move", Path: "ok.txt", TargetPath: "../../etc/passwd"}},
	}
	for _, c := range cases {
		if err := ApplyDelta(root, staged, []Op{c.op}); err == nil {
			t.Errorf("op %+v: expected traversal to be rejected", c.op)
		}
	}
}

func TestManifestMarshalRoundtrip(t *testing.T) {
	m := Manifest{"a.txt": {Hash: "h", Size: 3, MTime: 123}}
	enc := m.Marshal()
	dec, err := LoadManifest(enc)
	if err != nil {
		t.Fatal(err)
	}
	if dec["a.txt"].Hash != "h" || dec["a.txt"].Size != 3 {
		t.Fatalf("roundtrip mismatch: %v", dec)
	}
	if enc != `{"a.txt":{"h":"h","s":3,"m":123}}` {
		t.Fatalf("unexpected encoding: %s", enc)
	}
}
