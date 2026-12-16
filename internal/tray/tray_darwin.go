//go:build darwin && !headless
// +build darwin,!headless

// Package tray — macOS backend. Since 24.16 EspejoSync ships as an ad-hoc
// signed .app bundle (Contents/MacOS/espejosync) inside a .dmg — deliberately
// without LSUIElement (post-UAT polish, backlog §A1 research), so the process
// still shows a Dock icon. Known limitation: the menu-bar icon may render
// slightly soft because the embedded .ico is rasterised by NSStatusBar. Both
// are accepted for the beta (D-24.1-08) and are validated by the dedicated
// UAT scenario in plan 05.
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

// trayPollEvery is the macOS alert-poll cadence; mirrors the Windows WM_TIMER
// interval so the 5-second verdict behaves identically.
const trayPollEvery = 5 * time.Second

type darwinBackend struct {
	normalIcon []byte
	alertIcon  []byte
	alert      bool

	events   chan trayMessage
	done     chan struct{}
	quitOnce sync.Once

	mu       sync.Mutex
	quitDone bool
}

func (b *darwinBackend) isAlert() bool { return b.alert }

func (b *darwinBackend) notify(message uint32, tip string, alert bool) error {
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
		// SetTooltip is fully supported on macOS (unlike Linux): publish the
		// alert reason here, capped at 127 chars by tooltip() in the shared loop.
		systray.SetTooltip(tip)
	}
	if message != nimDelete {
		b.alert = alert
	}
	return nil
}

func (b *darwinBackend) nextMessage() (trayMessage, error) {
	select {
	case m := <-b.events:
		return m, nil
	case <-b.done:
		return trayMessage{kind: msgQuit}, nil
	}
}

func (b *darwinBackend) showMenu() (menuAction, error) {
	// systray renders the menu natively; selections arrive through the
	// per-item ClickedCh goroutines as msgMenuAction messages.
	return actionNone, nil
}

func (b *darwinBackend) showAbout(version string) error {
	// CR-01 (24.16 review): the tooltip alone is never seen on macOS, so the
	// updater guidance routed here (e.g. `brew upgrade --cask espejosync`)
	// appeared dead. Show a best-effort native dialog first; fall back to
	// the historical tooltip when osascript is absent or fails. Windows
	// keeps its untouched MessageBox.
	message := "EspejoSync " + version + "\nRed de custodia para equipos audiovisuales."
	if err := showDialogDarwin(message); err != nil {
		systray.SetTooltip("EspejoSync " + version + " — Red de custodia para equipos audiovisuales.")
	}
	return nil
}

func (b *darwinBackend) openURL(url string) error {
	return runOpen(url)
}

func (b *darwinBackend) close() error {
	b.quitOnce.Do(func() {
		b.quitDone = true
		close(b.done)
	})
	return nil
}

// Run blocks on the systray event loop. main.go calls it on macOS when the
// process is not headless; "Salir" drives the shared loop's exit path.
func Run(srv *server.Server, dashboardURL string, minimized bool, webFS embed.FS) error {
	normalBytes, err := webFS.ReadFile("web/static/tray/tray_normal.ico")
	if err != nil {
		return fmt.Errorf("read embedded tray_normal.ico: %w", err)
	}
	alertBytes, err := webFS.ReadFile("web/static/tray/tray_alert.ico")
	if err != nil {
		return fmt.Errorf("read embedded tray_alert.ico: %w", err)
	}

	be := &darwinBackend{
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
			return true
		},
	}
	_ = minimized

	systray.Run(func() {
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
		// systray onExit
	})

	return nil
}

func runOpen(url string) error {
	return exec.Command("open", url).Start()
}