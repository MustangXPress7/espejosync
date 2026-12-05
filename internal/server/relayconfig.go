package server

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// relayRequest carries the embedded frps relay parameters shared by
// handleEnableRelay, launchRelayLocked and AutoEnableRelay; it mirrors the
// persisted relay_config body so the relay can be rebuilt after a restart.
type relayRequest struct {
	Token          string `json:"relay_token"`
	SubdomainHost  string `json:"relay_subdomain_host"`
	BindAddr       string `json:"relay_bind_addr,omitempty"`
	BindPort       int    `json:"relay_bind_port,omitempty"`
	VhostHTTPPort  int    `json:"relay_vhost_http_port,omitempty"`
	DashboardPort  int    `json:"relay_dashboard_port,omitempty"`
	AllowPorts     string `json:"relay_allow_ports,omitempty"`
}

// relayDefaults applies the documented defaults when a field is unset:
// bind on all interfaces (a relay is the exposed endpoint), bind port 7000,
// vhost HTTP port 80, dashboard disabled.
func relayDefaults(cfg *relayRequest) {
	if cfg.BindAddr == "" {
		cfg.BindAddr = "0.0.0.0"
	}
	if cfg.BindPort == 0 {
		cfg.BindPort = 7000
	}
	if cfg.VhostHTTPPort == 0 {
		cfg.VhostHTTPPort = 80
	}
	if cfg.DashboardPort == 0 {
		cfg.DashboardPort = 0
	}
}

// validateRelayRequest checks the relay parameters before building the config.
// Ports must be in 1..65535 and not collide with each other.
func validateRelayRequest(cfg relayRequest) error {
	if cfg.Token == "" {
		return errors.New("falta el token del relay (relay_token)")
	}
	if err := validateFRPSecret(cfg.Token); err != nil {
		return err
	}
	if err := validateSubDomainHost(cfg.SubdomainHost); err != nil {
		return errors.New("relay_subdomain_host inválido (solo hostname, sin esquema, puerto ni ruta)")
	}
	relayDefaults(&cfg)
	if err := validatePort(cfg.BindPort); err != nil {
		return errors.New("relay_bind_port inválido (1-65535)")
	}
	if err := validatePort(cfg.VhostHTTPPort); err != nil {
		return errors.New("relay_vhost_http_port inválido (1-65535)")
	}
	if cfg.DashboardPort != 0 {
		if err := validatePort(cfg.DashboardPort); err != nil {
			return errors.New("relay_dashboard_port inválido (0 o 1-65535)")
		}
	}
	if err := validateAllowPorts(cfg.AllowPorts); err != nil {
		return err
	}
	if cfg.BindPort == cfg.VhostHTTPPort ||
		(cfg.DashboardPort != 0 && cfg.BindPort == cfg.DashboardPort) ||
		(cfg.DashboardPort != 0 && cfg.VhostHTTPPort == cfg.DashboardPort) {
		return errors.New("los puertos del relay no pueden coincidir (bind/vhost/dashboard)")
	}
	return nil
}

func validatePort(p int) error {
	if p < 1 || p > 65535 {
		return errors.New("port out of range")
	}
	return nil
}

// validateAllowPorts checks an optional port/range list for TCP proxies, e.g.
// "6000-6010,8080". Empty string is valid (no TCP proxies allowed).
func validateAllowPorts(s string) error {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	for _, chunk := range strings.Split(s, ",") {
		if !validPortString(chunk) {
			return errors.New("relay_allow_ports inválido (usa '8080' o '6000-6010', separados por coma)")
		}
	}
	return nil
}

// validPortString matches a single port ("8080") or a range ("6000-6010").
func validPortString(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if strings.Contains(s, "-") {
		parts := strings.SplitN(s, "-", 2)
		if len(parts) != 2 {
			return false
		}
		a, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		b, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		return err1 == nil && err2 == nil && 1 <= a && a <= 65535 && 1 <= b && b <= 65535 && a <= b
	}
	n, err := strconv.Atoi(s)
	return err == nil && 1 <= n && n <= 65535
}

// buildFRPSConfig renders the frps.toml for an embedded relay: token auth,
// subdomain-based vhost routing and an optional loopback-only dashboard. The
// output is verified against the embedded binary before use (frps verify -c) —
// mirror of buildFRPConfig.
func buildFRPSConfig(cfg relayRequest, logTo string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "bindAddr = %q\n", cfg.BindAddr)
	fmt.Fprintf(&b, "bindPort = %d\n", cfg.BindPort)
	fmt.Fprintf(&b, "auth.method = \"token\"\n")
	fmt.Fprintf(&b, "auth.token = %q\n", tomlEscape(cfg.Token))
	fmt.Fprintf(&b, "subDomainHost = %q\n", cfg.SubdomainHost)
	fmt.Fprintf(&b, "vhostHTTPPort = %d\n", cfg.VhostHTTPPort)
	if cfg.DashboardPort != 0 {
		// Loopback-only: the dashboard shows relay metrics to the owner, not to
		// the internet (default user/password must not be exposed).
		fmt.Fprintf(&b, "webServer.addr = \"127.0.0.1\"\n")
		fmt.Fprintf(&b, "webServer.port = %d\n", cfg.DashboardPort)
	}
	if ports := buildAllowPortsTable(cfg.AllowPorts); ports != "" {
		fmt.Fprintf(&b, "allowPorts = %s\n", ports)
	}
	fmt.Fprintf(&b, "log.to = %q\n", logTo)
	fmt.Fprintf(&b, "log.level = \"info\"\n")
	return b.String()
}

// buildAllowPortsTable converts "6000-6010,8080" into the frp inline array
// `[{ start = 6000, end = 6010 }, { start = 8080, end = 8080 }]`. Empty input
// returns "" (no allowPorts key).
func buildAllowPortsTable(s string) string {
	items := []string{}
	for _, chunk := range strings.Split(s, ",") {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		if strings.Contains(chunk, "-") {
			p := strings.SplitN(chunk, "-", 2)
			a, _ := strconv.Atoi(strings.TrimSpace(p[0]))
			b, _ := strconv.Atoi(strings.TrimSpace(p[1]))
			items = append(items, fmt.Sprintf("{ start = %d, end = %d }", a, b))
		} else {
			n, _ := strconv.Atoi(chunk)
			items = append(items, fmt.Sprintf("{ start = %d, end = %d }", n, n))
		}
	}
	if len(items) == 0 {
		return ""
	}
	return "[ " + strings.Join(items, ", ") + " ]"
}