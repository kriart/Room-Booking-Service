package service

import (
	"context"
	"time"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/slotgen"
)

type slotStore interface {
	RoomExists(ctx context.Context, roomID string) (bool, error)
	EnsureSlotsGenerated(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error
	ListAvailableSlots(ctx context.Context, roomID string, date time.Time) ([]domain.Slot, error)
}

type SlotService struct {
	store slotStore
}

func NewSlotService(store slotStore) SlotService {
	return SlotService{store: store}
}

func (s SlotService) ListAvailable(ctx context.Context, claims auth.Claims, roomID string, date time.Time) ([]domain.Slot, error) {
	if !isKnownRole(claims.Role) {
		return nil, domain.ErrUnauthorized
	}

	exists, err := s.store.RoomExists(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, domain.ErrRoomNotFound
	}

	if err := s.store.EnsureSlotsGenerated(ctx, roomID, date, slotgen.HorizonDays); err != nil {
		return nil, err
	}

	return s.store.ListAvailableSlots(ctx, roomID, date)
}
