package sync

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestParsePremiereProject(t *testing.T) {
	dir := t.TempDir()
	// Premiere .prproj is often gzip-compressed XML.
	xml := `<?xml version="1.0"?><PremiereData><Project><Media><Clip><FilePath>C:\Media\clip1.mp4</FilePath></Clip><Clip><FilePath>shots/clip2.mov</FilePath></Clip></Media></Project></PremiereData>`
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write([]byte(xml))
	_ = zw.Close()
	path := filepath.Join(dir, "edit.prproj")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := ParseProjectFile(path)
	if err != nil {
		t.Fatalf("ParseProjectFile: %v", err)
	}
	if len(refs) < 2 {
		t.Fatalf("expected >=2 refs, got %v", refs)
	}
	joined := stringsJoin(refs)
	if !containsAll(joined, "clip1.mp4", "clip2.mov") {
		t.Fatalf("missing expected refs: %v", refs)
	}
}

func TestParseFCPXML(t *testing.T) {
	dir := t.TempDir()
	xml := `<?xml version="1.0" encoding="UTF-8"?>
<fcpxml version="1.10">
  <resources>
    <asset id="r2" src="file:///Volumes/Media/scene01.mov" start="0s" duration="10s"/>
    <asset id="r3" src="file://localhost/C:/Media/scene02.mp4"/>
  </resources>
</fcpxml>`
	path := filepath.Join(dir, "project.fcpxml")
	if err := os.WriteFile(path, []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := ParseProjectFile(path)
	if err != nil {
		t.Fatalf("ParseProjectFile: %v", err)
	}
	joined := stringsJoin(refs)
	if !containsAll(joined, "scene01.mov", "scene02.mp4") {
		t.Fatalf("missing expected refs: %v", refs)
	}
}

func TestParseKdenLive(t *testing.T) {
	dir := t.TempDir()
	xml := `<?xml version='1.0' encoding='utf-8'?>
<mlt>
  <producer id="producer0">
    <property name="resource">/home/user/video/intro.mkv</property>
  </producer>
  <producer id="producer1">
    <property name="resource">audio/voice.wav</property>
  </producer>
</mlt>`
	path := filepath.Join(dir, "edit.kdenlive")
	if err := os.WriteFile(path, []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := ParseProjectFile(path)
	if err != nil {
		t.Fatalf("ParseProjectFile: %v", err)
	}
	joined := stringsJoin(refs)
	if !containsAll(joined, "intro.mkv", "voice.wav") {
		t.Fatalf("missing expected refs: %v", refs)
	}
}

func TestParseProjectFileGracefulOnBinary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "weird.prproj")
	// Random binary that is not gzip and not XML.
	if err := os.WriteFile(path, []byte{0x00, 0x01, 0x02, 0x03, 0xFF, 0xFE}, 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := ParseProjectFile(path)
	if err != nil {
		t.Fatalf("expected no error on graceful degradation, got %v", err)
	}
	if len(refs) != 0 {
		t.Fatalf("expected no refs, got %v", refs)
	}
}

func TestFindMissingMedia(t *testing.T) {
	root := t.TempDir()
	// existing files
	if err := os.MkdirAll(filepath.Join(root, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "media", "present.mov"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "keep.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	refs := []string{
		"media/present.mov",
		"media/missing.mov",
		"C:/other/place/keep.mp4", // basename exists uniquely
		"C:/other/place/gone.mxf",
	}
	missing, err := FindMissingMedia(root, refs)
	if err != nil {
		t.Fatalf("FindMissingMedia: %v", err)
	}
	joined := stringsJoin(missing)
	if containsAll(joined, "present.mov") {
		t.Fatalf("present.mov should not be missing: %v", missing)
	}
	if containsAll(joined, "keep.mp4") {
		t.Fatalf("keep.mp4 basename should resolve: %v", missing)
	}
	if !containsAll(joined, "missing.mov") {
		t.Fatalf("missing.mov should be reported: %v", missing)
	}
	if !containsAll(joined, "gone.mxf") {
		t.Fatalf("gone.mxf should be reported: %v", missing)
	}
}

func TestCheckProjectMediaMissing(t *testing.T) {
	root := t.TempDir()
	// project file references one present and one missing clip
	xml := `<?xml version="1.0"?><fcpxml version="1.10"><resources>
		<asset id="r1" src="media/ok.mp4"/>
		<asset id="r2" src="media/nope.mp4"/>
	</resources></fcpxml>`
	if err := os.MkdirAll(filepath.Join(root, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "media", "ok.mp4"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "edit.fcpxml"), []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	missing, err := CheckProjectMediaMissing(root, []string{"edit.fcpxml"})
	if err != nil {
		t.Fatalf("CheckProjectMediaMissing: %v", err)
	}
	joined := stringsJoin(missing)
	if !containsAll(joined, "nope.mp4") {
		t.Fatalf("expected nope.mp4 missing, got %v", missing)
	}
	if containsAll(joined, "ok.mp4") {
		t.Fatalf("ok.mp4 should not be missing: %v", missing)
	}
}

func stringsJoin(ss []string) string {
	out := ""
	for _, s := range ss {
		out += s + "\n"
	}
	return out
}

func containsAll(haystack string, needles ...string) bool {
	for _, n := range needles {
		if !contains(haystack, n) {
			return false
		}
	}
	return true
}

func contains(s, sub string) bool { return bytes.Contains([]byte(s), []byte(sub)) }
