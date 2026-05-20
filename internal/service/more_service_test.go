package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/conference"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/repository/postgres"
)

func TestAuthServiceRegisterInvalidEmail(t *testing.T) {
	t.Parallel()

	service := NewAuthService(authStoreStub{}, auth.NewJWTManager("secret"))
	_, err := service.Register(context.Background(), RegisterInput{
		Email:    "bad-email",
		Password: "password",
		Role:     "user",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestAuthServiceRegisterMissingPassword(t *testing.T) {
	t.Parallel()

	service := NewAuthService(authStoreStub{}, auth.NewJWTManager("secret"))
	_, err := service.Register(context.Background(), RegisterInput{
		Email: "user@example.com",
		Role:  "user",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestAuthServiceLoginRejectsBadPassword(t *testing.T) {
	t.Parallel()

	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("GenerateFromPassword() error = %v", err)
	}

	service := NewAuthService(authStoreStub{
		getUserByEmailFn: func(ctx context.Context, email string) (*domain.User, string, error) {
			return &domain.User{ID: "user-1", Role: "user"}, string(hash), nil
		},
	}, auth.NewJWTManager("secret"))

	if _, err := service.Login(context.Background(), LoginInput{Email: "user@example.com", Password: "wrong"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestRoomServiceCreateForbidden(t *testing.T) {
	t.Parallel()

	service := NewRoomService(roomStoreStub{})
	_, err := service.Create(context.Background(), auth.Claims{Role: "user"}, CreateRoomInput{Name: "Room A"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestRoomServiceCreateInvalidCapacity(t *testing.T) {
	t.Parallel()

	service := NewRoomService(roomStoreStub{})
	zero := 0
	_, err := service.Create(context.Background(), auth.Claims{Role: "admin"}, CreateRoomInput{Name: "Room A", Capacity: &zero})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestScheduleServiceCreateMismatchedRoomID(t *testing.T) {
	t.Parallel()

	service := NewScheduleService(scheduleStoreStub{}, fixedClock{now: time.Now().UTC()})
	_, err := service.Create(context.Background(), auth.Claims{Role: "admin"}, "room-1", CreateScheduleInput{
		RoomID:     "room-2",
		DaysOfWeek: []int{1},
		StartTime:  "09:00",
		EndTime:    "10:00",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestScheduleServiceCreateSuccess(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	service := NewScheduleService(scheduleStoreStub{
		roomExistsFn: func(ctx context.Context, roomID string) (bool, error) { return true, nil },
		createFn: func(ctx context.Context, params postgres.CreateScheduleParams, generateFromDate time.Time) (domain.Schedule, error) {
			if generateFromDate.Hour() != 0 || generateFromDate.Minute() != 0 {
				t.Fatalf("generateFromDate = %v, want start of day", generateFromDate)
			}
			if !params.GeneratedUntilDate.Equal(time.Date(2026, 4, 18, 0, 0, 0, 0, time.UTC)) {
				t.Fatalf("GeneratedUntilDate = %v", params.GeneratedUntilDate)
			}
			return domain.Schedule{ID: "schedule-1", RoomID: params.RoomID}, nil
		},
	}, fixedClock{now: now})

	schedule, err := service.Create(context.Background(), auth.Claims{Role: "admin"}, "room-1", CreateScheduleInput{
		RoomID:     "room-1",
		DaysOfWeek: []int{1, 3},
		StartTime:  "09:00",
		EndTime:    "10:00",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if schedule.ID != "schedule-1" {
		t.Fatalf("unexpected schedule: %+v", schedule)
	}
}

func TestStartOfDay(t *testing.T) {
	t.Parallel()

	got := startOfDay(time.Date(2026, 4, 5, 18, 45, 0, 0, time.FixedZone("UTC+3", 3*3600)))
	want := time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("startOfDay = %v, want %v", got, want)
	}
}

func TestBookingServiceCreateForbidden(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})
	_, err := service.Create(context.Background(), auth.Claims{Role: "admin"}, CreateBookingInput{SlotID: "slot-1"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceCreateSlotNotFound(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) { return nil, nil },
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	_, err := service.Create(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, CreateBookingInput{SlotID: "slot-1"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceCreateRequiresSlotID(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})
	_, err := service.Create(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, CreateBookingInput{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceCreateReturnsSlotLookupError(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) {
			return nil, errors.New("lookup failed")
		},
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	_, err := service.Create(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, CreateBookingInput{SlotID: "slot-1"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceCreateConferenceFailure(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) {
			return &domain.Slot{ID: slotID, Start: time.Now().UTC().Add(time.Hour)}, nil
		},
	}, fixedClock{now: time.Now().UTC()}, conferenceFailStub{})

	_, err := service.Create(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, CreateBookingInput{
		SlotID:               "slot-1",
		CreateConferenceLink: true,
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceCancelAlreadyCancelled(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		getBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{ID: bookingID, UserID: "user-1", Status: "cancelled"}, nil
		},
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	booking, err := service.Cancel(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, "booking-1")
	if err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if booking.Status != "cancelled" {
		t.Fatalf("unexpected booking: %+v", booking)
	}
}

func TestBookingServiceCancelForbidden(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})
	_, err := service.Cancel(context.Background(), auth.Claims{Role: "admin", UserID: "admin-1"}, "booking-1")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceCancelBookingNotFound(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		getBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return nil, nil
		},
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	_, err := service.Cancel(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, "booking-1")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceCancelFallsBackToCurrentState(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		getBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{ID: bookingID, UserID: "user-1", Status: "active"}, nil
		},
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return nil, nil
		},
		listUserFn: func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn:  func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	booking, err := service.Cancel(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, "booking-1")
	if err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if booking.Status != "active" {
		t.Fatalf("unexpected booking: %+v", booking)
	}
}

func TestBookingServiceCancelFallsBackToCurrentBooking(t *testing.T) {
	t.Parallel()

	var calls int
	service := NewBookingService(bookingStoreStub{
		getBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			calls++
			if calls == 1 {
				return &domain.Booking{ID: bookingID, UserID: "user-1", Status: "active"}, nil
			}
			return &domain.Booking{ID: bookingID, UserID: "user-1", Status: "cancelled"}, nil
		},
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return nil, nil
		},
		listUserFn: func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn:  func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	booking, err := service.Cancel(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, "booking-1")
	if err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if booking.Status != "cancelled" {
		t.Fatalf("unexpected booking: %+v", booking)
	}
}

func TestBookingServiceCancelReturnsCurrentLookupError(t *testing.T) {
	t.Parallel()

	var calls int
	service := NewBookingService(bookingStoreStub{
		getBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			calls++
			if calls == 1 {
				return &domain.Booking{ID: bookingID, UserID: "user-1", Status: "active"}, nil
			}
			return nil, errors.New("reload failed")
		},
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return nil, nil
		},
		listUserFn: func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn:  func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	if _, err := service.Cancel(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, "booking-1"); err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceCancelReturnsBookingNotFoundAfterConcurrentChange(t *testing.T) {
	t.Parallel()

	var calls int
	service := NewBookingService(bookingStoreStub{
		getBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			calls++
			if calls == 1 {
				return &domain.Booking{ID: bookingID, UserID: "user-1", Status: "active"}, nil
			}
			return nil, nil
		},
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return nil, nil
		},
		listUserFn: func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn:  func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	if _, err := service.Cancel(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, "booking-1"); err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceListAllSuccess(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		listAllFn: func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) {
			if page != 2 || pageSize != 5 {
				t.Fatalf("unexpected pagination: page=%d pageSize=%d", page, pageSize)
			}
			return []domain.Booking{{ID: "booking-1"}}, 1, nil
		},
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	result, err := service.ListAll(context.Background(), auth.Claims{Role: "admin"}, "2", "5")
	if err != nil {
		t.Fatalf("ListAll() error = %v", err)
	}
	if result.Total != 1 || len(result.Bookings) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestBookingServiceListMySuccess(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		listUserFn: func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) {
			return []domain.Booking{{ID: "booking-1", UserID: userID}}, nil
		},
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	bookings, err := service.ListMy(context.Background(), auth.Claims{Role: "user", UserID: "user-1"})
	if err != nil {
		t.Fatalf("ListMy() error = %v", err)
	}
	if len(bookings) != 1 {
		t.Fatalf("unexpected bookings: %#v", bookings)
	}
}

func TestBookingServiceListAllForbidden(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})
	if _, err := service.ListAll(context.Background(), auth.Claims{Role: "user"}, "", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceListAllInvalidPageSize(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})
	if _, err := service.ListAll(context.Background(), auth.Claims{Role: "admin"}, "1", "101"); err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceListAllReturnsStoreError(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		listAllFn: func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) {
			return nil, 0, errors.New("list failed")
		},
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	if _, err := service.ListAll(context.Background(), auth.Claims{Role: "admin"}, "", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestBookingServiceCancelReturnsStoreError(t *testing.T) {
	t.Parallel()

	service := NewBookingService(bookingStoreStub{
		getBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return nil, errors.New("boom")
		},
	}, fixedClock{now: time.Now().UTC()}, conference.MockClient{})

	if _, err := service.Cancel(context.Background(), auth.Claims{Role: "user", UserID: "user-1"}, "booking-1"); err == nil {
		t.Fatal("expected error")
	}
}
