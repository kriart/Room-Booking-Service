package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/conference"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/repository/postgres"
)

type bookingStoreStub struct {
	getSlotFn       func(ctx context.Context, slotID string) (*domain.Slot, error)
	createBookingFn func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error)
	getBookingFn    func(ctx context.Context, bookingID string) (*domain.Booking, error)
	cancelBookingFn func(ctx context.Context, bookingID string) (*domain.Booking, error)
	listUserFn      func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error)
	listAllFn       func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error)
}

func (s bookingStoreStub) GetSlotByID(ctx context.Context, slotID string) (*domain.Slot, error) {
	return s.getSlotFn(ctx, slotID)
}
func (s bookingStoreStub) CreateBooking(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
	return s.createBookingFn(ctx, params)
}
func (s bookingStoreStub) GetBookingByID(ctx context.Context, bookingID string) (*domain.Booking, error) {
	return s.getBookingFn(ctx, bookingID)
}
func (s bookingStoreStub) CancelBooking(ctx context.Context, bookingID string) (*domain.Booking, error) {
	return s.cancelBookingFn(ctx, bookingID)
}
func (s bookingStoreStub) ListUserBookings(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) {
	return s.listUserFn(ctx, userID, now)
}
func (s bookingStoreStub) ListBookings(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) {
	return s.listAllFn(ctx, page, pageSize)
}

func TestBookingServiceCreateRejectsPastSlot(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) {
			return &domain.Slot{ID: slotID, Start: time.Date(2026, 4, 5, 9, 0, 0, 0, time.UTC)}, nil
		},
		createBookingFn: func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
			return domain.Booking{}, nil
		},
	}, fixedClock{now: time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)}, conference.MockClient{})

	_, err := service.Create(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, CreateBookingInput{SlotID: "slot-1"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceCancelRejectsForeignBooking(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) { return nil, nil },
		createBookingFn: func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
			return domain.Booking{}, nil
		},
		getBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{ID: bookingID, UserID: "user-2", Status: "active"}, nil
		},
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		listUserFn:      func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn:       func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, fixedClock{now: time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)}, conference.MockClient{})

	_, err := service.Cancel(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, "booking-1")
	if err == nil {
		t.Fatal("expected error")
	}
}

type conferenceFailStub struct{}

func (conferenceFailStub) CreateLink(ctx context.Context, slotID, userID string) (string, error) {
	return "", context.DeadlineExceeded
}

func TestBookingServiceCreateSuccessWithConference(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) {
			return &domain.Slot{ID: slotID, Start: time.Date(2026, 4, 5, 11, 0, 0, 0, time.UTC)}, nil
		},
		createBookingFn: func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
			if params.ConferenceLink == nil {
				t.Fatal("expected conference link")
			}
			return domain.Booking{ID: "booking-1", SlotID: params.SlotID, UserID: params.UserID, ConferenceLink: params.ConferenceLink}, nil
		},
		getBookingFn:    func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		listUserFn:      func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn:       func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, fixedClock{now: time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)}, conference.MockClient{})

	booking, err := service.Create(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, CreateBookingInput{SlotID: "slot-1", CreateConferenceLink: true})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if booking.ConferenceLink == nil {
		t.Fatal("expected conference link")
	}
}

func TestBookingServiceCreateFailsAfterConferenceLinkReceived(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) {
			return &domain.Slot{ID: slotID, Start: time.Date(2026, 4, 5, 11, 0, 0, 0, time.UTC)}, nil
		},
		createBookingFn: func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
			if params.ConferenceLink == nil {
				t.Fatal("expected conference link")
			}
			return domain.Booking{}, errors.New("insert failed")
		},
		getBookingFn:    func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		listUserFn:      func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn:       func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, fixedClock{now: time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)}, conference.MockClient{})

	_, err := service.Create(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, CreateBookingInput{
		SlotID:               "slot-1",
		CreateConferenceLink: true,
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceListAllInvalidPagination(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})
	_, err := service.ListAll(context.Background(), auth.Claims{Role: "admin"}, "0", "20")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceListMyForbidden(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})
	_, err := service.ListMy(context.Background(), auth.Claims{Role: "admin"})
	if err == nil {
		t.Fatal("expected error")
	}
}
