package service

import (
	"context"
	"strconv"
	"time"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/clock"
	"room-booking-service/internal/conference"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/repository/postgres"
)

type bookingStore interface {
	GetSlotByID(ctx context.Context, slotID string) (*domain.Slot, error)
	CreateBooking(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error)
	GetBookingByID(ctx context.Context, bookingID string) (*domain.Booking, error)
	CancelBooking(ctx context.Context, bookingID string) (*domain.Booking, error)
	ListUserBookings(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error)
	ListBookings(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error)
}

type BookingService struct {
	store            bookingStore
	clock            clock.Clock
	conferenceClient conference.Client
}

type CreateBookingInput struct {
	SlotID               string
	CreateConferenceLink bool
}

type BookingListResult struct {
	Bookings []domain.Booking
	Total    int
}

func NewBookingService(store bookingStore, clk clock.Clock, conferenceClient conference.Client) BookingService {
	return BookingService{store: store, clock: clk, conferenceClient: conferenceClient}
}

func (s BookingService) Create(ctx context.Context, claims auth.Claims, input CreateBookingInput) (domain.Booking, error) {
	if claims.Role != "user" {
		return domain.Booking{}, domain.NewAPIError(403, "FORBIDDEN", "booking is available only for role user")
	}
	if input.SlotID == "" {
		return domain.Booking{}, domain.NewAPIError(400, "INVALID_REQUEST", "slotId is required")
	}

	slot, err := s.store.GetSlotByID(ctx, input.SlotID)
	if err != nil {
		return domain.Booking{}, err
	}
	if slot == nil {
		return domain.Booking{}, domain.ErrSlotNotFound
	}
	if slot.Start.Before(s.clock.Now()) {
		return domain.Booking{}, domain.NewAPIError(400, "INVALID_REQUEST", "cannot create booking for past slot")
	}

	var conferenceLink *string
	if input.CreateConferenceLink {
		link, err := s.conferenceClient.CreateLink(ctx, input.SlotID, claims.UserID)
		if err != nil {
			return domain.Booking{}, domain.NewAPIError(500, "INTERNAL_ERROR", "failed to create conference link")
		}
		conferenceLink = &link
	}

	return s.store.CreateBooking(ctx, postgres.CreateBookingParams{
		SlotID:         input.SlotID,
		UserID:         claims.UserID,
		ConferenceLink: conferenceLink,
	})
}

func (s BookingService) Cancel(ctx context.Context, claims auth.Claims, bookingID string) (domain.Booking, error) {
	if claims.Role != "user" {
		return domain.Booking{}, domain.NewAPIError(403, "FORBIDDEN", "booking cancellation is available only for role user")
	}

	booking, err := s.store.GetBookingByID(ctx, bookingID)
	if err != nil {
		return domain.Booking{}, err
	}
	if booking == nil {
		return domain.Booking{}, domain.ErrBookingNotFound
	}
	if booking.UserID != claims.UserID {
		return domain.Booking{}, domain.NewAPIError(403, "FORBIDDEN", "cannot cancel another user's booking")
	}
	if booking.Status == "cancelled" {
		return *booking, nil
	}

	cancelled, err := s.store.CancelBooking(ctx, bookingID)
	if err != nil {
		return domain.Booking{}, err
	}
	if cancelled == nil {
		current, currentErr := s.store.GetBookingByID(ctx, bookingID)
		if currentErr != nil {
			return domain.Booking{}, currentErr
		}
		if current == nil {
			return domain.Booking{}, domain.ErrBookingNotFound
		}
		return *current, nil
	}

	return *cancelled, nil
}

func (s BookingService) ListMy(ctx context.Context, claims auth.Claims) ([]domain.Booking, error) {
	if claims.Role != "user" {
		return nil, domain.NewAPIError(403, "FORBIDDEN", "bookings list is available only for role user")
	}
	return s.store.ListUserBookings(ctx, claims.UserID, s.clock.Now())
}

func (s BookingService) ListAll(ctx context.Context, claims auth.Claims, page, pageSize string) (BookingListResult, error) {
	if claims.Role != "admin" {
		return BookingListResult{}, domain.NewAPIError(403, "FORBIDDEN", "admin role required")
	}

	parsedPage := 1
	parsedPageSize := 20
	if page != "" {
		value, err := strconv.Atoi(page)
		if err != nil || value < 1 {
			return BookingListResult{}, domain.NewAPIError(400, "INVALID_REQUEST", "page must be a positive integer")
		}
		parsedPage = value
	}
	if pageSize != "" {
		value, err := strconv.Atoi(pageSize)
		if err != nil || value < 1 || value > 100 {
			return BookingListResult{}, domain.NewAPIError(400, "INVALID_REQUEST", "pageSize must be between 1 and 100")
		}
		parsedPageSize = value
	}

	bookings, total, err := s.store.ListBookings(ctx, parsedPage, parsedPageSize)
	if err != nil {
		return BookingListResult{}, err
	}

	return BookingListResult{Bookings: bookings, Total: total}, nil
}
