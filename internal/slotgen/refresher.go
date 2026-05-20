package slotgen

import (
	"context"
	"log"
	"time"

	"room-booking-service/internal/clock"
)

const HorizonDays = 14
const reconcileTimeout = time.Minute

type Store interface {
	ListScheduledRoomIDs(ctx context.Context) ([]string, error)
	EnsureSlotsGenerated(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error
}

type Refresher struct {
	store    Store
	clock    clock.Clock
	interval time.Duration
}

func NewRefresher(store Store, clk clock.Clock, interval time.Duration) Refresher {
	return Refresher{
		store:    store,
		clock:    clk,
		interval: interval,
	}
}

func (r Refresher) Start(ctx context.Context) {
	if r.interval <= 0 {
		return
	}

	go func() {
		r.runOnce(ctx)

		ticker := time.NewTicker(r.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				r.runOnce(ctx)
			}
		}
	}()
}

func (r Refresher) runOnce(ctx context.Context) {
	runCtx, cancel := context.WithTimeout(ctx, reconcileTimeout)
	defer cancel()

	if err := r.Reconcile(runCtx); err != nil {
		log.Printf("slot refresher: %v", err)
	}
}

func (r Refresher) Reconcile(ctx context.Context) error {
	roomIDs, err := r.store.ListScheduledRoomIDs(ctx)
	if err != nil {
		return err
	}

	targetDate := startOfDay(r.clock.Now()).AddDate(0, 0, HorizonDays-1)
	for _, roomID := range roomIDs {
		if err := r.store.EnsureSlotsGenerated(ctx, roomID, targetDate, HorizonDays); err != nil {
			return err
		}
	}

	return nil
}

func startOfDay(value time.Time) time.Time {
	utc := value.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
}
