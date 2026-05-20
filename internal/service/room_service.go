package service

import (
	"context"
	"strings"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/repository/postgres"
)

type roomStore interface {
	ListRooms(ctx context.Context) ([]domain.Room, error)
	CreateRoom(ctx context.Context, params postgres.CreateRoomParams) (domain.Room, error)
}

type RoomService struct {
	store roomStore
}

type CreateRoomInput struct {
	Name        string
	Description *string
	Capacity    *int
}

func NewRoomService(store roomStore) RoomService {
	return RoomService{store: store}
}

func (s RoomService) List(ctx context.Context, claims auth.Claims) ([]domain.Room, error) {
	if !isKnownRole(claims.Role) {
		return nil, domain.ErrUnauthorized
	}
	return s.store.ListRooms(ctx)
}

func (s RoomService) Create(ctx context.Context, claims auth.Claims, input CreateRoomInput) (domain.Room, error) {
	if claims.Role != "admin" {
		return domain.Room{}, domain.NewAPIError(403, "FORBIDDEN", "admin role required")
	}
	if strings.TrimSpace(input.Name) == "" {
		return domain.Room{}, domain.NewAPIError(400, "INVALID_REQUEST", "name is required")
	}
	if input.Capacity != nil && *input.Capacity <= 0 {
		return domain.Room{}, domain.NewAPIError(400, "INVALID_REQUEST", "capacity must be positive")
	}

	return s.store.CreateRoom(ctx, postgres.CreateRoomParams{
		Name:        strings.TrimSpace(input.Name),
		Description: input.Description,
		Capacity:    input.Capacity,
	})
}
