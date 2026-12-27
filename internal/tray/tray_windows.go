//go:build windows
// +build windows

// Package tray owns the Windows system-tray presence: a hidden window, its
// message loop, the Shell_NotifyIconW icon and a four-entry popup menu. It uses
// Win32 through x/sys/windows LazyDLL procs only — no cgo, no third-party tray
// library. The message loop talks to a small backend interface so it can be
// exercised with fake syscalls instead of a real explorer.
package tray

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"espejosync/internal/server"

	"golang.org/x/sys/windows"
)

// Shell_NotifyIconW messages and flags.
const (
	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	trayIconID          = 1
	trayCallbackMessage = 0x8000 + 1 // WM_APP + 1

	wmDestroy       = 0x0002
	wmTimer         = 0x0113
	wmRButtonUp     = 0x0205
	wmLButtonUp     = 0x0202
	wmLButtonDBLCLK = 0x0203
	trayPollTimerID = 1
	trayPollEvery   = 5 * time.Second

	mfEnabled  = 0x00000000
	mfDisabled = 0x00000001
	mfString   = 0x00000000

	// MF_CHECKED / MF_UNCHECKED with MF_BYCOMMAND (zero) drive the informational
	// Autostart check mark without ever enabling a second decision path.
	mfChecked   = 0x00000008
	mfUnchecked = 0x00000000
	mfByCommand = 0x00000000

	tpmReturnCmd = 0x00000100

	imageIcon          = 1
	lrLoadFromFilename = 0x0010

	mbOK            = 0x00000000
	mbYesNo         = 0x00000004
	mbIconInfo      = 0x00000040
	mbIconQuestion  = 0x00000020
	idYes           = 6
	errorAlreadyReg = 1410
)

// NOTIFYICONDATAW is built by hand: x/sys/windows has no wrapper for shell
// tray APIs. Fields stop at szTip, which is the Windows 2000+ layout (296 bytes
// on amd64) and is all the flags below need. No NIF_GUID: that would tie the
// icon to the exe path and make it vanish after an update.
type notifyIconData struct {
	cbSize           uint32
	hwnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
}

// WNDCLASSEXW and MSG are likewise hand-built from the documented layouts.
type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x int32
	y int32
}

type windowMessage struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procCheckMenuItem          = user32.NewProc("CheckMenuItem")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procLoadImageW             = user32.NewProc("LoadImageW")
	procDestroyIcon            = user32.NewProc("DestroyIcon")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	procSetTimer               = user32.NewProc("SetTimer")
	procKillTimer              = user32.NewProc("KillTimer")
	procMessageBoxW            = user32.NewProc("MessageBoxW")
	procShellNotifyIcon        = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
)

func trayWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	if message == wmDestroy {
		procPostQuitMessage.Call(0)
		return 0
	}
	if message == trayCallbackMessage {
		// Windows delivers the tray callback synchronously (SendMessage) in
		// some cases, so it never lands in the GetMessage queue. Forward it
		// to ourselves, but only events the message loop acts on: re-posting
		// everything would re-queue unrecognised callbacks (e.g. WM_MOUSEMOVE)
		// forever, starving TrackPopupMenu. nextMessage must never dispatch a
		// trayCallbackMessage back here, or the same loop forms.
		if trayCallbackRecognized(lParam) {
			procPostMessageW.Call(hwnd, uintptr(trayCallbackMessage), wParam, lParam)
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

// trayCallbackRecognized reports whether a tray callback carries an event the
// message loop acts on. The mouse message is packed in the LOW word of lParam.
// Only recognised events are forwarded/re-posted; everything else is dropped so
// unrecognised callbacks can never re-queue themselves.
func trayCallbackRecognized(lParam uintptr) bool {
	switch uint16(lParam) {
	case wmLButtonUp, wmLButtonDBLCLK, wmRButtonUp:
		return true
	}
	return false
}

// The callback must stay reachable for the lifetime of the process: Go's
// syscall callback trampoline is not garbage collected while referenced here.
var trayWndProcCallback = syscall.NewCallback(trayWndProc)

type win32Backend struct {
	hwnd           uintptr
	taskbarCreated uint32
	iconNormal     uintptr
	iconAlert      uintptr
	alert          bool // last icon state published through NIM_*
}

func newWin32Backend(normalPath, alertPath string) (*win32Backend, error) {
	b := &win32Backend{}

	classPtr, err := windows.UTF16PtrFromString("EspejoSyncTrayWindow")
	if err != nil {
		return nil, err
	}
	taskbarPtr, err := windows.UTF16PtrFromString("TaskbarCreated")
	if err != nil {
		return nil, err
	}
	registered, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(taskbarPtr)))
	b.taskbarCreated = uint32(registered)

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   trayWndProcCallback,
		hInstance:     hInstance,
		lpszClassName: classPtr,
	}
	atom, _, lastErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		// ERROR_CLASS_ALREADY_EXISTS is fine: a second process still gets its
		// own hidden window and its own tray icon.
		if errno, ok := lastErr.(syscall.Errno); !ok || uintptr(errno) != errorAlreadyReg {
			return nil, fmt.Errorf("RegisterClassExW: %w", lastErr)
		}
	}

	b.hwnd, _, lastErr = procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(classPtr)),
		0,
		0,
		0, 0, 0, 0,
		0, 0, hInstance, 0,
	)
	if b.hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW: %w", lastErr)
	}

	b.iconNormal, err = loadIcon(normalPath)
	if err != nil {
		procDestroyWindow.Call(b.hwnd)
		return nil, err
	}
	b.iconAlert, err = loadIcon(alertPath)
	if err != nil {
		procDestroyIcon.Call(b.iconNormal)
		procDestroyWindow.Call(b.hwnd)
		return nil, err
	}
	return b, nil
}

func loadIcon(path string) (uintptr, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, _, lastErr := procLoadImageW.Call(
		0,
		uintptr(unsafe.Pointer(p)),
		imageIcon,
		0, 0,
		lrLoadFromFilename,
	)
	if h == 0 {
		return 0, fmt.Errorf("LoadImageW(%s): %w", path, lastErr)
	}
	return h, nil
}

func (b *win32Backend) isAlert() bool { return b.alert }

func (b *win32Backend) notify(message uint32, tip string, alert bool) error {
	icon := b.iconNormal
	if alert {
		icon = b.iconAlert
	}
	var data notifyIconData
	data.cbSize = uint32(unsafe.Sizeof(data))
	data.hwnd = b.hwnd
	data.uID = trayIconID
	data.uFlags = nifMessage | nifIcon | nifTip
	data.uCallbackMessage = trayCallbackMessage
	data.hIcon = icon
	text := utf16.Encode([]rune(tip))
	if len(text) >= len(data.szTip) {
		text = text[:len(data.szTip)-1]
	}
	copy(data.szTip[:], text)

	ret, _, lastErr := procShellNotifyIcon.Call(uintptr(message), uintptr(unsafe.Pointer(&data)))
	if ret == 0 {
		return fmt.Errorf("Shell_NotifyIconW(%d): %w", message, lastErr)
	}
	if message != nimDelete {
		b.alert = alert
	}
	return nil
}

func (b *win32Backend) nextMessage() (trayMessage, error) {
	for {
		var m windowMessage
		ret, _, lastErr := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if ret == uintptr(^uintptr(0)) {
			return trayMessage{}, fmt.Errorf("GetMessageW: %w", lastErr)
		}
		if ret == 0 { // WM_QUIT
			return trayMessage{kind: msgQuit}, nil
		}
		switch {
		case m.message == b.taskbarCreated && b.taskbarCreated != 0:
			return trayMessage{kind: msgTaskbarCreated}, nil
		case m.message == wmTimer && uintptr(m.wParam) == trayPollTimerID:
			return trayMessage{kind: msgTimer}, nil
		case m.message == trayCallbackMessage:
			// The mouse message is packed in the LOW word of lParam.
			switch uint16(m.lParam) {
			case wmLButtonUp, wmLButtonDBLCLK:
				return trayMessage{kind: msgOpenInterface}, nil
			case wmRButtonUp:
				// Classic tray idiom: open the context menu on button-up
				// only. Triggering on WM_RBUTTONDOWN/WM_CONTEXTMENU too would
				// open it before the button is released and let WM_RBUTTONUP
				// dismiss it, and fire showMenu repeatedly.
				return trayMessage{kind: msgIconClick}, nil
			}
			// Unrecognised callback (e.g. WM_MOUSEMOVE): drop it. Dispatching
			// it back to trayWndProc would re-post it forever and spin the
			// message loop, starving TrackPopupMenu.
			continue
		default:
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}

func (b *win32Backend) showMenu() (menuAction, error) {
	menu, _, lastErr := procCreatePopupMenu.Call()
	if menu == 0 {
		return actionNone, fmt.Errorf("CreatePopupMenu: %w", lastErr)
	}
	defer procDestroyMenu.Call(menu)

	// 24-02 (Q24-03): the Autostart indicator is merged into this same menu.
	// server.AutostartEnabled() reads the very HKCU Run value reported by
	// GET /api/settings/autostart — in process, with no HTTP poll from the tray
	// and no second authentication scheme.
	autostartOn, _ := server.AutostartEnabled()
	autostartLabel := "Autostart: inactivo"
	if autostartOn {
		autostartLabel = "Autostart: activo"
	}
	entries := make([]menuEntry, 0, len(menuEntries)+1)
	entries = append(entries, menuEntries[0])
	entries = append(entries, menuEntry{label: autostartLabel, action: actionNone, enabled: false, autostart: true})
	entries = append(entries, menuEntries[1:]...)

	ids := make(map[uintptr]menuAction, len(entries))
	for i, entry := range entries {
		label, err := windows.UTF16PtrFromString(entry.label)
		if err != nil {
			return actionNone, err
		}
		flags := uintptr(mfString)
		if !entry.enabled {
			flags |= mfDisabled
		}
		id := uintptr(i + 1)
		ret, _, lastErr := procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(label)))
		if ret == 0 {
			return actionNone, fmt.Errorf("AppendMenuW(%s): %w", entry.label, lastErr)
		}
		if entry.autostart {
			check := uintptr(mfUnchecked | mfByCommand)
			if autostartOn {
				check = uintptr(mfChecked | mfByCommand)
			}
			procCheckMenuItem.Call(menu, id, check)
		} else {
			ids[id] = entry.action
		}
	}

	var cursor point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
	// TrackPopupMenu requires the owner window to be foreground first, or the
	// popup stays stuck until the icon is clicked again (Win32 pitfall).
	procSetForegroundWindow.Call(b.hwnd)
	selected, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmReturnCmd,
		uintptr(cursor.x),
		uintptr(cursor.y),
		0,
		b.hwnd,
		0,
	)
	// Post a null message so the menu is dismissed properly and the icon
	// can be clicked again (classic Win32 tray pitfall).
	procPostMessageW.Call(b.hwnd, 0, 0, 0) // WM_NULL = 0
	if action, ok := ids[selected]; ok {
		return action, nil
	}
	return actionNone, nil // menu dismissed without a choice
}

func (b *win32Backend) showAbout(version string) error {
	text, err := windows.UTF16PtrFromString("EspejoSync " + version + "\nRed de custodia para equipos audiovisuales.")
	if err != nil {
		return err
	}
	caption, err := windows.UTF16PtrFromString("Acerca de EspejoSync")
	if err != nil {
		return err
	}
	procMessageBoxW.Call(b.hwnd, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(caption)), mbOK|mbIconInfo)
	return nil
}

func (b *win32Backend) openURL(url string) error {
	// Reuse the startup pattern from main.go: `cmd /c start` is reliable when
	// launched from a console or HKCU Run entry.
	cmd := exec.Command("cmd", "/c", "start", "", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func (b *win32Backend) close() error {
	_ = b.notify(nimDelete, "", false)
	if b.iconNormal != 0 {
		procDestroyIcon.Call(b.iconNormal)
	}
	if b.iconAlert != 0 {
		procDestroyIcon.Call(b.iconAlert)
	}
	procDestroyWindow.Call(b.hwnd)
	return nil
}

// procDestroyWindow is a proc alias kept separate from the notify helpers so
// the cleanup path stays readable.
var procDestroyWindow = user32.NewProc("DestroyWindow")

// extractIcon copies an embedded ICO to %TEMP% under a name derived from the
// SHA-256 of its content. An existing file of the same size is reused, so an
// icon currently loaded by another instance is never overwritten. Nothing is
// ever LoadLibrary'd from this directory (T-24-02).
func extractIcon(webFS embed.FS, name string) (string, error) {
	data, err := webFS.ReadFile("web/static/tray/" + name)
	if err != nil {
		return "", fmt.Errorf("read embedded %s: %w", name, err)
	}
	sum := sha256.Sum256(data)
	stem := name[:len(name)-len(filepath.Ext(name))]
	dst := filepath.Join(os.TempDir(), "espejosync-"+stem+"-"+hex.EncodeToString(sum[:8])+".ico")
	if info, err := os.Stat(dst); err == nil && info.Size() == int64(len(data)) {
		return dst, nil
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return "", fmt.Errorf("extract %s: %w", name, err)
	}
	return dst, nil
}

// Run blocks on the Win32 message loop. main.go calls it on Windows when the
// process is not headless; closing the browser tab therefore never stops the
// server — only the "Salir" menu entry does, via srv.Stop().
func Run(srv *server.Server, dashboardURL string, minimized bool, webFS embed.FS) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	normalPath, err := extractIcon(webFS, "tray_normal.ico")
	if err != nil {
		return err
	}
	alertPath, err := extractIcon(webFS, "tray_alert.ico")
	if err != nil {
		return err
	}

	be, err := newWin32Backend(normalPath, alertPath)
	if err != nil {
		return err
	}
	defer be.close()

	procSetTimer.Call(be.hwnd, trayPollTimerID, uintptr(trayPollEvery/time.Millisecond), 0)
	defer procKillTimer.Call(be.hwnd, trayPollTimerID)

	manifestURL := updateManifestURL
	if v := os.Getenv("ESPEJOSYNC_UPDATE_MANIFEST_URL"); strings.TrimSpace(v) != "" {
		manifestURL = strings.TrimSpace(v)
	}
	cfg := loopConfig{
		version: server.Version,
		url:     dashboardURL,
		// The backend decides normal/alerta; the 5-second WM_TIMER installed
		// above is the only thing that asks for a fresh verdict.
		snapshot: func() trayState {
			snap := srv.TraySnapshot()
			return trayState{State: snap.State, Tooltip: snap.Tooltip}
		},
		onExit: func() error {
			return srv.Stop()
		},
		// Guardia de cierre del bandeja: "Salir" pide confirmación antes de
		// detener el servidor, para no matar el proceso (y cualquier transferencia
		// en curso) sin que el usuario lo haya pedido explícitamente.
		confirmExit: func() (bool, error) {
			text := "Hay transferencias en curso. Si sales, se detendrá el servidor y cualquier transferencia en curso. ¿Salir de EspejoSync?"
			caption := "Salir de EspejoSync"
			textPtr, err := windows.UTF16PtrFromString(text)
			if err != nil {
				return false, err
			}
			captionPtr, err := windows.UTF16PtrFromString(caption)
			if err != nil {
				return false, err
			}
			ret, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(captionPtr)), mbYesNo|mbIconQuestion)
			return ret == idYes, nil
		},
		checkUpdates: func(ctx context.Context) (server.UpdateInfo, error) {
			if strings.TrimSpace(manifestURL) == "" {
				return server.UpdateInfo{}, fmt.Errorf("URL de manifiesto no configurada")
			}
			return server.CheckForUpdate(ctx, http.DefaultClient, manifestURL, server.Version)
		},
		applyUpdate: func(ctx context.Context, info server.UpdateInfo) error {
			return server.Apply(ctx, info, true)
		},
		confirmUpdate: func(info server.UpdateInfo) bool {
			text := "Hay una nueva versión disponible: " + info.Version + "\n¿Descargar e instalar ahora? La aplicación se reiniciará."
			textPtr, err := windows.UTF16PtrFromString(text)
			if err != nil {
				return false
			}
			captionPtr, err := windows.UTF16PtrFromString("Buscar actualizaciones")
			if err != nil {
				return false
			}
			ret, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(captionPtr)), mbYesNo|mbIconQuestion)
			return ret == idYes
		},
	}
	// --minimized only suppresses the startup browser pop-up (autostart): the
	// tray icon and the "Abrir interfaz" entry are still present.
	_ = minimized
	return runLoop(be, cfg)
}
