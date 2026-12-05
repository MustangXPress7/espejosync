package server

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// hostnameRe matches ASCII hostnames: lowercase DNS labels up to 63 chars,
// no scheme, port, path, or empty labels. Input must be pre-normalized
// (lower-cased, trailing dot trimmed).
var hostnameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// validateSubDomainHost validates the frps subdomainHost (e.g. "frps.example.com").
// The canonical form of a host is TrimSpace → ToLower → TrimSuffix("."); callers
// that derive URLs, persist or rotate must apply the same normalization.
func validateSubDomainHost(s string) error {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimSuffix(s, ".")
	if s == "" || len(s) > 253 {
		return errors.New("subDomainHost inválido (solo hostname, sin esquema, puerto ni ruta)")
	}
	if !hostnameRe.MatchString(s) {
		return errors.New("subDomainHost inválido (solo hostname, sin esquema, puerto ni ruta)")
	}
	return nil
}

// validateFRPSecret rejects control characters that break or inject TOML.
func validateFRPSecret(tok string) error {
	for _, r := range tok {
		if r < 0x20 || r == 0x7F {
			return errors.New("el token FRP no puede contener caracteres de control")
		}
	}
	return nil
}

// tomlEscape escapes the two characters that terminate a TOML basic string.
// Backslash must be escaped before the quote so the quote-escape survives.
func tomlEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

// deriveFRPSubdomain builds the stable public subdomain for this instance.
// gen == 0 → usuario-espejosync-<instanceID> (51 chars, fits the 63-char DNS label limit).
// gen > 0 → rotated identity: same base + generation suffix (baja/rotación sin tocar DNS).
func deriveFRPSubdomain(instanceID string, gen int) string {
	base := "usuario-espejosync-" + instanceID
	if gen > 0 {
		return fmt.Sprintf("%s-%d", base, gen)
	}
	return base
}

// buildFRPConfig renders the frpc.toml for an http proxy with token auth.
// The output is verified against the embedded binary before use (frpc verify -c).
func buildFRPConfig(serverAddr string, serverPort int, token, proxyName string, localPort int, subdomain string) string {
	return fmt.Sprintf(`serverAddr = %q
serverPort = %d

auth.method = "token"
auth.token = %q

[[proxies]]
name = %q
type = "http"
localIP = "127.0.0.1"
localPort = %d
subdomain = %q
`, serverAddr, serverPort, tomlEscape(token), proxyName, localPort, subdomain)
}

// buildTunnelURL derives the public URL of the tunnel. The port is omitted
// when the vhost port is unset (0) or the default HTTP port (80).
func buildTunnelURL(subdomain, host string, vhostPort int) string {
	u := "http://" + subdomain + "." + host
	if vhostPort != 0 && vhostPort != 80 {
		u += fmt.Sprintf(":%d", vhostPort)
	}
	return u
}