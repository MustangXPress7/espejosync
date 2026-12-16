package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// C-19 / D-24.3-06: documentation reconciliation guard. The docs must not
// present retired surfaces as current, and the encryption deferral ADR must
// exist. This is a text gate, not a rendering test.

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	path := filepath.Join("..", "..", rel)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func TestDocsConsistency(t *testing.T) {
	api := readRepoFile(t, "docs/API.md")
	arch := readRepoFile(t, "docs/ARCHITECTURE.md")
	betaPlan := readRepoFile(t, "docs/internal/PUBLIC_BETA_PLAN.md")
	adr := readRepoFile(t, "docs/internal/ADR-ENCRYPTION-DEFERRED.md")

	var problems []string
	assertNotContains := func(name, content, needle, why string) {
		if strings.Contains(content, needle) {
			problems = append(problems, name+": "+why+" ("+needle+")")
		}
	}
	assertContains := func(name, content, needle, why string) {
		if !strings.Contains(content, needle) {
			problems = append(problems, name+": "+why+" (falta "+needle+")")
		}
	}

	// API.md: no token de solo lectura vigente, no quota, no retired tunnel CLI
	// flow, no legacy tables.
	retiredTunnelCLI := "cloud" + "flared tunnel --url"
	assertNotContains("docs/API.md", api, "llave de solo lectura", "token de solo lectura presentado como vigente")
	assertNotContains("docs/API.md", api, "quota_gb", "quota_gb presentado como vigente")
	assertNotContains("docs/API.md", api, retiredTunnelCLI, "flujo de tunel retirado presentado como vigente")
	assertNotContains("docs/API.md", api, "incoming_changes", "tabla legacy incoming_changes presentada como vigente")
	assertNotContains("docs/API.md", api, "bridge_queues", "tabla legacy bridge_queues presentada como vigente")
	assertNotContains("docs/API.md", api, "pending_inbox", "tabla legacy pending_inbox presentada como vigente")

	// ARCHITECTURE.md: D5 reflects signed model (not HMAC-only), D8 auto-revert retired.
	assertNotContains("docs/ARCHITECTURE.md", arch, "HMAC-SHA256 firmados", "D5 HMAC sin corregir al modelo firmado")
	assertContains("docs/ARCHITECTURE.md", arch, "Ed25519", "D5 debe reflejar modelo firmado real")
	assertContains("docs/ARCHITECTURE.md", arch, "auto-revert", "D8 debe mencionar explicitamente que el auto-revert queda retirado")
	assertContains("docs/ARCHITECTURE.md", arch, "retirado", "D8 debe quedar marcado como retirado")
	assertNotContains("docs/ARCHITECTURE.md", arch, "incoming_changes", "tabla legacy incoming_changes presentada como vigente")
	assertNotContains("docs/ARCHITECTURE.md", arch, "bridge_queues", "tabla legacy bridge_queues presentada como vigente")
	assertNotContains("docs/ARCHITECTURE.md", arch, "pending_inbox", "tabla legacy pending_inbox presentada como vigente")

	// PUBLIC_BETA_PLAN.md marked as history.
	assertContains("docs/internal/PUBLIC_BETA_PLAN.md", betaPlan, "HIST", "PUBLIC_BETA_PLAN.md debe marcarse como historia")

	// ADR encryption deferred exists and records the decision.
	assertContains("docs/internal/ADR-ENCRYPTION-DEFERRED.md", adr, "D-24.3-07", "ADR debe registrar D-24.3-07")
	assertContains("docs/internal/ADR-ENCRYPTION-DEFERRED.md", adr, "no se cifra", "ADR debe dejar explicito que no se cifra en 24.3")
	assertContains("docs/internal/ADR-ENCRYPTION-DEFERRED.md", adr, "30/35", "ADR debe diferir a fase 30/35")
	assertContains("docs/internal/ADR-ENCRYPTION-DEFERRED.md", adr, "PRODUCT.md", "ADR debe referenciar PRODUCT.md")
	assertContains("docs/internal/ADR-ENCRYPTION-DEFERRED.md", adr, "certificado limitado a una direcci", "ADR debe registrar alternativa futura de certificado por direccion")

	if len(problems) > 0 {
		t.Fatalf("docs consistency C-19/D-24.3-06/D-24.3-07:\n- %s", strings.Join(problems, "\n- "))
	}
}
