package service

import (
	"context"
	"sort"
	"time"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/clock"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/repository/postgres"
	"room-booking-service/internal/slotgen"
)

type scheduleStore interface {
	RoomExists(ctx context.Context, roomID string) (bool, error)
	CreateScheduleWithSlots(ctx context.Context, params postgres.CreateScheduleParams, generateFromDate time.Time) (domain.Schedule, error)
}

type ScheduleService struct {
	store scheduleStore
	clock clock.Clock
}

type CreateScheduleInput struct {
	RoomID     string
	DaysOfWeek []int
	StartTime  string
	EndTime    string
}

func NewScheduleService(store scheduleStore, clk clock.Clock) ScheduleService {
	return ScheduleService{store: store, clock: clk}
}

func (s ScheduleService) Create(ctx context.Context, claims auth.Claims, roomID string, input CreateScheduleInput) (domain.Schedule, error) {
	if claims.Role != "admin" {
		return domain.Schedule{}, domain.NewAPIError(403, "FORBIDDEN", "admin role required")
	}
	if input.RoomID != roomID {
		return domain.Schedule{}, domain.NewAPIError(400, "INVALID_REQUEST", "roomId in path and body must match")
	}

	days, err := normalizeDays(input.DaysOfWeek)
	if err != nil {
		return domain.Schedule{}, err
	}
	if err := validateTimeRange(input.StartTime, input.EndTime); err != nil {
		return domain.Schedule{}, err
	}

	exists, err := s.store.RoomExists(ctx, roomID)
	if err != nil {
		return domain.Schedule{}, err
	}
	if !exists {
		return domain.Schedule{}, domain.ErrRoomNotFound
	}

	fromDate := startOfDay(s.clock.Now())
	generatedUntil := fromDate.AddDate(0, 0, slotgen.HorizonDays-1)
	return s.store.CreateScheduleWithSlots(ctx, postgres.CreateScheduleParams{
		RoomID:             roomID,
		DaysOfWeek:         days,
		StartTime:          input.StartTime,
		EndTime:            input.EndTime,
		GeneratedUntilDate: generatedUntil,
	}, fromDate)
}

func normalizeDays(days []int) ([]int, error) {
	if len(days) == 0 {
		return nil, domain.NewAPIError(400, "INVALID_REQUEST", "daysOfWeek must not be empty")
	}

	unique := make(map[int]struct{}, len(days))
	result := make([]int, 0, len(days))
	for _, day := range days {
		if day < 1 || day > 7 {
			return nil, domain.NewAPIError(400, "INVALID_REQUEST", "daysOfWeek must contain values from 1 to 7")
		}
		if _, ok := unique[day]; ok {
			continue
		}
		unique[day] = struct{}{}
		result = append(result, day)
	}

	sort.Ints(result)
	return result, nil
}

func validateTimeRange(startTime, endTime string) error {
	start, err := time.Parse("15:04", startTime)
	if err != nil {
		return domain.NewAPIError(400, "INVALID_REQUEST", "startTime must be in HH:MM format")
	}
	end, err := time.Parse("15:04", endTime)
	if err != nil {
		return domain.NewAPIError(400, "INVALID_REQUEST", "endTime must be in HH:MM format")
	}
	if !start.Before(end) {
		return domain.NewAPIError(400, "INVALID_REQUEST", "startTime must be before endTime")
	}

	diffMinutes := int(end.Sub(start).Minutes())
	if diffMinutes < 30 || diffMinutes%30 != 0 {
		return domain.NewAPIError(400, "INVALID_REQUEST", "time range must be at least 30 minutes and aligned to 30 minutes")
	}

	return nil
}

func startOfDay(value time.Time) time.Time {
	utc := value.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
}
