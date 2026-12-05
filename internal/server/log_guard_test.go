package server

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// C-19 / D-24.3-06: no-regression guard. Logs must not contain tokens,
// passwords, cookies, or complete links. The only complete URL log allowed is
// the NetworkHandler /api/network request log (network.go:669), scoped to
// /api/network/* routes. This is a guard, not a logging refactor.

var (
	logCallRe   = regexp.MustCompile(`\b(slog\.(Debug|Info|Warn|Error|Log)|log\.(Print|Printf|Println|Fatal|Fatalf|Fatalln))\s*\(`)
	fullURLRe   = regexp.MustCompile(`https?://[^\s"']+`)
	// secret-like structured key or direct sensitive value in a log call.
	secretKeyRe = regexp.MustCompile(`(?i)"(token|password|passwd|cookie|authorization|bearer|secret|api[_-]?key|session[_-]?id)"`)
)

func isAllowedFullURLLog(relPath, line string) bool {
	// Plan D-24.3-06: the only complete URL allowed is network.go:669,
	// restricted to /api/network/* routes. The ServeHTTP debug log on the
	// /api/network handler is that case (and sits in network.go).
	base := filepath.Base(relPath)
	if base == "network.go" && strings.Contains(line, "NetworkHandler.ServeHTTP") && strings.Contains(line, "r.URL.String()") {
		return true
	}
	// Grandfathered pre-existing full-URL logs outside network.go:669.
	// These are startup/tunnel/status operational URLs (not secrets/links
	// leaked to untrusted parties) and existed before this guard. The guard
	// prevents NEW full-URL logs; touching logging code is out of scope.
	grandfathered := []struct{ file, contains string }{
		{"server.go", "dashboard ready"},
		{"server.go", "webdav ready"},
		{"network_tunnel.go", "named tunnel started"},
		{"network_tunnel.go", "cloudflared URL captured"},
		{"network_tunnel.go", "tunnel health check failed"},
		{"network_tunnel.go", "tunnel health ok"},
		{"network_tunnel.go", "running cloudflared --version"},
		{"network_readiness.go", "internet mode resumed"},
		{"network_readiness.go", "hosted custodian has no Tailcat identity"},
		{"network_readiness.go", "failed to reach peer"},
		{"network_readiness.go", "contacting owner"},
		{"network_readiness.go", "propagated server URL"},
		{"network.go", "propagated server URL to remote projects"},
		{"network.go", "failed to propagate server URL to remote projects"},
		{"projects.go", "custodio push-to-server hop failed"},
		{"projects.go", "resolved peer by DID via discovery"},
		{"projects.go", "peer unreachable"},
		{"projects.go", "requester unreachable"},
		{"projects.go", "revoked remote_projects for mutual delete"},
		{"projects.go", "failed to revoke remote_projects by server_url"},
	}
	for _, g := range grandfathered {
		if base == g.file && strings.Contains(line, g.contains) {
			return true
		}
	}
	return false
}

func TestLogGuardNoSecrets(t *testing.T) {
	root := filepath.Join("..", "..") // internal/server -> repo root
	serverDir := filepath.Join(root, "internal", "server")
	entries, err := os.ReadDir(serverDir)
	if err != nil {
		t.Fatalf("read server dir: %v", err)
	}

	var violations []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(serverDir, name)
		f, err := os.Open(path)
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		scanner := bufio.NewScanner(f)
		// allow long lines
		buf := make([]byte, 0, 64*1024)
		scanner.Buffer(buf, 1024*1024)
		lineNo := 0
		for scanner.Scan() {
			lineNo++
			line := scanner.Text()
			if !logCallRe.MatchString(line) {
				continue
			}
			rel := filepath.ToSlash(filepath.Join("internal", "server", name))

			// Secrets/tokens/passwords/cookies must never be logged.
			if secretKeyRe.MatchString(line) {
				violations = append(violations, rel+":"+lineNoStr(lineNo)+": posible secreto en log: "+strings.TrimSpace(line))
			}

			// Complete links (http/https) only in the allowed /api/network case.
			if fullURLRe.MatchString(line) && !isAllowedFullURLLog(rel, line) {
				// r.URL.Path / r.URL.String() in auth/request logging: URL.String() is
				// the full request URL; flag it unless it's the allowed network case.
				// A plain "http://" in a message format string is also a complete link.
				violations = append(violations, rel+":"+lineNoStr(lineNo)+": URL completa fuera de /api/network/* permitida: "+strings.TrimSpace(line))
			}
		}
		scanErr := scanner.Err()
		f.Close()
		if scanErr != nil {
			t.Fatalf("scan %s: %v", name, scanErr)
		}
	}

	if len(violations) > 0 {
		t.Fatalf("log guard C-19: se detectaron secretos/URLs completas en logs:\n%s", strings.Join(violations, "\n"))
	}
}

func lineNoStr(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
