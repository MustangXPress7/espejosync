package sync

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateThumbnailImage(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.png")
	f, err := os.Create(src)
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 80, A: 255})
		}
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatalf("encode png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close source: %v", err)
	}

	thumb, err := GenerateThumbnail(src, 320, 320)
	if err != nil {
		t.Fatalf("GenerateThumbnail image: %v", err)
	}
	if thumb == "" {
		t.Fatal("expected thumbnail path")
	}
	info, err := os.Stat(thumb)
	if err != nil {
		t.Fatalf("stat thumb: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("thumbnail vacío")
	}
	tf, err := os.Open(thumb)
	if err != nil {
		t.Fatalf("open thumb: %v", err)
	}
	defer tf.Close()
	cfg, _, err := image.DecodeConfig(tf)
	if err != nil {
		t.Fatalf("decode thumb config: %v", err)
	}
	if cfg.Width > 320 || cfg.Height > 320 {
		t.Fatalf("thumbnail demasiado grande: %dx%d", cfg.Width, cfg.Height)
	}
	if cfg.Width == 0 || cfg.Height == 0 {
		t.Fatalf("thumbnail inválido: %dx%d", cfg.Width, cfg.Height)
	}
}

func TestGenerateThumbnailVideo(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mp4")
	// Dummy content: the video placeholder generator does not read the container.
	if err := os.WriteFile(src, []byte("not-a-real-mp4-but-extension-matters"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	thumb, err := GenerateThumbnail(src, 320, 320)
	if err != nil {
		t.Fatalf("GenerateThumbnail video: %v", err)
	}
	info, err := os.Stat(thumb)
	if err != nil {
		t.Fatalf("stat thumb: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("thumbnail vacío")
	}
	tf, err := os.Open(thumb)
	if err != nil {
		t.Fatalf("open thumb: %v", err)
	}
	defer tf.Close()
	cfg, _, err := image.DecodeConfig(tf)
	if err != nil {
		t.Fatalf("decode thumb config: %v", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		t.Fatalf("thumbnail inválido: %dx%d", cfg.Width, cfg.Height)
	}
}
