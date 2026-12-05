//go:build linux
// +build linux

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutostartLinuxUnit(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, ".config"))

	origExe := autostartExecutable
	defer func() { autostartExecutable = origExe }()
	fakeExe := filepath.Join(tmp, "bin", "espejosync")
	autostartExecutable = func() (string, error) { return fakeExe, nil }

	if err := autostartSet(true); err != nil {
		t.Fatalf("set: %v", err)
	}
	unitPath := autostartUnitPath()
	data, err := os.ReadFile(unitPath)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{"Type=exec", "Restart=on-failure", "WantedBy=default.target", "ExecStart="} {
		if !strings.Contains(content, want) {
			t.Fatalf("unit missing %q:\n%s", want, content)
		}
	}
	if !strings.Contains(content, fakeExe) {
		t.Fatalf("unit does not contain executable path %q:\n%s", fakeExe, content)
	}
	if !strings.Contains(content, "Restart=on-failure") {
		t.Fatal("permanent restart directive present")
	}

	// idempotent delete
	if err := autostartDelete(); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(unitPath); !os.IsNotExist(err) {
		t.Fatalf("unit file should be removed, stat err=%v", err)
	}
	if err := autostartDelete(); err != nil {
		t.Fatalf("second delete: %v", err)
	}
}
