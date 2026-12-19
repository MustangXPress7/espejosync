package sync

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParsePremiereProject(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "edit.prproj")
	// Premiere projects are often gzip XML; this fixture uses plain XML and
	// must still be parsed (graceful support for both forms).
	content := `<?xml version="1.0" encoding="UTF-8"?>
<PremiereData>
  <Project>
    <Media>
      <Clip><PathURL>file://localhost/C:/Media/clip1.mp4</PathURL></Clip>
      <Clip><PathURL>../audio/voice.wav</PathURL></Clip>
      <Clip><PathURL>https://example.com/remote.mp4</PathURL></Clip>
    </Media>
  </Project>
</PremiereData>`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := ParseProjectFile(path)
	if err != nil {
		t.Fatalf("ParseProjectFile: %v", err)
	}
	got := stringsJoin(refs)
	for _, want := range []string{"C:/Media/clip1.mp4", "../audio/voice.wav"} {
		if !containsRef(refs, want) {
			t.Fatalf("missing ref %q in %v (joined=%s)", want, refs, got)
		}
	}
	if containsRef(refs, "https://example.com/remote.mp4") {
		t.Fatalf("remote URL must be ignored: %v", refs)
	}
}

func TestParseFCPXML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "edit.fcpxml")
	content := `<?xml version="1.0" encoding="UTF-8"?>
<fcpxml version="1.10">
  <resources>
    <asset id="r2" name="clipA" src="file:///Volumes/Media/clipA.mov"/>
    <asset id="r3" name="clipB">
      <media-rep kind="original-media" src="../media/clipB.mxf"/>
    </asset>
  </resources>
</fcpxml>`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := ParseProjectFile(path)
	if err != nil {
		t.Fatalf("ParseProjectFile: %v", err)
	}
	if !containsRef(refs, "/Volumes/Media/clipA.mov") {
		t.Fatalf("missing clipA ref: %v", refs)
	}
	if !containsRef(refs, "../media/clipB.mxf") {
		t.Fatalf("missing clipB ref: %v", refs)
	}
}

func TestParseKdenLive(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "edit.kdenlive")
	content := `<?xml version='1.0' encoding='utf-8'?>
<mlt>
  <producer id="producer0">
    <property name="resource">/home/editor/video/shot01.mp4</property>
  </producer>
  <producer id="producer1">
    <property name="resource">media/music.wav</property>
  </producer>
  <producer id="producer2">
    <property name="kdenlive:clipname">title</property>
  </producer>
</mlt>`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := ParseProjectFile(path)
	if err != nil {
		t.Fatalf("ParseProjectFile: %v", err)
	}
	if !containsRef(refs, "/home/editor/video/shot01.mp4") {
		t.Fatalf("missing shot01 ref: %v", refs)
	}
	if !containsRef(refs, "media/music.wav") {
		t.Fatalf("missing music ref: %v", refs)
	}
}

func containsRef(refs []string, want string) bool {
	wantN := normalizeReferencedPath(want)
	for _, r := range refs {
		if r == wantN || normalizeReferencedPath(r) == wantN {
			return true
		}
	}
	return false
}

func stringsJoin(v []string) string {
	s := ""
	for i, x := range v {
		if i > 0 {
			s += ", "
		}
		s += x
	}
	return s
}
func TestFindMissingMedia(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "media/present.mp4", "ok")
	writeWorkspaceFile(t, root, "audio/voice.wav", "ok")

	missing, err := FindMissingMedia(root, []string{
		"media/present.mp4",
		"../audio/voice.wav",
		"media/missing.mov",
		"C:/other/place/missing2.mxf",
	})
	if err != nil {
		t.Fatalf("FindMissingMedia: %v", err)
	}
	if len(missing) != 2 {
		t.Fatalf("missing count=%d want 2 (%v)", len(missing), missing)
	}
	joined := stringsJoin(missing)
	if !containsRef(missing, "media/missing.mov") {
		t.Fatalf("expected missing media/missing.mov: %v", missing)
	}
	if !containsRef(missing, "C:/other/place/missing2.mxf") && !containsRef(missing, "missing2.mxf") {
		t.Fatalf("expected missing2.mxf in %v (%s)", missing, joined)
	}
}

func TestFindMissingMedia_GracefulEmpty(t *testing.T) {
	missing, err := FindMissingMedia(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("FindMissingMedia nil: %v", err)
	}
	if len(missing) != 0 {
		t.Fatalf("expected empty, got %v", missing)
	}
}
