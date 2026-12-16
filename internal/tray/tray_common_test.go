package tray

import (
	"strings"
	"testing"
)

// fakeBackend records the high-level OS operations the message loop asks
// for. It lets the tray slice be tested with no desktop and no real window.
type fakeBackend struct {
	events   []string
	messages []trayMessage
	actions  []menuAction
	tip      string
	addTip   string
	alert    bool
}

func (f *fakeBackend) isAlert() bool { return f.alert }

func (f *fakeBackend) notify(message uint32, tip string, alert bool) error {
	switch message {
	case nimAdd:
		f.events = append(f.events, "NIM_ADD")
		f.addTip = tip
	case nimModify:
		f.events = append(f.events, "NIM_MODIFY")
	case nimDelete:
		f.events = append(f.events, "NIM_DELETE")
	}
	f.tip = tip
	f.alert = alert
	return nil
}

func (f *fakeBackend) nextMessage() (trayMessage, error) {
	if len(f.messages) == 0 {
		return trayMessage{kind: msgQuit}, nil
	}
	m := f.messages[0]
	f.messages = f.messages[1:]
	return m, nil
}

func (f *fakeBackend) showMenu() (menuAction, error) {
	f.events = append(f.events, "menu")
	if len(f.actions) == 0 {
		return actionNone, nil
	}
	a := f.actions[0]
	f.actions = f.actions[1:]
	return a, nil
}

func (f *fakeBackend) showAbout(version string) error {
	f.events = append(f.events, "about:"+version)
	return nil
}

func (f *fakeBackend) openURL(url string) error {
	f.events = append(f.events, "open:"+url)
	return nil
}

func (f *fakeBackend) close() error { return nil }

func hasEvent(events []string, want string) bool {
	for _, e := range events {
		if e == want {
			return true
		}
	}
	return false
}

// TestTrayMenuAboutAndExit exercises the tracer path end to end behind the
// injectable seam: NIM_ADD, icon callback, Acerca de (version), icon callback,
// Salir, NIM_DELETE and srv.Stop() through the onExit callback.
func TestTrayMenuAboutAndExit(t *testing.T) {
	stopped := false
	be := &fakeBackend{
		messages: []trayMessage{{kind: msgIconClick}, {kind: msgIconClick}},
		actions:  []menuAction{actionAbout, actionExit},
	}
	cfg := loopConfig{
		version: "beta 0.1.0",
		url:     "http://localhost:9595/",
		onExit: func() error {
			stopped = true
			return nil
		},
	}
	if err := runLoop(be, cfg); err != nil {
		t.Fatal(err)
	}
	if !hasEvent(be.events, "NIM_ADD") {
		t.Errorf("expected NIM_ADD, got %v", be.events)
	}
	if !hasEvent(be.events, "about:beta 0.1.0") {
		t.Errorf("expected Acerca de with the beta literal, got %v", be.events)
	}
	if !hasEvent(be.events, "NIM_DELETE") {
		t.Errorf("expected NIM_DELETE on Salir, got %v", be.events)
	}
	if !stopped {
		t.Error("expected Salir to stop the server")
	}
	if !strings.Contains(be.addTip, "beta 0.1.0") {
		t.Errorf("expected the version in the NIM_ADD tooltip, got %q", be.addTip)
	}
}

// TestTrayMenuOpenInterface proves the menu reuses the dashboard URL instead
// of inventing a second navigation surface.
func TestTrayMenuOpenInterface(t *testing.T) {
	be := &fakeBackend{
		messages: []trayMessage{{kind: msgIconClick}},
		actions:  []menuAction{actionOpenInterface},
	}
	if err := runLoop(be, loopConfig{version: "beta 0.1.0", url: "http://localhost:9595/"}); err != nil {
		t.Fatal(err)
	}
	if !hasEvent(be.events, "open:http://localhost:9595/") {
		t.Errorf("expected the dashboard URL to be opened, got %v", be.events)
	}
}

// TestTrayTaskbarCreatedReaddsIcon covers the explorer-restart recovery.
func TestTrayTaskbarCreatedReaddsIcon(t *testing.T) {
	be := &fakeBackend{messages: []trayMessage{{kind: msgTaskbarCreated}}}
	if err := runLoop(be, loopConfig{version: "beta 0.1.0"}); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range be.events {
		if e == "NIM_ADD" {
			count++
		}
	}
	if count != 2 {
		t.Errorf("expected the icon to be re-added after TaskbarCreated, got %d adds (%v)", count, be.events)
	}
}

// TestTrayMenuShape pins the four canonical entries and the fact that the
// update entry is disabled with a visible reason (INV-13).
func TestTrayMenuShape(t *testing.T) {
	if len(menuEntries) != 4 {
		t.Fatalf("expected four menu entries, got %d", len(menuEntries))
	}
	want := []string{"Reabrir interfaz", "Acerca de", "Buscar actualizaciones", "Salir"}
	for i, label := range want {
		if !strings.HasPrefix(menuEntries[i].label, label) {
			t.Errorf("entry %d: expected label starting with %q, got %q", i, label, menuEntries[i].label)
		}
	}
	if !menuEntries[2].enabled {
		t.Error("Buscar actualizaciones must be enabled in plan 04 (D-24-11)")
	}
	if strings.Contains(menuEntries[2].label, "Próximamente") {
		t.Error("the enabled entry must not show the Próximamente reason")
	}
}

// TestTraySalirRespetaConfirmExit cierra la guardia de cierre del bandeja:
// confirmExit=false aborta la salida sin invocar onExit; confirmExit=true
// procede con onExit (srv.Stop en producción).
func TestTraySalirRespetaConfirmExit(t *testing.T) {
	cases := []struct {
		name      string
		confirm   bool
		wantStop  bool
	}{
		{"usuario cancela Salir", false, false},
		{"usuario confirma Salir", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stopped := false
			be := &fakeBackend{
				messages: []trayMessage{{kind: msgIconClick}},
				actions:  []menuAction{actionExit},
			}
			cfg := loopConfig{
				version:    "beta 0.1.0",
				url:        "http://localhost:9595/",
				confirmExit: func() (bool, error) { return tc.confirm, nil },
				onExit:    func() error { stopped = true; return nil },
			}
			if err := runLoop(be, cfg); err != nil {
				t.Fatal(err)
			}
			if stopped != tc.wantStop {
				t.Errorf("confirmExit=%v: stopped=%v, want %v", tc.confirm, stopped, tc.wantStop)
			}
		})
	}
}

// TestDarwinDialogCommandNeverInterpolatesMessage pins the CR-01 safety
// contract: the darwin dialog message (which can carry updater guidance
// text) must travel via the environment, never interpolated into the
// AppleScript source where a quote could break out into `do shell script`.
func TestDarwinDialogCommandNeverInterpolatesMessage(t *testing.T) {
	hostile := `Error: "; do shell script \"id\"; "`
	name, args, env := darwinDialogCommand(hostile)
	if name != "osascript" {
		t.Fatalf("expected osascript, got %q", name)
	}
	if len(args) != 2 || args[0] != "-e" {
		t.Fatalf("expected [-e script], got %v", args)
	}
	if strings.Contains(args[1], hostile) || strings.Contains(args[1], "do shell script") {
		t.Fatalf("message must never be interpolated into the AppleScript source: %q", args[1])
	}
	if len(env) != 1 || env[0] != "ESPEJOSYNC_DIALOG_TEXT="+hostile {
		t.Fatalf("message must travel verbatim in the dialog env, got %v", env)
	}
}

// TestLinuxDialogArgsPassMessageAsSingleArgv pins the linux side of CR-01:
// zenity receives the message as exactly one argv element, so shell
// metacharacters in updater guidance can never be interpreted.
func TestLinuxDialogArgsPassMessageAsSingleArgv(t *testing.T) {
	hostile := `Error: $(rm -rf ~); "; reboot`
	args := zenityDialogArgs(hostile)
	if len(args) == 0 || args[len(args)-1] != hostile {
		t.Fatalf("message must be the final argv element verbatim, got %v", args)
	}
	if args[0] != "--info" {
		t.Fatalf("expected zenity --info, got %v", args)
	}
}

// TestTrayTooltipLimit guards the 127-character szTip contract.
func TestTrayTooltipLimit(t *testing.T) {
	got := tooltip("beta 0.1.0", strings.Repeat("x", 500))
	if len(got) > 127 {
		t.Errorf("tooltip length %d exceeds the szTip limit", len(got))
	}
	if !strings.HasPrefix(got, "EspejoSync beta 0.1.0") {
		t.Errorf("tooltip must start with the version, got %q", got)
	}
}

// TestTrayPollSwitchesIconOnceOnly proves the 5-second tick asks the backend
// for a snapshot and issues NIM_MODIFY only on an actual state change — a
// second alert tick must not repaint the icon (Q24-04).
func TestTrayPollSwitchesIconOnceOnly(t *testing.T) {
	states := []trayState{
		{State: "normal", Tooltip: "EspejoSync beta 0.1.0"},
		{State: "alerta", Tooltip: "EspejoSync beta 0.1.0 — túnel caído"},
		{State: "alerta", Tooltip: "EspejoSync beta 0.1.0 — túnel caído"},
	}
	index := 0
	be := &fakeBackend{
		messages: []trayMessage{{kind: msgTimer}, {kind: msgTimer}, {kind: msgTimer}},
	}
	cfg := loopConfig{
		version: "beta 0.1.0",
		snapshot: func() trayState {
			s := states[index]
			index++
			return s
		},
	}
	if err := runLoop(be, cfg); err != nil {
		t.Fatal(err)
	}
	modifies := 0
	for _, e := range be.events {
		if e == "NIM_MODIFY" {
			modifies++
		}
	}
	if modifies != 1 {
		t.Errorf("expected exactly one NIM_MODIFY on state change, got %d (%v)", modifies, be.events)
	}
	if !be.alert {
		t.Error("expected the alert icon after the snapshot turned to alerta")
	}
	if !strings.Contains(be.tip, "túnel caído") {
		t.Errorf("expected the alert reason in the tooltip, got %q", be.tip)
	}
}
