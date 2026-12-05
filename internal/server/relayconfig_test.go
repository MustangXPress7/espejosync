package server

import (
	"strings"
	"testing"
)

func TestValidateRelayRequestRequiresTokenAndHost(t *testing.T) {
	if err := validateRelayRequest(relayRequest{}); err == nil {
		t.Error("empty relayRequest should be rejected (missing token/host)")
	}
	if err := validateRelayRequest(relayRequest{Token: "bad\x01token", SubdomainHost: "ok.example.com"}); err == nil {
		t.Error("token containing control characters should be rejected")
	}
	if err := validateRelayRequest(relayRequest{Token: "a-valid-strong-token", SubdomainHost: "http://bad.example.com"}); err == nil {
		t.Error("subdomain host with scheme should be rejected")
	}
}

func TestValidateRelayRequestPorts(t *testing.T) {
	ok := relayRequest{Token: "a-valid-strong-token", SubdomainHost: "relay.example.com"}
	if err := validateRelayRequest(ok); err != nil {
		t.Fatalf("defaults should validate: %v", err)
	}

	badPort := ok
	badPort.BindPort = 70000
	if err := validateRelayRequest(badPort); err == nil {
		t.Error("bindPort 70000 should be rejected")
	}

	badVHost := ok
	badVHost.VhostHTTPPort = 0 // not set explicitly → defaults to 80; force negative
	badVHost.VhostHTTPPort = -1
	if err := validateRelayRequest(badVHost); err == nil {
		t.Error("negative vhost port should be rejected")
	}

	badDashboard := ok
	badDashboard.DashboardPort = 200000
	if err := validateRelayRequest(badDashboard); err == nil {
		t.Error("dashboardPort out of range should be rejected")
	}
}

func TestValidateRelayRequestDuplicatePorts(t *testing.T) {
	dup := relayRequest{Token: "a-valid-strong-token", SubdomainHost: "relay.example.com"}
	dup.BindPort = 7000
	dup.VhostHTTPPort = 7000
	if err := validateRelayRequest(dup); err == nil {
		t.Error("bindPort == vhostHTTPPort should be rejected")
	}
}

func TestValidateAllowPorts(t *testing.T) {
	if err := validateAllowPorts(""); err != nil {
		t.Errorf("empty allowPorts should be valid: %v", err)
	}
	if err := validateAllowPorts("8080"); err != nil {
		t.Errorf("single port should be valid: %v", err)
	}
	if err := validateAllowPorts("6000-6010,8080"); err != nil {
		t.Errorf("port list with range should be valid: %v", err)
	}
	if err := validateAllowPorts(" 1234 , 5432 "); err != nil {
		t.Errorf("whitespace-separated list should be valid: %v", err)
	}
	for _, bad := range []string{"0", "65536", "-1", "abc", "6000-6010,", "70000-70100", "9000-8000", ","} {
		if err := validateAllowPorts(bad); err == nil {
			t.Errorf("allowPorts %q should be rejected", bad)
		}
	}
}

func TestBuildFRPSConfigRendersEscapedToken(t *testing.T) {
	cfg := relayRequest{
		Token:         "tok\"with\\special",
		SubdomainHost: "frps.example.com",
		BindAddr:      "0.0.0.0",
		BindPort:      7000,
		VhostHTTPPort: 80,
		AllowPorts:    "6000-6010,8080",
	}
	out := buildFRPSConfig(cfg, `C:\data\relay.log`)
	for _, want := range []string{
		`bindAddr = "0.0.0.0"`,
		"bindPort = 7000",
		`auth.method = "token"`,
		`auth.token = "tok\\\"with\\\\special"`,
		`subDomainHost = "frps.example.com"`,
		"vhostHTTPPort = 80",
		`log.to = "C:\\data\\relay.log"`,
		`{ start = 6000, end = 6010 }`,
		`{ start = 8080, end = 8080 }`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("frps.toml missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "webServer") {
		t.Errorf("dashboard disabled must not emit webServer keys:\n%s", out)
	}
}

func TestBuildFRPSConfigDashboardLoopbackOnly(t *testing.T) {
	cfg := relayRequest{
		Token:         "a-valid-strong-token",
		SubdomainHost: "frps.example.com",
		DashboardPort: 7500,
	}
	out := buildFRPSConfig(cfg, "relay.log")
	if !strings.Contains(out, `webServer.addr = "127.0.0.1"`) {
		t.Errorf("dashboard must bind loopback only:\n%s", out)
	}
	if !strings.Contains(out, "webServer.port = 7500") {
		t.Errorf("dashboard port missing:\n%s", out)
	}
}

func TestBuildAllowPortsTable(t *testing.T) {
	if got := buildAllowPortsTable(""); got != "" {
		t.Errorf("empty should produce empty output, got %q", got)
	}
	if got := buildAllowPortsTable("8080"); got != "[ { start = 8080, end = 8080 } ]" {
		t.Errorf("single port: got %q", got)
	}
	want := "[ { start = 6000, end = 6010 }, { start = 8080, end = 8080 } ]"
	if got := buildAllowPortsTable("6000-6010, 8080 "); got != want {
		t.Errorf("list: got %q, want %q", got, want)
	}
}

func TestRelayDefaultsApplied(t *testing.T) {
	cfg := relayRequest{Token: "x", SubdomainHost: "h.example.com"}
	relayDefaults(&cfg)
	if cfg.BindAddr != "0.0.0.0" || cfg.BindPort != 7000 || cfg.VhostHTTPPort != 80 {
		t.Errorf("defaults not applied: %+v", cfg)
	}
}