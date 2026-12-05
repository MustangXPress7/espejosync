package server

import "testing"

// TestServerStopIsIdempotent proves Stop() can be called repeatedly without
// panicking on double-close. On tray "Salir" main.go runs srv.Stop() (tray
// onExit) and then the deferred stopServer also reaches srv.Stop(); both must
// be safe, and only the first call may run shutdown.
func TestServerStopIsIdempotent(t *testing.T) {
	s := newTestServerWithWiring(t)

	if err := s.Stop(); err != nil {
		t.Fatalf("first Stop: %v", err)
	}
	// Second call must not panic ("close of closed channel") nor error.
	if err := s.Stop(); err != nil {
		t.Fatalf("second Stop must be a no-op, got %v", err)
	}
	// Third call for good measure.
	if err := s.Stop(); err != nil {
		t.Fatalf("third Stop must be a no-op, got %v", err)
	}
}
