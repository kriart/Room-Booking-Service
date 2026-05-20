package service

import (
	"context"
	"testing"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/repository/postgres"
)

type roomStoreStub struct {
	listRoomsFn  func(ctx context.Context) ([]domain.Room, error)
	createRoomFn func(ctx context.Context, params postgres.CreateRoomParams) (domain.Room, error)
}

func (s roomStoreStub) ListRooms(ctx context.Context) ([]domain.Room, error) {
	return s.listRoomsFn(ctx)
}

func (s roomStoreStub) CreateRoom(ctx context.Context, params postgres.CreateRoomParams) (domain.Room, error) {
	return s.createRoomFn(ctx, params)
}

func TestRoomServiceCreateSuccess(t *testing.T) {
	t.Parallel()

	service := NewRoomService(roomStoreStub{
		listRoomsFn: func(ctx context.Context) ([]domain.Room, error) { return nil, nil },
		createRoomFn: func(ctx context.Context, params postgres.CreateRoomParams) (domain.Room, error) {
			return domain.Room{ID: "room-1", Name: params.Name}, nil
		},
	})

	room, err := service.Create(context.Background(), auth.Claims{Role: "admin"}, CreateRoomInput{Name: " Room A "})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if room.Name != "Room A" {
		t.Fatalf("unexpected room name: %q", room.Name)
	}
}

func TestRoomServiceListUnauthorized(t *testing.T) {
	t.Parallel()

	service := NewRoomService(roomStoreStub{})
	_, err := service.List(context.Background(), auth.Claims{Role: "guest"})
	if err == nil {
		t.Fatal("expected error")
	}
}
