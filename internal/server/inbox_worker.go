package server

import (
	"log/slog"
	"sync"
	"time"

	"espejosync/internal/db"
)

// InboxDeliverer is the function the inbox worker calls to attempt delivery of
// a single queued entry. It returns true on success (entry -> delivered) and
// false on failure (retry/expire).
type InboxDeliverer func(entry db.InboxEntry) bool

// InboxWorker drains the due parking rows with retry/backoff/TTL/expiry. It
// runs until stop is closed. Deliverer may be nil (entries are then only
// expired, never delivered).
type InboxWorker struct {
	mu        sync.Mutex
	db        *db.Database
	deliverer InboxDeliverer
	stop      chan struct{}
	interval  time.Duration
	started   bool
}

func NewInboxWorker(database *db.Database, deliverer InboxDeliverer) *InboxWorker {
	return &InboxWorker{
		db:        database,
		deliverer: deliverer,
		stop:      make(chan struct{}),
		interval:  30 * time.Second,
	}
}

func (w *InboxWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.started {
		return
	}
	w.started = true
	go w.loop()
}

func (w *InboxWorker) Stop() {
	select {
	case <-w.stop:
	default:
		close(w.stop)
	}
}

func (w *InboxWorker) loop() {
	interval := w.interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	// Run once immediately so tests don't wait for the ticker.
	w.tick()
	for {
		select {
		case <-w.stop:
			return
		case <-ticker.C:
			w.tick()
		}
	}
}

func (w *InboxWorker) tick() {
	if w.db == nil {
		return
	}
	// Expiry job: mark TTL-passed delivery rows expired before retry selection.
	if _, err := w.db.ExpireParkingShipments(); err != nil {
		slog.Warn("inbox worker: expiry job failed", "error", err)
	}
	now := time.Now().UTC()

	// dueItem is a normalized view of a due parking row, independent of its
	// source table so the same success/failure/backoff logic applies to all
	// three send sources.
	type dueItem struct {
		id          int64
		source      string
		projectID   int64
		memberDID   string
		destDID     string
		originDID   string
		actor       string
		kind        string
		payload     string
		attempts    int
		nextRetryAt string
		expiresAt   string
		status      string
	}

	var items []dueItem
	for _, e := range w.db.GetDueInbox(50) {
		items = append(items, dueItem{
			id:          e.ID,
			source:      "pending_inbox",
			projectID:   e.ProjectID,
			memberDID:   e.MemberDID,
			destDID:     e.DestDID,
			originDID:   e.OriginDID,
			actor:       e.Actor,
			kind:        e.Kind,
			payload:     e.Payload,
			attempts:    e.Attempts,
			nextRetryAt: e.NextRetryAt,
			expiresAt:   e.ExpiresAt,
			status:      e.Status,
		})
	}
	// bridge_queues/to_authority rows belong to BridgeForwardLoop, which
	// rebuilds the multipart from staged files and posts it to the owner.
	// Consuming them here marked them `delivered` via the default deliverer
	// branch before the forwarder ever saw them (items=0 forever, E2E paso 11).
	slog.Info("inbox worker: tick", "due", len(items))
	process := func(it dueItem) {
		// TTL expired -> mark expired, no retry.
		if exp := parseParkingTime(it.expiresAt); !exp.IsZero() && now.After(exp) {
			slog.Info("inbox worker: entry expired", "id", it.id, "source", it.source)
			_ = w.db.MarkParkingExpired(it.id, it.source)
			return
		}
		// Already handed off: the row lives on as `delivered` until the
		// recipient confirms. Never redeliver it (D-07).
		if it.status == "delivered" {
			return
		}
		// Attempt delivery.
		delivered := false
		if w.deliverer != nil {
			entry := db.InboxEntry{
				ID:          it.id,
				ProjectID:   it.projectID,
				MemberDID:   it.memberDID,
				DestDID:     it.destDID,
				OriginDID:   it.originDID,
				Actor:       it.actor,
				Kind:        it.kind,
				Payload:     it.payload,
				Attempts:    it.attempts,
				NextRetryAt: it.nextRetryAt,
				ExpiresAt:   it.expiresAt,
				Status:      it.status,
			}
			delivered = w.deliverer(entry)
		}
		if delivered {
			// 23.18 (CR-01/T-23.18-02): deferred rows stay parked. The
			// deliverer returns terminal-true for them only to avoid backoff;
			// marking them delivered would hide them from every state='parked'
			// serve path before the recipient can pull them.
			if IsDeferredInboxKind(it.kind) {
				slog.Info("inbox worker: deferred row stays parked for recipient pull", "id", it.id, "kind", it.kind)
				return
			}
			// The row survives as `delivered`; the recipient's ack is what
			// finally removes it. Delete-on-POST is the bug D-07 closes.
			slog.Info("inbox worker: entry delivered, awaiting recipient ack", "id", it.id, "source", it.source, "dest_did", it.destDID)
			_ = w.db.MarkParkingDelivered(it.id, it.source)
			return
		}
		// Failure: reschedule with exponential backoff (no attempt cap).
		backoff := parkingBackoff(it.attempts)
		next := now.Add(backoff).UTC().Format(time.RFC3339)
		slog.Info("inbox worker: entry re-queued", "id", it.id, "source", it.source, "backoff", backoff)
		_ = w.db.IncrementParkingAttempt(it.id, it.source, next)
	}
	for _, it := range items {
		process(it)
	}
}
