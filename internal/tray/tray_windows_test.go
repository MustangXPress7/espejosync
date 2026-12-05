//go:build windows
// +build windows

package tray

import (
	"strings"
	"testing"
)

// TestTrayCallbackRecognized pins which tray callbacks are forwarded to the
// message loop. Only these events are re-posted; everything else (notably
// WM_MOUSEMOVE 0x200, which the shell floods) must be dropped, otherwise
// trayWndProc re-posts it forever and starves TrackPopupMenu so no menu item
// can be selected. The mouse message is in the LOW word of lParam.
func TestUpdateManifestURLDefault(t *testing.T) {
	if strings.TrimSpace(updateManifestURL) == "" {
		t.Fatal("updateManifestURL must not be empty: 'Buscar actualizaciones' would be disabled")
	}
	if !strings.HasPrefix(updateManifestURL, "https://") {
		t.Fatalf("updateManifestURL must be an https URL, got %q", updateManifestURL)
	}
}

func TestTrayCallbackRecognized(t *testing.T) {
	const (
		wmMouseMove   = 0x0200
		wmLButtonDown = 0x0201
		wmRButtonDown = 0x0204
		wmContextMenu = 0x007B
	)
	recognized := []uintptr{wmLButtonUp, wmLButtonDBLCLK, wmRButtonUp}
	for _, lParam := range recognized {
		if !trayCallbackRecognized(lParam) {
			t.Errorf("trayCallbackRecognized(%#x)=false want true", lParam)
		}
	}
	dropped := []uintptr{wmMouseMove, wmLButtonDown, wmRButtonDown, wmContextMenu, 0, 0xFFFF}
	for _, lParam := range dropped {
		if trayCallbackRecognized(lParam) {
			t.Errorf("trayCallbackRecognized(%#x)=true want false (unrecognised callbacks must be dropped)", lParam)
		}
	}
	// A recognised event in the HIGH word must not count; only the LOW word holds the mouse message.
	if trayCallbackRecognized(uintptr(wmRButtonUp) << 16) {
		t.Error("recognised event in HIGH word must not count; mouse message is in LOW word of lParam")
	}
}
