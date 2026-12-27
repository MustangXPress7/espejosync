package sync

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

var videoThumbnailExts = map[string]bool{
	".mp4": true, ".mov": true, ".avi": true, ".mkv": true, ".webm": true, ".flv": true, ".wmv": true,
}
var imageThumbnailExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true,
}

// ThumbnailCacheDir returns the local cache directory used for generated thumbnails.
func ThumbnailCacheDir() string {
	return filepath.Join(os.TempDir(), "espejosync-thumbnails")
}

// GenerateThumbnail creates a lightweight local thumbnail for an image or video file.
// For images it decodes and downscales. For videos (no ffmpeg dependency) it generates
// a generic placeholder thumbnail. The thumbnail is written to a local cache directory
// and the resulting path is returned.
func GenerateThumbnail(absPath string, maxWidth int, maxHeight int) (string, error) {
	if maxWidth <= 0 {
		maxWidth = 320
	}
	if maxHeight <= 0 {
		maxHeight = 320
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return "", fmt.Errorf("stat source: %w", err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("source is a directory")
	}
	ext := strings.ToLower(filepath.Ext(absPath))
	if !imageThumbnailExts[ext] && !videoThumbnailExts[ext] {
		return "", fmt.Errorf("thumbnail not supported for %s", ext)
	}

	cacheDir := ThumbnailCacheDir()
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", fmt.Errorf("create thumbnail cache: %w", err)
	}
	key := thumbnailCacheKey(absPath, info.Size(), info.ModTime().UnixNano(), maxWidth, maxHeight)
	outPath := filepath.Join(cacheDir, key+".jpg")
	if _, err := os.Stat(outPath); err == nil {
		return outPath, nil
	}

	var img image.Image
	if imageThumbnailExts[ext] {
		img, err = decodeImageFile(absPath, ext)
		if err != nil {
			return "", err
		}
	} else {
		img = generateVideoPlaceholder(maxWidth, maxHeight, ext)
	}

	thumb := resizeToFit(img, maxWidth, maxHeight)
	if err := writeJPEG(outPath, thumb, 82); err != nil {
		return "", err
	}
	return outPath, nil
}

func thumbnailCacheKey(absPath string, size int64, modNano int64, maxW, maxH int) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d|%dx%d", absPath, size, modNano, maxW, maxH)))
	return hex.EncodeToString(h[:16])
}

func decodeImageFile(absPath string, ext string) (image.Image, error) {
	f, err := os.Open(absPath)
	if err != nil {
		return nil, fmt.Errorf("open image: %w", err)
	}
	defer f.Close()

	switch ext {
	case ".jpg", ".jpeg":
		img, err := jpeg.Decode(f)
		if err != nil {
			return nil, fmt.Errorf("decode jpeg: %w", err)
		}
		return img, nil
	case ".png":
		img, err := png.Decode(f)
		if err != nil {
			return nil, fmt.Errorf("decode png: %w", err)
		}
		return img, nil
	case ".gif":
		img, err := gif.Decode(f)
		if err != nil {
			return nil, fmt.Errorf("decode gif: %w", err)
		}
		return img, nil
	default:
		// webp/bmp not in stdlib decoders; try generic decode (may fail, caller reports)
		img, _, err := image.Decode(f)
		if err != nil {
			return nil, fmt.Errorf("decode image: %w", err)
		}
		return img, nil
	}
}

func resizeToFit(src image.Image, maxW, maxH int) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return src
	}
	if sw <= maxW && sh <= maxH {
		dst := image.NewRGBA(image.Rect(0, 0, sw, sh))
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
		return dst
	}
	scaleW := float64(maxW) / float64(sw)
	scaleH := float64(maxH) / float64(sh)
	scale := scaleW
	if scaleH < scaleW {
		scale = scaleH
	}
	tw := int(float64(sw) * scale)
	th := int(float64(sh) * scale)
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	// Nearest-neighbor scaling (pure Go, no external deps).
	for y := 0; y < th; y++ {
		sy := b.Min.Y + (y*sh)/th
		for x := 0; x < tw; x++ {
			sx := b.Min.X + (x*sw)/tw
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

func generateVideoPlaceholder(maxW, maxH int, ext string) image.Image {
	w, h := maxW, maxH
	if w < 160 {
		w = 160
	}
	if h < 90 {
		h = 90
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{R: 35, G: 39, B: 47, A: 255}
	draw.Draw(img, img.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	// Simple "play" triangle in center.
	fg := color.RGBA{R: 220, G: 225, B: 235, A: 255}
	cx, cy := w/2, h/2
	triW, triH := w/6, h/4
	if triW < 18 {
		triW = 18
	}
	if triH < 18 {
		triH = 18
	}
	left := cx - triW/2
	right := cx + triW/2
	top := cy - triH/2
	bottom := cy + triH/2
	for y := top; y <= bottom; y++ {
		progress := float64(y-top) / float64(maxInt(1, bottom-top))
		half := int(float64(triW) * (0.5 - absFloat(progress-0.5)))
		midY := top + triH/2
		// Fill a triangle pointing right.
		xStart := left
		xEnd := left + int(float64(triW)*progress*2)
		if y > midY {
			xEnd = left + int(float64(triW)*(1-progress)*2)
		}
		_ = half
		for x := xStart; x <= xEnd && x < right; x++ {
			if x >= 0 && x < w && y >= 0 && y < h {
				img.SetRGBA(x, y, fg)
			}
		}
	}
	// Small border frame
	border := color.RGBA{R: 80, G: 86, B: 100, A: 255}
	for x := 8; x < w-8; x++ {
		img.SetRGBA(x, 8, border)
		img.SetRGBA(x, h-9, border)
	}
	for y := 8; y < h-8; y++ {
		img.SetRGBA(8, y, border)
		img.SetRGBA(w-9, y, border)
	}
	// Label extension (simple block text not practical; skip to keep pure/simple)
	_ = ext
	return img
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func writeJPEG(path string, img image.Image, quality int) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("create thumbnail: %w", err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: quality}); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("encode thumbnail: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("close thumbnail: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("store thumbnail: %w", err)
	}
	return nil
}


