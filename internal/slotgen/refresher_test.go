package slotgen

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fixedClock struct {
	now time.Time
}

func (f fixedClock) Now() time.Time {
	return f.now
}

type storeStub struct {
	listFn   func(ctx context.Context) ([]string, error)
	ensureFn func(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error
}

func (s storeStub) ListScheduledRoomIDs(ctx context.Context) ([]string, error) {
	return s.listFn(ctx)
}

func (s storeStub) EnsureSlotsGenerated(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error {
	return s.ensureFn(ctx, roomID, requestedDate, horizonDays)
}

func TestRefresherReconcile(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	var calls int
	refresher := NewRefresher(storeStub{
		listFn: func(ctx context.Context) ([]string, error) {
			return []string{"room-1", "room-2"}, nil
		},
		ensureFn: func(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error {
			calls++
			wantDate := time.Date(2026, 4, 18, 0, 0, 0, 0, time.UTC)
			if requestedDate != wantDate {
				t.Fatalf("requestedDate = %v, want %v", requestedDate, wantDate)
			}
			if horizonDays != HorizonDays {
				t.Fatalf("horizonDays = %d, want %d", horizonDays, HorizonDays)
			}
			return nil
		},
	}, fixedClock{now: now}, time.Hour)

	if err := refresher.Reconcile(context.Background()); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

func TestRefresherReconcileReturnsStoreError(t *testing.T) {
	t.Parallel()

	refresher := NewRefresher(storeStub{
		listFn: func(ctx context.Context) ([]string, error) {
			return nil, errors.New("boom")
		},
		ensureFn: func(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error {
			return nil
		},
	}, fixedClock{now: time.Now().UTC()}, time.Hour)

	if err := refresher.Reconcile(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}

func TestRefresherStartDisabled(t *testing.T) {
	t.Parallel()

	called := make(chan struct{}, 1)
	refresher := NewRefresher(storeStub{
		listFn: func(ctx context.Context) ([]string, error) {
			called <- struct{}{}
			return nil, nil
		},
		ensureFn: func(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error {
			return nil
		},
	}, fixedClock{now: time.Now().UTC()}, 0)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	refresher.Start(ctx)

	select {
	case <-called:
		t.Fatal("refresher should not run when interval <= 0")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestRefresherStartRunsImmediately(t *testing.T) {
	t.Parallel()

	called := make(chan struct{}, 1)
	refresher := NewRefresher(storeStub{
		listFn: func(ctx context.Context) ([]string, error) {
			select {
			case called <- struct{}{}:
			default:
			}
			return nil, nil
		},
		ensureFn: func(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error {
			return nil
		},
	}, fixedClock{now: time.Now().UTC()}, time.Hour)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	refresher.Start(ctx)

	select {
	case <-called:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("expected refresher to run immediately")
	}
}

func TestStartOfDay(t *testing.T) {
	t.Parallel()

	got := startOfDay(time.Date(2026, 4, 5, 21, 15, 0, 0, time.FixedZone("UTC+3", 3*3600)))
	want := time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("startOfDay() = %v, want %v", got, want)
	}
}
