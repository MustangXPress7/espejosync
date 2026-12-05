package server

import (
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"
)

func TestTxAtomicity(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, collabID, _ := setupProject(t, d)

	count := func() int {
		changes, err := d.GetPendingChanges(projectID)
		if err != nil {
			t.Fatal(err)
		}
		return len(changes)
	}

	if got := count(); got != 0 {
		t.Fatalf("expected 0 pending changes, got %d", got)
	}

	sentinel := errors.New("boom mid-transaction")
	err := d.WithTx(func(tx *sql.Tx) error {
		if _, err := d.CreatePendingChangeFull(projectID, collabID, "upload", "", "a.txt", "d", "i", "n", "", tx); err != nil {
			return err
		}
		if _, err := d.CreatePendingChangeFull(projectID, collabID, "upload", "", "b.txt", "d", "i", "n", "", tx); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
	if got := count(); got != 0 {
		t.Fatalf("expected 0 after rollback, got %d", got)
	}

	if err := d.WithTx(func(tx *sql.Tx) error {
		if _, err := d.CreatePendingChangeFull(projectID, collabID, "upload", "", "c.txt", "d", "i", "n", "", tx); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := count(); got != 1 {
		t.Fatalf("expected 1 after commit, got %d", got)
	}
}

func TestConcurrentPendingBridge(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, _, _ := setupProject(t, d)

	const n = 100
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			payload := "test-data"
			// Use unique legacy_id per goroutine to avoid unique constraint conflict
			if err := d.EnqueueBridgePush(projectID, "inst-1", fmt.Sprintf("collab-%d", i), payload, int64(i+1)); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent enqueue failed: %v", err)
	}

	items, err := d.GetQueuedBridgeItems(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != n {
		t.Fatalf("expected %d queued items, got %d", n, len(items))
	}
}

func TestWithTxRollbackNoPartial(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	projectID, _, collabID, _ := setupProject(t, d)

	count := func() int {
		changes, err := d.GetPendingChanges(projectID)
		if err != nil {
			t.Fatal(err)
		}
		return len(changes)
	}

	// Two writes then a failure: nothing may survive.
	err := d.WithTx(func(tx *sql.Tx) error {
		if _, err := d.CreatePendingChangeFull(projectID, collabID, "upload", "", "x.txt", "d", "i", "n", "", tx); err != nil {
			return err
		}
		if err := d.LogActivity(collabID, "test", "x.txt", "partial", tx); err != nil {
			return err
		}
		return errors.New("fail")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if got := count(); got != 0 {
		t.Fatalf("expected 0 pending changes after rollback, got %d", got)
	}
}

func TestConcurrentIncomingChanges(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	if err := d.AddRemoteProject("http://owner:8080", "proj", 42, "/", "rw", "collab", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProject("http://owner:8080", 42)
	if err != nil {
		t.Fatal(err)
	}

	const n = 100
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := d.CreateIncomingChange(int64(rp.ID), "upload", fmt.Sprintf("f%d.txt", i), "", 100, 0, "hash"); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent incoming failed: %v", err)
	}

	items, err := d.ListIncomingChanges(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != n {
		t.Fatalf("expected %d incoming changes, got %d", n, len(items))
	}
}

