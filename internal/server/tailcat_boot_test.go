package server

// First-run Tailcat readiness (bug recorded 2026-11-04 / TODO 20261105):
// a persisted address used to read as "active" while the tunnel was stopped,
// so the first invite carried a dead route and needed a manual stop/start.

import "testing"

func testTailcatHandler(t *testing.T) (*NetworkHandler, *tailcatManager, *int) {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	h := &NetworkHandler{database: d, port: 9091}
	tm := &tailcatManager{h: h}
	calls := new(int)
	tm.testStart = func() error { *calls++; return nil }
	h.tailcat = tm
	return h, tm, calls
}

func TestTailcatAddrForInviteStartsStoppedTunnel(t *testing.T) {
	h, _, calls := testTailcatHandler(t)
	// A previous run persisted the identity but the tunnel is not running.
	if err := h.database.SetSetting(tailcatAddrSetting, "tcpSTALE.example"); err != nil {
		t.Fatal(err)
	}

	got := h.TailcatAddrForInvite()
	if *calls != 1 {
		t.Fatalf("tailcat Start called %d times, want 1", *calls)
	}
	if got == "tcpSTALE.example" {
		t.Fatalf("invite must not reuse a stale stopped address, got %q", got)
	}
	if got == "" {
		t.Fatal("invite must carry the freshly started tunnel address")
	}
}

func TestTailcatAddrForInviteKeepsRunningTunnel(t *testing.T) {
	h, tm, calls := testTailcatHandler(t)
	tm.running = true
	tm.addr = "tcpLIVE.example"

	if got := h.TailcatAddrForInvite(); got != "tcpLIVE.example" {
		t.Fatalf("running tunnel address = %q, want tcpLIVE.example", got)
	}
	if *calls != 0 {
		t.Fatalf("a running tunnel must not be restarted, got %d Start calls", *calls)
	}
}

func TestEnsureTailcatIdentityAtBootStartsOnFirstRun(t *testing.T) {
	h, _, calls := testTailcatHandler(t)
	if got := h.tailcat.Addr(); got != "" {
		t.Fatalf("fresh install must have no persisted address, got %q", got)
	}

	h.ensureTailcatIdentityAtBoot()
	if *calls != 1 {
		t.Fatalf("boot must start Tailcat once on first run, got %d Start calls", *calls)
	}
	if h.tailcat.Addr() == "" {
		t.Fatal("boot must leave a usable Tailcat address for the first invite")
	}
}
