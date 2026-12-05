package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestBuildFRPConfig(t *testing.T) {
	out := buildFRPConfig("frps.example.com", 7000, "tok\"en\\", "myproxy", 8080, "mysub")

	mustContain := []string{
		`serverAddr = "frps.example.com"`,
		`serverPort = 7000`,
		`auth.method = "token"`,
		`auth.token = "tok\\\"en\\\\"`,
		`[[proxies]]`,
		`name = "myproxy"`,
		`type = "http"`,
		`localIP = "127.0.0.1"`,
		`localPort = 8080`,
		`subdomain = "mysub"`,
	}
	for _, s := range mustContain {
		if !strings.Contains(out, s) {
			t.Errorf("buildFRPConfig output missing %q\nGot:\n%s", s, out)
		}
	}

	mustNotContain := []string{"remotePort", "server_addr", "local_ip"}
	for _, s := range mustNotContain {
		if strings.Contains(out, s) {
			t.Errorf("buildFRPConfig output contains forbidden string %q\nGot:\n%s", s, out)
		}
	}
}

func TestBuildTunnelURL(t *testing.T) {
	tests := []struct {
		name      string
		subdomain string
		host      string
		port      int
		want      string
	}{
		{"port 80 omits suffix", "sub", "example.com", 80, "http://sub.example.com"},
		{"port 8080 includes suffix", "sub", "example.com", 8080, "http://sub.example.com:8080"},
		{"port 0 omits suffix", "sub", "example.com", 0, "http://sub.example.com"},
		{"port 443 includes suffix", "sub", "example.com", 443, "http://sub.example.com:443"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildTunnelURL(tt.subdomain, tt.host, tt.port)
			if got != tt.want {
				t.Errorf("buildTunnelURL(%q, %q, %d) = %q, want %q", tt.subdomain, tt.host, tt.port, got, tt.want)
			}
		})
	}
}

func TestDeriveFRPSubdomain(t *testing.T) {
	instanceID := "a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4" // 32 hex chars → 51 chars total

	t.Run("deterministic", func(t *testing.T) {
		a := deriveFRPSubdomain(instanceID, 0)
		b := deriveFRPSubdomain(instanceID, 0)
		if a != b {
			t.Errorf("deriveFRPSubdomain is not deterministic: %q vs %q", a, b)
		}
	})

	t.Run("gen0 format and length", func(t *testing.T) {
		sub := deriveFRPSubdomain(instanceID, 0)
		prefix := "usuario-espejosync-"
		if !strings.HasPrefix(sub, prefix) {
			t.Errorf("gen0 subdomain %q missing prefix %q", sub, prefix)
		}
		if len(sub) != 51 {
			t.Errorf("gen0 subdomain length = %d, want 51", len(sub))
		}
	})

	t.Run("gen1 has suffix", func(t *testing.T) {
		sub := deriveFRPSubdomain(instanceID, 1)
		want := "usuario-espejosync-" + instanceID + "-1"
		if sub != want {
			t.Errorf("gen1 subdomain = %q, want %q", sub, want)
		}
		if len(sub) > 63 {
			t.Errorf("gen1 subdomain length = %d, exceeds 63-char DNS label limit", len(sub))
		}
	})

	t.Run("gen0 length <= 63", func(t *testing.T) {
		sub := deriveFRPSubdomain(instanceID, 0)
		if len(sub) > 63 {
			t.Errorf("gen0 subdomain length = %d, exceeds 63-char DNS label limit", len(sub))
		}
	})

	t.Run("distinct instanceIDs yield distinct subdomains", func(t *testing.T) {
		a := deriveFRPSubdomain("aaa", 0)
		b := deriveFRPSubdomain("bbb", 0)
		if a == b {
			t.Errorf("distinct instanceIDs produced identical subdomains: %q", a)
		}
	})
}

func TestValidateSubDomainHost(t *testing.T) {
	valid := []string{
		"frps.example.com",
		"example.com",
		"a.b.c",
		"example.com.",   // trailing dot — trimmed internally
		"UPPER.COM",      // folded to lowercase
		"frps.EXAMPLE.com",
	}
	for _, h := range valid {
		t.Run("valid/"+h, func(t *testing.T) {
			if err := validateSubDomainHost(h); err != nil {
				t.Errorf("validateSubDomainHost(%q) returned error: %v", h, err)
			}
		})
	}

	invalid := []struct {
		input string
		desc  string
	}{
		{"", "empty"},
		{"http://x.com", "scheme present"},
		{"x.com:7000", "port present"},
		{"x.com/path", "path present"},
		{"has space.com", "space in hostname"},
		{fmt.Sprintf("%s.com", strings.Repeat("a", 254)), "exceeds 253 chars"},
	}
	for _, tc := range invalid {
		t.Run("invalid/"+tc.desc, func(t *testing.T) {
			if err := validateSubDomainHost(tc.input); err == nil {
				t.Errorf("validateSubDomainHost(%q) should have returned error", tc.input)
			}
		})
	}
}

func TestValidateFRPSecret(t *testing.T) {
	t.Run("rejects newline", func(t *testing.T) {
		if err := validateFRPSecret("tok\nen"); err == nil {
			t.Error("expected error for token with newline")
		}
	})
	t.Run("rejects carriage return", func(t *testing.T) {
		if err := validateFRPSecret("tok\ren"); err == nil {
			t.Error("expected error for token with CR")
		}
	})
	t.Run("rejects null", func(t *testing.T) {
		if err := validateFRPSecret("tok\x00en"); err == nil {
			t.Error("expected error for token with null byte")
		}
	})
	t.Run("rejects DEL", func(t *testing.T) {
		if err := validateFRPSecret("tok\x7Fen"); err == nil {
			t.Error("expected error for token with DEL")
		}
	})
	t.Run("accepts normal token", func(t *testing.T) {
		if err := validateFRPSecret("normal-token_123!"); err != nil {
			t.Errorf("valid token rejected: %v", err)
		}
	})
}

func TestTomlEscape(t *testing.T) {
	tests := []struct {
		input, want string
	}{
		{`no-escape`, `no-escape`},
		{`has"quote`, `has\"quote`},
		{`has\backslash`, `has\\backslash`},
		{`both"\`, `both\"\\`},
		{``, ``},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := tomlEscape(tt.input)
			if got != tt.want {
				t.Errorf("tomlEscape(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
