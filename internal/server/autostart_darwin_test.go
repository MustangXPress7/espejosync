//go:build darwin
// +build darwin

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutostartDarwinUnit(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)

	origExe := autostartExecutable
	defer func() { autostartExecutable = origExe }()
	fakeExe := filepath.Join(tmp, "bin", "espejosync")
	autostartExecutable = func() (string, error) { return fakeExe, nil }

	if err := autostartSet(true); err != nil {
		t.Fatalf("set: %v", err)
	}
	plistPath := autostartPlistPath()
	data, err := os.ReadFile(plistPath)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{"com.espejosync", "ProgramArguments", "KeepAlive"} {
		if !strings.Contains(content, want) {
			t.Fatalf("plist missing %q:\n%s", want, content)
		}
	}
	if !strings.Contains(content, fakeExe) {
		t.Fatalf("plist does not contain executable path %q:\n%s", fakeExe, content)
	}
	info, err := os.Stat(plistPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("plist mode = %v, want 0600", info.Mode().Perm())
	}

	if err := autostartDelete(); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(plistPath); !os.IsNotExist(err) {
		t.Fatalf("plist should be removed, stat err=%v", err)
	}
	if err := autostartDelete(); err != nil {
		t.Fatalf("second delete: %v", err)
	}
}
