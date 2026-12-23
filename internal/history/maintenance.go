package history

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

type Clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

type Maintenance struct {
	repository MaintenanceRepository
	clock      Clock
	interval   time.Duration
}

type MaintenanceOptions struct {
	Clock    Clock
	Interval time.Duration
}

func NewMaintenance(repository MaintenanceRepository, options MaintenanceOptions) (*Maintenance, error) {
	if repository == nil {
		return nil, fmt.Errorf("history maintenance requires a repository")
	}
	if options.Clock == nil {
		options.Clock = systemClock{}
	}
	if options.Interval <= 0 {
		options.Interval = time.Minute
	}
	return &Maintenance{repository: repository, clock: options.Clock, interval: options.Interval}, nil
}

func (m *Maintenance) RunOnce(ctx context.Context) error {
	now := m.clock.Now().UTC()
	if err := m.repository.RollupHistory(ctx, now); err != nil {
		return fmt.Errorf("roll up history: %w", err)
	}
	if err := m.repository.RetainHistory(ctx, now); err != nil {
		return fmt.Errorf("retain history: %w", err)
	}
	return nil
}

// Run rolls up and trims the history until ctx ends. An error is logged and
// tried again at the next tick: a damaged history table must not take down
// metrics, alerts and terminals.
func (m *Maintenance) Run(ctx context.Context) error {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	for {
		if err := m.RunOnce(ctx); err != nil && ctx.Err() == nil {
			slog.Error("history maintenance failed, trying again later", "error", err, "retry_in", m.interval)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
