package server

import "time"

// parkingBackoff returns the pure exponential backoff for a given attempt
// count: 30s, 60s, 2m, 5m, 15m, 30m, 1h (tope). No attempt cap: every
// attempt beyond the table returns the top value (1h).
//
// The table is indexed by `attempts` (0-based): attempt 0 -> 30s, attempt 1
// -> 60s, ..., attempt 6+ -> 1h. Negative attempts are clamped to 0.
func parkingBackoff(attempts int) time.Duration {
	backoffs := []time.Duration{
		30 * time.Second,
		time.Minute,
		2 * time.Minute,
		5 * time.Minute,
		15 * time.Minute,
		30 * time.Minute,
		time.Hour,
	}
	if attempts < 0 {
		attempts = 0
	}
	if attempts >= len(backoffs) {
		attempts = len(backoffs) - 1
	}
	return backoffs[attempts]
}

// parkingSendSources are the delivery sources whose parked/delivered rows are
// eligible for retry and cancellation. origin_local=0 rows (received from a
// peer) are never retried by the local worker — they are only shown and
// expired.
var parkingSendSources = map[string]bool{
	"pending_inbox":   true,
	"bridge_queues":   true,
	"owner_push":      true,
	"server_pending":  true,
}

// isCancellableParkingEntry reports whether a parking entry (source, state)
// may be cancelled/retried: it must be a send source and be in an in-transit
// state (parked or delivered).
func isCancellableParkingEntry(source, state string) bool {
	if !parkingSendSources[source] {
		return false
	}
	return state == "parked" || state == "delivered"
}
