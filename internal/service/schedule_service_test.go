package service

import (
	"context"
	"testing"
	"time"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/repository/postgres"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type scheduleStoreStub struct {
	roomExistsFn func(ctx context.Context, roomID string) (bool, error)
	createFn     func(ctx context.Context, params postgres.CreateScheduleParams, generateFromDate time.Time) (domain.Schedule, error)
}

func (s scheduleStoreStub) RoomExists(ctx context.Context, roomID string) (bool, error) {
	return s.roomExistsFn(ctx, roomID)
}

func (s scheduleStoreStub) CreateScheduleWithSlots(ctx context.Context, params postgres.CreateScheduleParams, generateFromDate time.Time) (domain.Schedule, error) {
	return s.createFn(ctx, params, generateFromDate)
}

func TestScheduleServiceCreateRejectsInvalidDay(t *testing.T) {
	t.Parallel()

	service := NewScheduleService(scheduleStoreStub{}, fixedClock{now: time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)})
	_, err := service.Create(context.Background(), auth.Claims{Role: "admin"}, "room-1", CreateScheduleInput{
		RoomID:     "room-1",
		DaysOfWeek: []int{0},
		StartTime:  "09:00",
		EndTime:    "10:00",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestScheduleServiceCreateRoomNotFound(t *testing.T) {
	t.Parallel()

	service := NewScheduleService(scheduleStoreStub{
		roomExistsFn: func(ctx context.Context, roomID string) (bool, error) { return false, nil },
		createFn: func(ctx context.Context, params postgres.CreateScheduleParams, generateFromDate time.Time) (domain.Schedule, error) {
			return domain.Schedule{}, nil
		},
	}, fixedClock{now: time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)})

	_, err := service.Create(context.Background(), auth.Claims{Role: "admin"}, "room-1", CreateScheduleInput{
		RoomID:     "room-1",
		DaysOfWeek: []int{1, 2},
		StartTime:  "09:00",
		EndTime:    "10:00",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}
