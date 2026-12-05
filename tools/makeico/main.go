// Command makeico generates the multiresolution ICO assets used by the Windows
// tray from the owner-supplied PNG logo. It lives in tools/ and is NOT embedded
// in the application binary: it only uses the standard library, so no new
// module dependency and no network access is required.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

// Vista+ ICO entries may carry PNG-compressed images. These four sizes cover
// the tray (16/32), the alt-tab list (48) and high-DPI scaling (256).
var sizes = []int{16, 32, 48, 256}

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

func main() {
	source := flag.String("source", filepath.Join(".planning", "phases", "24-release-beta-tray-logo", "logo.png"), "source PNG logo")
	outDir := flag.String("out", filepath.Join("web", "static", "tray"), "output directory for the tray .ico assets")
	check := flag.Bool("check", false, "validate the generated .ico assets and exit")
	emitPNG := flag.Bool("png", false, "also emit the standalone SVG-derived PNG (plan 06)")
	pngOut := flag.String("png-out", filepath.Join("web", "static", "icon.png"), "destination of the standalone PNG")
	flag.Parse()

	if *check {
		if err := checkAll(*outDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("ICO assets valid")
		return
	}

	src, err := loadSource(*source)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	normal, err := encodeSizes(src, false)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	alert, err := encodeSizes(src, true)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	normalPath := filepath.Join(*outDir, "tray_normal.ico")
	alertPath := filepath.Join(*outDir, "tray_alert.ico")
	if err := writeICO(normalPath, normal); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := writeICO(alertPath, alert); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// Plan 06 owns web/static/icon.png; this plan never emits it by default.
	if *emitPNG {
		if err := os.MkdirAll(filepath.Dir(*pngOut), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		f, err := os.Create(*pngOut)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := png.Encode(f, brandVariant(resize(src, 256))); err != nil {
			f.Close()
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := f.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("wrote", *pngOut)
	}

	if err := checkAll(*outDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote", normalPath)
	fmt.Println("wrote", alertPath)
	fmt.Println("ICO assets valid")
}

func loadSource(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open logo: %w", err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode logo: %w", err)
	}
	return img, nil
}

// resize is a box filter over premultiplied RGBA values. Using the premultiplied
// form avoids a bright halo at the edges of the transparent logo pixels.
func resize(src image.Image, n int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, n, n))
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return dst
	}
	for y := 0; y < n; y++ {
		y0 := y * sh / n
		y1 := (y + 1) * sh / n
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < n; x++ {
			x0 := x * sw / n
			x1 := (x + 1) * sw / n
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var pr, pg, pb, pa float64
			count := 0
			for sy := y0; sy < y1 && sy < sh; sy++ {
				for sx := x0; sx < x1 && sx < sw; sx++ {
					r, g, bl, a := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					pr += float64(r) / 65535
					pg += float64(g) / 65535
					pb += float64(bl) / 65535
					pa += float64(a) / 65535
					count++
				}
			}
			if count == 0 || pa == 0 {
				continue
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: clampByte(pr / pa * 255),
				G: clampByte(pg / pa * 255),
				B: clampByte(pb / pa * 255),
				A: clampByte(pa / float64(count) * 255),
			})
		}
	}
	return dst
}

// alertVariant keeps the logo silhouette but shifts it to the alert colour so
// the two tray icons stay distinguishable at 16 px.
func alertVariant(img *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(img.Bounds())
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			out.SetNRGBA(x, y, color.NRGBA{R: 214, G: 72, B: 64, A: c.A})
		}
	}
	return out
}

// brandVariant tints the logo silhouette to the application accent (indigo
// #6366f1) so the tray icon, favicon and .exe icon share one brand colour
// instead of inheriting whatever palette the source PNG happens to carry.
func brandVariant(img *image.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(img.Bounds())
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			out.SetNRGBA(x, y, color.NRGBA{R: 99, G: 102, B: 241, A: c.A})
		}
	}
	return out
}

func encodeSizes(src image.Image, alert bool) (map[int][]byte, error) {
	out := make(map[int][]byte, len(sizes))
	for _, size := range sizes {
		img := resize(src, size)
		if alert {
			img = alertVariant(img)
		} else {
			img = brandVariant(img)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, fmt.Errorf("encode %dx%d PNG: %w", size, size, err)
		}
		out[size] = buf.Bytes()
	}
	return out, nil
}

func writeICO(path string, images map[int][]byte) error {
	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.LittleEndian, uint16(0)); err != nil {
		return err
	}
	if err := binary.Write(&buf, binary.LittleEndian, uint16(1)); err != nil {
		return err
	}
	if err := binary.Write(&buf, binary.LittleEndian, uint16(len(sizes))); err != nil {
		return err
	}

	offset := 6 + 16*len(sizes)
	for _, size := range sizes {
		data := images[size]
		if err := binary.Write(&buf, binary.LittleEndian, icoDimension(size)); err != nil {
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, icoDimension(size)); err != nil {
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, byte(0)); err != nil { // palette count
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, byte(0)); err != nil { // reserved
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, uint16(1)); err != nil { // colour planes
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, uint16(32)); err != nil { // bits per pixel
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, uint32(len(data))); err != nil {
			return err
		}
		if err := binary.Write(&buf, binary.LittleEndian, uint32(offset)); err != nil {
			return err
		}
		offset += len(data)
	}
	for _, size := range sizes {
		buf.Write(images[size])
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// An ICO dimension byte encodes 256 as zero.
func icoDimension(size int) byte {
	if size >= 256 {
		return 0
	}
	return byte(size)
}

func checkAll(outDir string) error {
	for _, name := range []string{"tray_normal.ico", "tray_alert.ico"} {
		if err := checkICO(filepath.Join(outDir, name)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func checkICO(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(b) < 6+16*len(sizes) || b[0] != 0 || b[1] != 0 || b[2] != 1 || b[3] != 0 {
		return fmt.Errorf("invalid ICO magic")
	}
	count := int(binary.LittleEndian.Uint16(b[4:6]))
	if count != len(sizes) {
		return fmt.Errorf("wrong entry count: got %d, want %d", count, len(sizes))
	}
	for i := 0; i < count; i++ {
		entry := b[6+16*i : 6+16*(i+1)]
		size := int(binary.LittleEndian.Uint32(entry[8:12]))
		off := int(binary.LittleEndian.Uint32(entry[12:16]))
		if size <= 0 || off < 6+16*count || off+size > len(b) {
			return fmt.Errorf("entry %d has an invalid offset or length", i)
		}
		if !bytes.HasPrefix(b[off:off+size], pngSignature) {
			return fmt.Errorf("entry %d is not a PNG-compressed image", i)
		}
	}
	return nil
}

func clampByte(v float64) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(v)
}
