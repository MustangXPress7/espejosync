package server

import (
	"testing"
	"time"
)

func TestParkingBackoff(t *testing.T) {
	cases := []struct {
		attempts int
		want     time.Duration
	}{
		{0, 30 * time.Second},
		{1, time.Minute},
		{2, 2 * time.Minute},
		{3, 5 * time.Minute},
		{4, 15 * time.Minute},
		{5, 30 * time.Minute},
		{6, time.Hour}, // tope
		{100, time.Hour}, // sin cap de intentos: se mantiene en el tope
		{-1, 30 * time.Second}, // negativo se clampea a 0
	}
	for _, c := range cases {
		got := parkingBackoff(c.attempts)
		if got != c.want {
			t.Errorf("parkingBackoff(%d) = %v; want %v", c.attempts, got, c.want)
		}
	}
}

func TestParkingBackoffMonotone(t *testing.T) {
	var prev time.Duration
	for a := 0; a <= 10; a++ {
		got := parkingBackoff(a)
		if a > 0 && got < prev {
			t.Errorf("parkingBackoff not monotone: %d=%v, %d=%v", a-1, prev, a, got)
		}
		prev = got
	}
}

func TestIsCancellableParkingEntry(t *testing.T) {
	yes := []struct{ s, st string }{
		{"pending_inbox", "parked"},
		{"pending_inbox", "delivered"},
		{"bridge_queues", "parked"},
		{"bridge_queues", "delivered"},
		{"owner_push", "parked"},
		{"owner_push", "delivered"},
	}
	no := []struct{ s, st string }{
		{"pending_inbox", "applied"},
		{"pending_inbox", "rejected"},
		{"pending_inbox", "expired"},
		{"incoming_changes", "parked"}, // no source de envío
		{"pending_inbox", "queued"},
		{"", "parked"},
	}
	for _, c := range yes {
		if !isCancellableParkingEntry(c.s, c.st) {
			t.Errorf("isCancellableParkingEntry(%q,%q) = false; want true", c.s, c.st)
		}
	}
	for _, c := range no {
		if isCancellableParkingEntry(c.s, c.st) {
			t.Errorf("isCancellableParkingEntry(%q,%q) = true; want false", c.s, c.st)
		}
	}
}
