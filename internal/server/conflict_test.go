package server

import (
	"os"
	"path/filepath"
	"testing"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

func TestCategorizeExtension(t *testing.T) {
	tests := []struct {
		path     string
		expected sync.FileCategory
	}{
		{"video.mp4", sync.CategoryRecurso},
		{"video.MOV", sync.CategoryRecurso},
		{"project.prproj", sync.CategoryProyecto},
		{"project.DRP", sync.CategoryProyecto},
		{"document.pdf", sync.CategoryRecurso},
		{"image.jpg", sync.CategoryRecurso},
		{"scene.xml", sync.CategoryProyecto},
		{"audio.wav", sync.CategoryRecurso},
		{"unknown.xyz", sync.CategoryProyecto},
		{"noextension", sync.CategoryProyecto},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := sync.CategorizeExtension(tt.path, "proyecto")
			if got != tt.expected {
				t.Errorf("categorizeExtension(%q) = %q, want %q", tt.path, got, tt.expected)
			}
		})
	}
}

func TestConflictDetectionRecurso(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	project, _ := d.CreateProject("test", "", projDir, owner.ID)

	os.WriteFile(filepath.Join(projDir, "test.mov"), []byte("video data"), 0o644)

	s := &Server{database: d}

	info, _ := os.Stat(filepath.Join(projDir, "test.mov"))

	// Case 1: no conflict for identical recurso file
	change := &db.IncomingChange{
		Path:  "test.mov",
		Size:  info.Size(),
		MTime: info.ModTime().Unix(),
	}
	if s.hasConflict(projDir, change) {
		t.Error("expected no conflict for identical recurso file")
	}

	// Case 2: conflict for different size
	changeDifferent := &db.IncomingChange{
		Path:  "test.mov",
		Size:  info.Size() + 100,
		MTime: info.ModTime().Unix(),
	}
	if !s.hasConflict(projDir, changeDifferent) {
		t.Error("expected conflict for different size recurso file")
	}

	_ = project
}

func TestConflictDetectionProyecto(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, _ := d.CreateUser("owner", "pass", "admin", 0)
	projDir := filepath.Join(t.TempDir(), "proj")
	os.MkdirAll(projDir, 0o755)
	_, _ = d.CreateProject("test", "", projDir, owner.ID)

	localContent := "project data local\n"
	os.WriteFile(filepath.Join(projDir, "test.prproj"), []byte(localContent), 0o644)

	s := &Server{database: d}

	// Calculate hash using the same method as the server
	fullPath := filepath.Join(projDir, "test.prproj")
	h, _ := sync.HashFile(fullPath)

	// Case 1: no conflict for identical hash
	change := &db.IncomingChange{
		Path: "test.prproj",
		Hash: h,
	}
	if s.hasConflict(projDir, change) {
		t.Error("expected no conflict for identical proyecto file")
	}

	// Case 2: conflict for different hash
	changeDifferent := &db.IncomingChange{
		Path: "test.prproj",
		Hash: "differenthashvalue",
	}
	if !s.hasConflict(projDir, changeDifferent) {
		t.Error("expected conflict for different proyecto file")
	}
}