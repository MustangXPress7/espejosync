package server

// Q24-04 truth table: the tray icon turns to alerta for the same three
// conditions the web UI already treats as connectivity problems, and stays
// normal otherwise. Fixtures write real NetworkStatus fields through the same
// mutex the production network handler uses — no invented fields.

import (
	"strings"
	"testing"
)

// seedTrayNetwork locks the live NetworkHandler status, exactly as the LAN,
// tunnel and relay handlers do when publishing a change.
func seedTrayNetwork(t *testing.T, srv *Server, mutate func(*NetworkStatus)) {
	t.Helper()
	srv.network.mu.Lock()
	mutate(&srv.network.status)
	srv.network.mu.Unlock()
}

// healthyNetwork resets all three alert predicates. Every case starts here so
// only the condition under test can turn the icon to alerta.
func healthyNetwork(s *NetworkStatus) {
	s.TailcatError = ""
	s.TunnelURL = ""
	s.TunnelHealthy = false
	s.Relay.Enabled = false
	s.Relay.Running = false
}

func TestTraySnapshot(t *testing.T) {
	cases := []struct {
		name string
		seed func(*NetworkStatus)
		want string
	}{
		{
			name: "all ok",
			seed: healthyNetwork,
			want: "normal",
		},
		{
			name: "derp rate limit",
			seed: func(s *NetworkStatus) {
				healthyNetwork(s)
				s.TailcatError = "DERP relay rate limit exceeded"
			},
			want: "alerta",
		},
		{
			name: "spanish limite and retransmisiones",
			seed: func(s *NetworkStatus) {
				healthyNetwork(s)
				s.TailcatError = "límite de retransmisiones"
			},
			want: "alerta",
		},
		{
			name: "tunnel down",
			seed: func(s *NetworkStatus) {
				healthyNetwork(s)
				s.TunnelURL = "https://ejemplo.trycloudflare.com"
				s.TunnelHealthy = false
			},
			want: "alerta",
		},
		{
			name: "relay stopped",
			seed: func(s *NetworkStatus) {
				healthyNetwork(s)
				s.Relay.Enabled = true
				s.Relay.Running = false
			},
			want: "alerta",
		},
		{
			name: "unrelated tailcat error is not a connectivity alert",
			seed: func(s *NetworkStatus) {
				healthyNetwork(s)
				s.TailcatError = "clave privada no disponible"
			},
			want: "normal",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := bootReadinessServer(t)
			seedTrayNetwork(t, srv, tc.seed)

			got := srv.TraySnapshot()
			if got.State != tc.want {
				t.Errorf("State = %q, want %q", got.State, tc.want)
			}
			if !strings.Contains(got.Tooltip, "beta 0.1.0") {
				t.Errorf("tooltip must carry the single beta literal, got %q", got.Tooltip)
			}
			if len(got.Tooltip) >= 128 {
				t.Errorf("tooltip length %d exceeds szTip's 127-character limit: %q", len(got.Tooltip), got.Tooltip)
			}
		})
	}
}
