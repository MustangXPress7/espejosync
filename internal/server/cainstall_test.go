package server

import (
	"errors"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"time"

	"espejosync/internal/db"
)

// waitForCASetting polls the persisted ca_install_status until it reaches the
// wanted value (the install runs in a goroutine) with a short deadline.
func waitForCASetting(t *testing.T, d *db.Database, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := d.GetSetting("ca_install_status")
		if got == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	got, _ := d.GetSetting("ca_install_status")
	t.Fatalf("ca_install_status never became %q (last %q)", want, got)
}

// newTestCACert writes a self-signed cert/key pair into a temp dir and returns
// the cert path.
func newTestCACert(t *testing.T) string {
	t.Helper()
	certPath := filepath.Join(t.TempDir(), "cert.pem")
	keyPath := filepath.Join(t.TempDir(), "key.pem")
	if _, err := ensureSelfSignedCert(certPath, keyPath); err != nil {
		t.Fatalf("ensureSelfSignedCert: %v", err)
	}
	return certPath
}

// TestCACondition (CA-01) covers the pure thumbprint decision: format of the
// computed thumbprint, idempotency when persisted settings already match, and
// the spawn/persistence path when they differ. On non-Windows the spawn path
// is unreachable (MaybeInstallCA persists "skipped"), so that branch asserts
// the not-applicable contract instead.
func TestCACondition(t *testing.T) {
	certPath := newTestCACert(t)
	thumb, err := caThumbprint(certPath)
	if err != nil {
		t.Fatalf("caThumbprint: %v", err)
	}
	if !regexp.MustCompile(`^[0-9A-F]{40}$`).MatchString(thumb) {
		t.Fatalf("thumbprint %q is not 40 uppercase hex chars", thumb)
	}

	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.tlsCertPath = certPath

	if runtime.GOOS != "windows" {
		// No certutil here: MaybeInstallCA must persist the not-applicable
		// "skipped" state plus the thumbprint for the 14-05 checklist.
		h.MaybeInstallCA(certPath)
		if got, _ := d.GetSetting("ca_install_status"); got != "skipped" {
			t.Fatalf("expected ca_install_status=skipped on non-windows, got %q", got)
		}
		if got, _ := d.GetSetting("ca_thumbprint"); got != thumb {
			t.Fatalf("expected ca_thumbprint persisted on non-windows, got %q", got)
		}
		return
	}

	// Idempotency: a matching persisted thumbprint must NOT respawn (a hook
	// that fails the test proves the spawn never happened).
	d.SetSetting("ca_thumbprint", thumb)
	d.SetSetting("ca_install_status", "installed")
	h.testInstallCA = func(string) error {
		t.Fatal("must not spawn when thumbprint already matches")
		return nil
	}
	h.MaybeInstallCA(certPath)
	if got, _ := d.GetSetting("ca_install_status"); got != "installed" {
		t.Fatalf("settings changed on idempotent boot: %q", got)
	}

	// Diff: mismatched settings spawn (via hook) and persist installed+thumb.
	d.SetSetting("ca_thumbprint", "")
	d.SetSetting("ca_install_status", "")
	h.testInstallCA = func(string) error { return nil }
	h.MaybeInstallCA(certPath)
	waitForCASetting(t, d, "installed")
	if got, _ := d.GetSetting("ca_thumbprint"); got != thumb {
		t.Fatalf("thumbprint not persisted after install: %q", got)
	}
}

// TestInstallCAFailureIsAsync (CA-02) proves a failed install marks "failed"
// and never persists a thumbprint, without blocking the caller (the install
// runs on a goroutine).
func TestInstallCAFailureIsAsync(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("spawn path is only reachable on windows; non-windows persists skipped")
	}
	certPath := newTestCACert(t)
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.tlsCertPath = certPath
	sentinel := "injected install failure"
	h.testInstallCA = func(string) error { return errors.New(sentinel) }

	h.MaybeInstallCA(certPath) // must return immediately, never block

	waitForCASetting(t, d, "failed")
	if got, _ := d.GetSetting("ca_thumbprint"); got != "" {
		t.Fatalf("thumbprint persisted on failure: %q", got)
	}
}

// TestInstallCASuccess (CA-02) proves a successful install persists the
// thumbprint and "installed" from the background goroutine.
func TestInstallCASuccess(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("spawn path is only reachable on windows; non-windows persists skipped")
	}
	certPath := newTestCACert(t)
	thumb, err := caThumbprint(certPath)
	if err != nil {
		t.Fatalf("caThumbprint: %v", err)
	}
	d := newTestDB(t)
	defer d.Close()
	h := newTestNetworkHandler(t, d)
	h.tlsCertPath = certPath
	h.testInstallCA = func(string) error { return nil }

	h.MaybeInstallCA(certPath)

	waitForCASetting(t, d, "installed")
	if got, _ := d.GetSetting("ca_thumbprint"); got != thumb {
		t.Fatalf("thumbprint mismatch after install: got %q want %q", got, thumb)
	}
}