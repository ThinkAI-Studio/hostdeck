package history

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type failingMaintenance struct {
	failures atomic.Int32
	rollups  atomic.Int32
	retains  atomic.Int32
}

func (f *failingMaintenance) RollupHistory(context.Context, time.Time) error {
	f.rollups.Add(1)
	if f.failures.Add(-1) >= 0 {
		return errors.New("database disk image is malformed (11)")
	}
	return nil
}

func (f *failingMaintenance) RetainHistory(context.Context, time.Time) error {
	f.retains.Add(1)
	return nil
}

// A damaged history table must not stop the dashboard: metrics, alerts and
// terminals do not need the rollups.
func TestMaintenanceKeepsRunningAfterErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repository := &failingMaintenance{}
		repository.failures.Store(2)
		maintenance, err := NewMaintenance(repository, MaintenanceOptions{Interval: time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- maintenance.Run(ctx) }()

		time.Sleep(2*time.Minute + time.Second)
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("maintenance stopped after an error: %v", err)
		default:
		}
		if got := repository.rollups.Load(); got != 3 {
			t.Fatalf("rollups = %d, want 3 (one at start, one per minute)", got)
		}
		if got := repository.retains.Load(); got != 1 {
			t.Fatalf("retains = %d, want 1 after the first good rollup", got)
		}

		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("Run after cancel = %v, want context.Canceled", err)
		}
	})
}
