//go:build linux && !headless
// +build linux,!headless

package tray

import (
	"context"
	"embed"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"net/http"
	"os/exec"

	"github.com/getlantern/systray"

	"espejosync/internal/server"
)

// trayPollEvery is the Linux/macOS alert-poll cadence; mirrors the Windows
// WM_TIMER interval so the 5-second verdict behaves identically.
const trayPollEvery = 5 * time.Second

type linuxBackend struct {
	normalIcon []byte
	alertIcon  []byte
	alert      bool

	events   chan trayMessage
	done     chan struct{}
	quitOnce sync.Once

	mu       sync.Mutex
	quitDone bool
}

func (b *linuxBackend) isAlert() bool { return b.alert }

func (b *linuxBackend) notify(message uint32, tip string, alert bool) error {
	switch message {
	case nimDelete:
		b.quitOnce.Do(func() {
			b.quitDone = true
			close(b.done)
			systray.Quit()
		})
		return nil
	case nimAdd, nimModify:
		if alert {
			systray.SetIcon(b.alertIcon)
		} else {
			systray.SetIcon(b.normalIcon)
		}
		// SetTooltip is a no-op on Linux; keep the call for macOS parity and
		// for any future port that honours it. The alert reason travels through
		// SetTitle on Linux (SetTooltip never surfaces there).
		systray.SetTooltip(tip)
		if alert {
			systray.SetTitle(tip)
		} else {
			systray.SetTitle("")
		}
	}
	if message != nimDelete {
		b.alert = alert
	}
	return nil
}

func (b *linuxBackend) nextMessage() (trayMessage, error) {
	select {
	case m := <-b.events:
		return m, nil
	case <-b.done:
		return trayMessage{kind: msgQuit}, nil
	}
}

func (b *linuxBackend) showMenu() (menuAction, error) {
	// systray renders the menu natively; selections arrive through the
	// per-item ClickedCh goroutines as msgMenuAction messages. Nothing to do
	// here synchronously.
	return actionNone, nil
}

func (b *linuxBackend) showAbout(version string) error {
	// CR-01 (24.16 review): systray has no native message box on Linux and
	// SetTooltip is a no-op there, so the updater guidance routed here
	// (e.g. the AppImage download guidance) never reached the user. Show a
	// best-effort native dialog first (zenity, then notify-send); fall back
	// to the historical tooltip/title surface when no helper is available.
	// Windows keeps its untouched MessageBox.
	message := "EspejoSync " + version + "\nRed de custodia para equipos audiovisuales."
	if err := showDialogLinux(message); err != nil {
		systray.SetTooltip("EspejoSync " + version + " — Red de custodia para equipos audiovisuales.")
		systray.SetTitle("EspejoSync " + version)
	}
	return nil
}

func (b *linuxBackend) openURL(url string) error {
	// Reuse the startup pattern: xdg-open on Linux.
	return runOpen(url)
}

func (b *linuxBackend) close() error {
	b.quitOnce.Do(func() {
		b.quitDone = true
		close(b.done)
	})
	return nil
}

// Run blocks on the systray event loop. main.go calls it on Linux/macOS when
// the process is not headless; "Salir" drives the shared loop's exit path.
func Run(srv *server.Server, dashboardURL string, minimized bool, webFS embed.FS) error {
	normalBytes, err := webFS.ReadFile("web/static/tray/tray_normal.ico")
	if err != nil {
		return fmt.Errorf("read embedded tray_normal.ico: %w", err)
	}
	alertBytes, err := webFS.ReadFile("web/static/tray/tray_alert.ico")
	if err != nil {
		return fmt.Errorf("read embedded tray_alert.ico: %w", err)
	}

	be := &linuxBackend{
		normalIcon: normalBytes,
		alertIcon:  alertBytes,
		events:     make(chan trayMessage, 64),
		done:       make(chan struct{}),
	}

	manifestURL := updateManifestURL
	if v := os.Getenv("ESPEJOSYNC_UPDATE_MANIFEST_URL"); strings.TrimSpace(v) != "" {
		manifestURL = strings.TrimSpace(v)
	}

	cfg := loopConfig{
		version: server.Version,
		url:     dashboardURL,
		snapshot: func() trayState {
			snap := srv.TraySnapshot()
			return trayState{State: snap.State, Tooltip: snap.Tooltip}
		},
		onExit: func() error {
			return srv.Stop()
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
			// Native confirmation dialog is out of scope for the beta slice;
			// default to applying. A fuller dialog lands with the macOS backend.
			return true
		},
	}
	_ = minimized

	systray.Run(func() {
		// onReady: build the icon and the four canonical menu entries. The
		// autostart indicator is an informational, disabled checkbox entry
		// (AddMenuItemCheckbox is mandatory on Linux).
		systray.SetIcon(normalBytes)
		systray.SetTooltip("EspejoSync " + server.Version)

		autostartOn, _ := server.AutostartEnabled()
		autostartLabel := "Autostart: inactivo"
		if autostartOn {
			autostartLabel = "Autostart: activo"
		}

		mOpen := systray.AddMenuItem(menuEntries[0].label, "")
		mAbout := systray.AddMenuItem(menuEntries[1].label, "")
		mUpdate := systray.AddMenuItem(menuEntries[2].label, "")
		mExit := systray.AddMenuItem(menuEntries[3].label, "")

		mAuto := systray.AddMenuItemCheckbox(autostartLabel, "", autostartOn)
		mAuto.Disable()

		_ = mOpen
		_ = mAbout
		_ = mUpdate
		_ = mExit
		_ = mAuto

		// Wire per-item clicks into the shared loop as msgMenuAction.
		go func() {
			for range mOpen.ClickedCh {
				be.events <- trayMessage{kind: msgMenuAction, action: actionOpenInterface}
			}
		}()
		go func() {
			for range mAbout.ClickedCh {
				be.events <- trayMessage{kind: msgMenuAction, action: actionAbout}
			}
		}()
		go func() {
			for range mUpdate.ClickedCh {
				be.events <- trayMessage{kind: msgMenuAction, action: actionCheckUpdates}
			}
		}()
		go func() {
			for range mExit.ClickedCh {
				be.events <- trayMessage{kind: msgMenuAction, action: actionExit}
			}
		}()

		// 5-second alert poll, mirroring the Windows WM_TIMER.
		go func() {
			ticker := time.NewTicker(trayPollEvery)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					be.events <- trayMessage{kind: msgTimer}
				case <-be.done:
					return
				}
			}
		}()

		_ = runLoop(be, cfg)
	}, func() {
		// systray onExit: nothing extra; runLoop already drove srv.Stop.
	})

	return nil
}

// runOpen launches the OS default handler for a URL.
func runOpen(url string) error {
	return exec.Command("xdg-open", url).Start()
}
