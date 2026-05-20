package service

import (
	"context"
	"testing"
	"time"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
)

type slotStoreStub struct {
	roomExistsFn    func(ctx context.Context, roomID string) (bool, error)
	ensureFn        func(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error
	listAvailableFn func(ctx context.Context, roomID string, date time.Time) ([]domain.Slot, error)
}

func (s slotStoreStub) RoomExists(ctx context.Context, roomID string) (bool, error) {
	return s.roomExistsFn(ctx, roomID)
}
func (s slotStoreStub) EnsureSlotsGenerated(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error {
	return s.ensureFn(ctx, roomID, requestedDate, horizonDays)
}
func (s slotStoreStub) ListAvailableSlots(ctx context.Context, roomID string, date time.Time) ([]domain.Slot, error) {
	return s.listAvailableFn(ctx, roomID, date)
}

func TestSlotServiceListAvailableSuccess(t *testing.T) {
	t.Parallel()

	service := NewSlotService(slotStoreStub{
		roomExistsFn: func(ctx context.Context, roomID string) (bool, error) { return true, nil },
		ensureFn:     func(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error { return nil },
		listAvailableFn: func(ctx context.Context, roomID string, date time.Time) ([]domain.Slot, error) {
			return []domain.Slot{{ID: "slot-1", RoomID: roomID}}, nil
		},
	})

	slots, err := service.ListAvailable(context.Background(), auth.Claims{Role: "user"}, "room-1", time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ListAvailable() error = %v", err)
	}
	if len(slots) != 1 {
		t.Fatalf("unexpected slots length: %d", len(slots))
	}
}

func TestSlotServiceRoomNotFound(t *testing.T) {
	t.Parallel()

	service := NewSlotService(slotStoreStub{
		roomExistsFn:    func(ctx context.Context, roomID string) (bool, error) { return false, nil },
		ensureFn:        func(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error { return nil },
		listAvailableFn: func(ctx context.Context, roomID string, date time.Time) ([]domain.Slot, error) { return nil, nil },
	})

	_, err := service.ListAvailable(context.Background(), auth.Claims{Role: "user"}, "room-1", time.Now().UTC())
	if err == nil {
		t.Fatal("expected error")
	}
}
