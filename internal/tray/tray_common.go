// Package tray owns the cross-platform system-tray presence: a shared menu
// loop, a four-entry canonical menu and an injectable backend seam. Platform
// details (Win32, GTK/AppIndicator, NSStatusBar, ...) live in the per-OS
// adapter files; this file has no build tag and compiles on every GOOS.
package tray

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"espejosync/internal/server"
)

// menuAction is the canonical entry selected from the tray menu. The disabled
// update entry exists as a named action but has no handler in the beta (plan 04
// owns D-24-11), so it can never fire a dead command.
type menuAction int

const (
	actionNone menuAction = iota
	actionOpenInterface
	actionAbout
	actionCheckUpdates
	actionExit
)

type menuEntry struct {
	label     string
	action    menuAction
	enabled   bool
	autostart bool // informational check mark read from the OS, never a command
}

// menuEntries is the single definition of the tray menu. "Buscar
// actualizaciones" is enabled in plan 04 (D-24-11): it runs the updater
// off the message loop, with explicit confirmation and SHA-256 verification.
var menuEntries = []menuEntry{
	{label: "Reabrir interfaz", action: actionOpenInterface, enabled: true},
	{label: "Acerca de", action: actionAbout, enabled: true},
	{label: "Buscar actualizaciones", action: actionCheckUpdates, enabled: true},
	{label: "Salir de la aplicación", action: actionExit, enabled: true},
}

type messageKind int

const (
	msgIconClick messageKind = iota
	msgMenuAction
	msgOpenInterface
	msgTaskbarCreated
	msgTimer
	msgQuit
)

type trayMessage struct {
	kind   messageKind
	action menuAction
}

// backend is the seam between the message loop and the OS. The production
// implementation calls the platform procs; tests inject a fake that records the
// NIM_ADD -> callback -> menu -> NIM_DELETE sequence without a real desktop.
type backend interface {
	notify(message uint32, tip string, alert bool) error
	nextMessage() (trayMessage, error)
	showMenu() (menuAction, error)
	showAbout(version string) error
	openURL(url string) error
	close() error
}

// trayState is the tray's view of the backend snapshot. Task 2 maps
// server.TrayState into it; the message loop itself stays decoupled from the
// server package so it can be tested with fake state.
type trayState struct {
	State   string
	Tooltip string
}

type loopConfig struct {
	version       string
	url           string
	snapshot      func() trayState
	onExit        func() error
	// confirmExit, cuando no es nil, se consulta antes de salir por "Salir".
	// Devuelve false (o error) para abortar la salida y seguir ejecutando;
	// así la guardia de cierre protege el proceso aunque el usuario pulse Salir.
	confirmExit   func() (bool, error)
	checkUpdates  func(ctx context.Context) (server.UpdateInfo, error)
	applyUpdate   func(ctx context.Context, info server.UpdateInfo) error
	confirmUpdate func(info server.UpdateInfo) bool
}

// tooltip stays within the 127-character szTip limit. Alerts add a short
// Spanish reason; no absolute path or network address is ever exposed.
func tooltip(version, state string) string {
	const maxTip = 127
	tip := "EspejoSync " + version
	if state != "" && state != "normal" {
		tip += " — " + state
	}
	if len(tip) > maxTip {
		tip = tip[:maxTip]
	}
	return tip
}

// dialogRunner runs a native dialog helper. It is a seam so tests can assert
// command construction without a desktop; production uses exec directly.
var dialogRunner = func(name string, args []string, env []string) error {
	cmd := exec.Command(name, args...)
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	return cmd.Run()
}

// darwinDialogScript reads the message from the ESPEJOSYNC_DIALOG_TEXT
// environment variable (AppleScript `system attribute`) so the text is NEVER
// interpolated into the script source: a message containing quotes or
// AppleScript syntax cannot break out into `do shell script`.
const darwinDialogScript = `display dialog (system attribute "ESPEJOSYNC_DIALOG_TEXT") with title "EspejoSync" buttons {"Aceptar"} default button 1`

// darwinDialogCommand builds the osascript invocation for a dialog. The
// message travels only in the environment, never in the script text.
func darwinDialogCommand(message string) (name string, args []string, env []string) {
	return "osascript", []string{"-e", darwinDialogScript}, []string{"ESPEJOSYNC_DIALOG_TEXT=" + message}
}

// showDialogDarwin shows a modal native dialog on macOS (best-effort: the
// caller falls back to the tooltip when osascript is absent or fails).
func showDialogDarwin(message string) error {
	name, args, env := darwinDialogCommand(message)
	if _, err := exec.LookPath(name); err != nil {
		return err
	}
	return dialogRunner(name, args, env)
}

// zenityDialogArgs builds the zenity invocation. The message is a single
// argv element — no shell ever sees it.
func zenityDialogArgs(message string) []string {
	return []string{"--info", "--title=EspejoSync", "--ok-label=Aceptar", "--text", message}
}

// showDialogLinux shows the message on Linux: zenity when present, then
// notify-send as fallback. Both are argv-only (no shell). The caller falls
// back to tooltip/title when neither helper is available or both fail.
func showDialogLinux(message string) error {
	if _, err := exec.LookPath("zenity"); err == nil {
		if err := dialogRunner("zenity", zenityDialogArgs(message), nil); err == nil {
			return nil
		}
	}
	if _, err := exec.LookPath("notify-send"); err == nil {
		return dialogRunner("notify-send", []string{"EspejoSync", message}, nil)
	}
	return fmt.Errorf("sin diálogo nativo disponible en esta plataforma")
}

// runLoop is platform-independent tray behaviour. It deliberately contains no
// syscall: every OS interaction goes through the injected backend.
func runLoop(be backend, cfg loopConfig) error {
	tip := tooltip(cfg.version, "")
	if err := be.notify(nimAdd, tip, false); err != nil {
		return err
	}
	for {
		m, err := be.nextMessage()
		if err != nil {
			return err
		}
		if m.kind == msgQuit {
			return nil
		}
		switch m.kind {
		case msgOpenInterface:
			// Default action on a left click: reopen the dashboard without
			// forcing the user through the menu (right click still opens it).
			if err := be.openURL(cfg.url); err != nil {
				return err
			}
		case msgIconClick, msgMenuAction:
			var action menuAction
			var err error
			if m.kind == msgIconClick {
				action, err = be.showMenu()
				if err != nil {
					return err
				}
			} else {
				action = m.action
			}
			switch action {
			case actionOpenInterface:
				if err := be.openURL(cfg.url); err != nil {
					return err
				}
			case actionAbout:
				if err := be.showAbout(cfg.version); err != nil {
					return err
				}
			case actionCheckUpdates:
				if cfg.checkUpdates == nil {
					continue
				}
				go func() {
					info, err := cfg.checkUpdates(context.Background())
					if err != nil {
						_ = be.showAbout("Error al buscar actualizaciones: " + err.Error())
						return
					}
					if strings.TrimSpace(info.URL) == "" {
						_ = be.showAbout("No hay actualizaciones disponibles.")
						return
					}
					if cfg.confirmUpdate != nil && !cfg.confirmUpdate(info) {
						return
					}
					if cfg.applyUpdate != nil {
						if err := cfg.applyUpdate(context.Background(), info); err != nil {
							_ = be.showAbout("Error al aplicar la actualización: " + err.Error())
						}
					}
				}()
			case actionExit:
				// Guardia de cierre: si el usuario pide Salir y hay una confirmExit
				// definida, se consulta antes de detener el servidor. Un `false` (o error)
				// aborta la salida y el bucle de mensajes sigue ejecutando.
				if cfg.confirmExit != nil {
					proceed, err := cfg.confirmExit()
					if err != nil || !proceed {
						continue
					}
				}
				if err := be.notify(nimDelete, "", false); err != nil {
					return err
				}
				if cfg.onExit != nil {
					if err := cfg.onExit(); err != nil {
						return err
					}
				}
				return nil
			}
		case msgTaskbarCreated:
			// explorer.exe was restarted: re-register the icon.
			if err := be.notify(nimAdd, tip, false); err != nil {
				return err
			}
		case msgTimer:
			if cfg.snapshot == nil {
				continue
			}
			st := cfg.snapshot()
			alert := st.State == "alerta"
			next := st.Tooltip
			if next == "" || len(next) > 127 {
				next = tooltip(cfg.version, st.State)
			}
			if next != tip || alert != currentAlert(be) {
				if err := be.notify(nimModify, next, alert); err != nil {
					return err
				}
				tip = next
			}
		}
	}
}

// currentAlert reads the last icon state recorded by the backend. The Win32
// backend keeps it in a field; fakes expose it the same way.
func currentAlert(be backend) bool {
	if s, ok := be.(interface{ isAlert() bool }); ok {
		return s.isAlert()
	}
	return false
}

// nimAdd/nimModify/nimDelete are declared in tray_windows.go on Windows and
// re-declared here? They are constants needed everywhere. Define them portably.
const (
	nimAdd    = 0
	nimModify = 1
	nimDelete = 2
)

// updateManifestURL is the URL of the published manifest for the current
// release channel. It defaults to the project's GitHub Releases "latest"
// manifest so "Buscar actualizaciones" works out of the box; override via
// the ESPEJOSYNC_UPDATE_MANIFEST_URL env var or build ldflags
// (-X espejosync/internal/tray.updateManifestURL=...).
var updateManifestURL = "https://github.com/MustangXPress7/espejosync/releases/latest/download/manifest.json"
