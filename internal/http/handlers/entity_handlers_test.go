package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/conference"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/repository/postgres"
	"room-booking-service/internal/service"
)

type handlerFixedClock struct{ now time.Time }

func (c handlerFixedClock) Now() time.Time { return c.now }

type roomStoreHandlerStub struct {
	listRoomsFn  func(ctx context.Context) ([]domain.Room, error)
	createRoomFn func(ctx context.Context, params postgres.CreateRoomParams) (domain.Room, error)
}

func (s roomStoreHandlerStub) ListRooms(ctx context.Context) ([]domain.Room, error) {
	return s.listRoomsFn(ctx)
}

func (s roomStoreHandlerStub) CreateRoom(ctx context.Context, params postgres.CreateRoomParams) (domain.Room, error) {
	return s.createRoomFn(ctx, params)
}

type scheduleStoreHandlerStub struct {
	roomExistsFn func(ctx context.Context, roomID string) (bool, error)
	createFn     func(ctx context.Context, params postgres.CreateScheduleParams, generateFromDate time.Time) (domain.Schedule, error)
}

func (s scheduleStoreHandlerStub) RoomExists(ctx context.Context, roomID string) (bool, error) {
	return s.roomExistsFn(ctx, roomID)
}

func (s scheduleStoreHandlerStub) CreateScheduleWithSlots(ctx context.Context, params postgres.CreateScheduleParams, generateFromDate time.Time) (domain.Schedule, error) {
	return s.createFn(ctx, params, generateFromDate)
}

type slotStoreHandlerStub struct {
	roomExistsFn    func(ctx context.Context, roomID string) (bool, error)
	ensureFn        func(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error
	listAvailableFn func(ctx context.Context, roomID string, date time.Time) ([]domain.Slot, error)
}

func (s slotStoreHandlerStub) RoomExists(ctx context.Context, roomID string) (bool, error) {
	return s.roomExistsFn(ctx, roomID)
}

func (s slotStoreHandlerStub) EnsureSlotsGenerated(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error {
	return s.ensureFn(ctx, roomID, requestedDate, horizonDays)
}

func (s slotStoreHandlerStub) ListAvailableSlots(ctx context.Context, roomID string, date time.Time) ([]domain.Slot, error) {
	return s.listAvailableFn(ctx, roomID, date)
}

type bookingStoreHandlerStub struct {
	getSlotFn       func(ctx context.Context, slotID string) (*domain.Slot, error)
	createBookingFn func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error)
	getBookingFn    func(ctx context.Context, bookingID string) (*domain.Booking, error)
	cancelBookingFn func(ctx context.Context, bookingID string) (*domain.Booking, error)
	listUserFn      func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error)
	listAllFn       func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error)
}

func (s bookingStoreHandlerStub) GetSlotByID(ctx context.Context, slotID string) (*domain.Slot, error) {
	return s.getSlotFn(ctx, slotID)
}

func (s bookingStoreHandlerStub) CreateBooking(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
	return s.createBookingFn(ctx, params)
}

func (s bookingStoreHandlerStub) GetBookingByID(ctx context.Context, bookingID string) (*domain.Booking, error) {
	return s.getBookingFn(ctx, bookingID)
}

func (s bookingStoreHandlerStub) CancelBooking(ctx context.Context, bookingID string) (*domain.Booking, error) {
	return s.cancelBookingFn(ctx, bookingID)
}

func (s bookingStoreHandlerStub) ListUserBookings(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) {
	return s.listUserFn(ctx, userID, now)
}

func (s bookingStoreHandlerStub) ListBookings(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) {
	return s.listAllFn(ctx, page, pageSize)
}

func withClaims(request *http.Request, claims auth.Claims) *http.Request {
	return request.WithContext(auth.WithClaims(request.Context(), claims))
}

type authStoreHandlerStub struct {
	createUserFn     func(ctx context.Context, params postgres.CreateUserParams) (domain.User, error)
	getUserByEmailFn func(ctx context.Context, email string) (*domain.User, string, error)
}

func (s authStoreHandlerStub) CreateUser(ctx context.Context, params postgres.CreateUserParams) (domain.User, error) {
	return s.createUserFn(ctx, params)
}

func (s authStoreHandlerStub) GetUserByEmail(ctx context.Context, email string) (*domain.User, string, error) {
	return s.getUserByEmailFn(ctx, email)
}

func TestAuthHandlerRegisterSuccess(t *testing.T) {
	t.Parallel()

	authService := service.NewAuthService(authStoreHandlerStub{
		createUserFn: func(ctx context.Context, params postgres.CreateUserParams) (domain.User, error) {
			return domain.User{ID: "user-1", Email: params.Email, Role: params.Role}, nil
		},
		getUserByEmailFn: func(ctx context.Context, email string) (*domain.User, string, error) {
			return nil, "", nil
		},
	}, auth.NewJWTManager("secret"))
	handler := NewAuthHandler(auth.NewJWTManager("secret"), authService)

	request := httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"email":"user@example.com","password":"password","role":"user"}`))
	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusCreated)
	}
}

func TestAuthHandlerRegisterInvalidBody(t *testing.T) {
	t.Parallel()

	handler := NewAuthHandler(auth.NewJWTManager("secret"), service.AuthService{})
	request := httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"email"`))
	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestAuthHandlerLoginSuccess(t *testing.T) {
	t.Parallel()

	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("GenerateFromPassword() error = %v", err)
	}

	authService := service.NewAuthService(authStoreHandlerStub{
		createUserFn: func(ctx context.Context, params postgres.CreateUserParams) (domain.User, error) {
			return domain.User{}, nil
		},
		getUserByEmailFn: func(ctx context.Context, email string) (*domain.User, string, error) {
			return &domain.User{ID: "user-1", Role: "user"}, string(hash), nil
		},
	}, auth.NewJWTManager("secret"))
	handler := NewAuthHandler(auth.NewJWTManager("secret"), authService)

	request := httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(`{"email":"user@example.com","password":"password"}`))
	recorder := httptest.NewRecorder()

	handler.Login(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestRoomsHandlerCreateSuccess(t *testing.T) {
	t.Parallel()

	handler := NewRoomsHandler(service.NewRoomService(roomStoreHandlerStub{
		listRoomsFn: func(ctx context.Context) ([]domain.Room, error) { return nil, nil },
		createRoomFn: func(ctx context.Context, params postgres.CreateRoomParams) (domain.Room, error) {
			return domain.Room{ID: "room-1", Name: params.Name}, nil
		},
	}))

	request := withClaims(httptest.NewRequest(http.MethodPost, "/rooms/create", bytes.NewBufferString(`{"name":" Room A "}`)), auth.Claims{Role: "admin"})
	recorder := httptest.NewRecorder()

	handler.Create(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusCreated)
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte(`"id":"room-1"`)) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

func TestRoomsHandlerCreateInvalidBody(t *testing.T) {
	t.Parallel()

	handler := NewRoomsHandler(service.RoomService{})
	request := withClaims(httptest.NewRequest(http.MethodPost, "/rooms/create", bytes.NewBufferString(`{"name"`)), auth.Claims{Role: "admin"})
	recorder := httptest.NewRecorder()

	handler.Create(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestRoomsHandlerListUnauthorizedWithoutClaims(t *testing.T) {
	t.Parallel()

	handler := NewRoomsHandler(service.RoomService{})
	recorder := httptest.NewRecorder()

	handler.List(recorder, httptest.NewRequest(http.MethodGet, "/rooms/list", nil))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}

func TestRoomsHandlerListSuccess(t *testing.T) {
	t.Parallel()

	handler := NewRoomsHandler(service.NewRoomService(roomStoreHandlerStub{
		listRoomsFn: func(ctx context.Context) ([]domain.Room, error) {
			return []domain.Room{{ID: "room-1", Name: "Room A"}}, nil
		},
		createRoomFn: func(ctx context.Context, params postgres.CreateRoomParams) (domain.Room, error) {
			return domain.Room{}, nil
		},
	}))
	request := withClaims(httptest.NewRequest(http.MethodGet, "/rooms/list", nil), auth.Claims{Role: "user"})
	recorder := httptest.NewRecorder()

	handler.List(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestRoomsHandlerListServiceError(t *testing.T) {
	t.Parallel()

	handler := NewRoomsHandler(service.NewRoomService(roomStoreHandlerStub{
		listRoomsFn: func(ctx context.Context) ([]domain.Room, error) {
			return nil, domain.NewAPIError(500, "INTERNAL_ERROR", "boom")
		},
		createRoomFn: func(ctx context.Context, params postgres.CreateRoomParams) (domain.Room, error) {
			return domain.Room{}, nil
		},
	}))
	request := withClaims(httptest.NewRequest(http.MethodGet, "/rooms/list", nil), auth.Claims{Role: "user"})
	recorder := httptest.NewRecorder()

	handler.List(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
}

func TestSchedulesHandlerCreateSuccess(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	handler := NewSchedulesHandler(service.NewScheduleService(scheduleStoreHandlerStub{
		roomExistsFn: func(ctx context.Context, roomID string) (bool, error) { return true, nil },
		createFn: func(ctx context.Context, params postgres.CreateScheduleParams, generateFromDate time.Time) (domain.Schedule, error) {
			return domain.Schedule{
				ID:         "schedule-1",
				RoomID:     params.RoomID,
				DaysOfWeek: params.DaysOfWeek,
				StartTime:  params.StartTime,
				EndTime:    params.EndTime,
			}, nil
		},
	}, handlerFixedClock{now: now}))

	request := withClaims(httptest.NewRequest(http.MethodPost, "/rooms/room-1/schedule/create", bytes.NewBufferString(`{"roomId":"room-1","daysOfWeek":[1,3],"startTime":"09:00","endTime":"10:00"}`)), auth.Claims{Role: "admin"})
	request.SetPathValue("roomId", "room-1")
	recorder := httptest.NewRecorder()

	handler.Create(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusCreated)
	}
}

func TestSchedulesHandlerCreateInvalidBody(t *testing.T) {
	t.Parallel()

	handler := NewSchedulesHandler(service.ScheduleService{})
	request := withClaims(httptest.NewRequest(http.MethodPost, "/rooms/room-1/schedule/create", bytes.NewBufferString(`{"roomId"`)), auth.Claims{Role: "admin"})
	request.SetPathValue("roomId", "room-1")
	recorder := httptest.NewRecorder()

	handler.Create(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestSchedulesHandlerCreateConflict(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	handler := NewSchedulesHandler(service.NewScheduleService(scheduleStoreHandlerStub{
		roomExistsFn: func(ctx context.Context, roomID string) (bool, error) { return true, nil },
		createFn: func(ctx context.Context, params postgres.CreateScheduleParams, generateFromDate time.Time) (domain.Schedule, error) {
			return domain.Schedule{}, domain.ErrScheduleExists
		},
	}, handlerFixedClock{now: now}))

	request := withClaims(httptest.NewRequest(http.MethodPost, "/rooms/room-1/schedule/create", bytes.NewBufferString(`{"roomId":"room-1","daysOfWeek":[1],"startTime":"09:00","endTime":"10:00"}`)), auth.Claims{Role: "admin"})
	request.SetPathValue("roomId", "room-1")
	recorder := httptest.NewRecorder()

	handler.Create(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusConflict)
	}
}

func TestSlotsHandlerListValidatesDate(t *testing.T) {
	t.Parallel()

	handler := NewSlotsHandler(service.SlotService{})
	request := withClaims(httptest.NewRequest(http.MethodGet, "/rooms/room-1/slots/list?date=bad-date", nil), auth.Claims{Role: "user"})
	request.SetPathValue("roomId", "room-1")
	recorder := httptest.NewRecorder()

	handler.List(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestSlotsHandlerListRequiresDate(t *testing.T) {
	t.Parallel()

	handler := NewSlotsHandler(service.SlotService{})
	request := withClaims(httptest.NewRequest(http.MethodGet, "/rooms/room-1/slots/list", nil), auth.Claims{Role: "user"})
	request.SetPathValue("roomId", "room-1")
	recorder := httptest.NewRecorder()

	handler.List(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestSlotsHandlerListSuccess(t *testing.T) {
	t.Parallel()

	targetDate := time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC)
	handler := NewSlotsHandler(service.NewSlotService(slotStoreHandlerStub{
		roomExistsFn: func(ctx context.Context, roomID string) (bool, error) { return true, nil },
		ensureFn:     func(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error { return nil },
		listAvailableFn: func(ctx context.Context, roomID string, date time.Time) ([]domain.Slot, error) {
			return []domain.Slot{{ID: "slot-1", RoomID: roomID, Start: date.Add(9 * time.Hour), End: date.Add(9*time.Hour + 30*time.Minute)}}, nil
		},
	}))

	request := withClaims(httptest.NewRequest(http.MethodGet, "/rooms/room-1/slots/list?date=2026-04-06", nil), auth.Claims{Role: "user"})
	request.SetPathValue("roomId", "room-1")
	recorder := httptest.NewRecorder()

	handler.List(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte(`"id":"slot-1"`)) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
	_ = targetDate
}

func TestSlotsHandlerListRoomNotFound(t *testing.T) {
	t.Parallel()

	handler := NewSlotsHandler(service.NewSlotService(slotStoreHandlerStub{
		roomExistsFn: func(ctx context.Context, roomID string) (bool, error) { return false, nil },
		ensureFn:     func(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error { return nil },
		listAvailableFn: func(ctx context.Context, roomID string, date time.Time) ([]domain.Slot, error) {
			return nil, nil
		},
	}))

	request := withClaims(httptest.NewRequest(http.MethodGet, "/rooms/room-1/slots/list?date=2026-04-06", nil), auth.Claims{Role: "user"})
	request.SetPathValue("roomId", "room-1")
	recorder := httptest.NewRecorder()

	handler.List(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
}

func TestBookingsHandlerCreateSuccess(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	handler := NewBookingsHandler(service.NewBookingService(bookingStoreHandlerStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) {
			return &domain.Slot{ID: slotID, Start: now.Add(time.Hour)}, nil
		},
		createBookingFn: func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
			return domain.Booking{ID: "booking-1", SlotID: params.SlotID, UserID: params.UserID, Status: "active"}, nil
		},
		getBookingFn:    func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		listUserFn:      func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn:       func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, handlerFixedClock{now: now}, conference.MockClient{}))

	request := withClaims(httptest.NewRequest(http.MethodPost, "/bookings/create", bytes.NewBufferString(`{"slotId":"slot-1"}`)), auth.Claims{Role: "user", UserID: "user-1"})
	recorder := httptest.NewRecorder()

	handler.Create(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusCreated)
	}
}

func TestBookingsHandlerCreateInvalidBody(t *testing.T) {
	t.Parallel()

	handler := NewBookingsHandler(service.BookingService{})
	request := withClaims(httptest.NewRequest(http.MethodPost, "/bookings/create", bytes.NewBufferString(`{"slotId"`)), auth.Claims{Role: "user", UserID: "user-1"})
	recorder := httptest.NewRecorder()

	handler.Create(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestBookingsHandlerCreateConflict(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	handler := NewBookingsHandler(service.NewBookingService(bookingStoreHandlerStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) {
			return &domain.Slot{ID: slotID, Start: now.Add(time.Hour)}, nil
		},
		createBookingFn: func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
			return domain.Booking{}, domain.ErrSlotAlreadyBooked
		},
		getBookingFn:    func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		listUserFn:      func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn:       func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, handlerFixedClock{now: now}, conference.MockClient{}))

	request := withClaims(httptest.NewRequest(http.MethodPost, "/bookings/create", bytes.NewBufferString(`{"slotId":"slot-1"}`)), auth.Claims{Role: "user", UserID: "user-1"})
	recorder := httptest.NewRecorder()

	handler.Create(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusConflict)
	}
}

func TestBookingsHandlerCancelSuccess(t *testing.T) {
	t.Parallel()

	cancelledAt := time.Date(2026, 4, 5, 11, 0, 0, 0, time.UTC)
	handler := NewBookingsHandler(service.NewBookingService(bookingStoreHandlerStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) { return nil, nil },
		createBookingFn: func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
			return domain.Booking{}, nil
		},
		getBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{ID: bookingID, UserID: "user-1", Status: "active"}, nil
		},
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{ID: bookingID, UserID: "user-1", Status: "cancelled", CancelledAt: &cancelledAt}, nil
		},
		listUserFn: func(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn:  func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, handlerFixedClock{now: cancelledAt}, conference.MockClient{}))

	request := withClaims(httptest.NewRequest(http.MethodPost, "/bookings/booking-1/cancel", nil), auth.Claims{Role: "user", UserID: "user-1"})
	request.SetPathValue("bookingId", "booking-1")
	recorder := httptest.NewRecorder()

	handler.Cancel(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestBookingsHandlerCancelUnauthorizedWithoutClaims(t *testing.T) {
	t.Parallel()

	handler := NewBookingsHandler(service.BookingService{})
	request := httptest.NewRequest(http.MethodPost, "/bookings/booking-1/cancel", nil)
	request.SetPathValue("bookingId", "booking-1")
	recorder := httptest.NewRecorder()

	handler.Cancel(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}

func TestBookingsHandlerListMySuccess(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	handler := NewBookingsHandler(service.NewBookingService(bookingStoreHandlerStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) { return nil, nil },
		createBookingFn: func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
			return domain.Booking{}, nil
		},
		getBookingFn:    func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		listUserFn: func(ctx context.Context, userID string, at time.Time) ([]domain.Booking, error) {
			return []domain.Booking{{ID: "booking-1", UserID: userID, Status: "active"}}, nil
		},
		listAllFn: func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, handlerFixedClock{now: now}, conference.MockClient{}))

	request := withClaims(httptest.NewRequest(http.MethodGet, "/bookings/my", nil), auth.Claims{Role: "user", UserID: "user-1"})
	recorder := httptest.NewRecorder()

	handler.ListMy(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestBookingsHandlerListMyUnauthorizedWithoutClaims(t *testing.T) {
	t.Parallel()

	handler := NewBookingsHandler(service.BookingService{})
	recorder := httptest.NewRecorder()

	handler.ListMy(recorder, httptest.NewRequest(http.MethodGet, "/bookings/my", nil))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}

func TestBookingsHandlerListAllSuccess(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	handler := NewBookingsHandler(service.NewBookingService(bookingStoreHandlerStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) { return nil, nil },
		createBookingFn: func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
			return domain.Booking{}, nil
		},
		getBookingFn:    func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		listUserFn:      func(ctx context.Context, userID string, at time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn: func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) {
			return []domain.Booking{{ID: "booking-1", Status: "active"}}, 1, nil
		},
	}, handlerFixedClock{now: now}, conference.MockClient{}))

	request := withClaims(httptest.NewRequest(http.MethodGet, "/bookings/list?page=2&pageSize=5", nil), auth.Claims{Role: "admin", UserID: "admin-1"})
	recorder := httptest.NewRecorder()

	handler.ListAll(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response struct {
		Pagination struct {
			Page     int `json:"page"`
			PageSize int `json:"pageSize"`
			Total    int `json:"total"`
		} `json:"pagination"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Pagination.Page != 2 || response.Pagination.PageSize != 5 || response.Pagination.Total != 1 {
		t.Fatalf("unexpected pagination: %+v", response.Pagination)
	}
}

func TestBookingsHandlerListAllInvalidPagination(t *testing.T) {
	t.Parallel()

	handler := NewBookingsHandler(service.NewBookingService(bookingStoreHandlerStub{
		getSlotFn: func(ctx context.Context, slotID string) (*domain.Slot, error) { return nil, nil },
		createBookingFn: func(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
			return domain.Booking{}, nil
		},
		getBookingFn:    func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) { return nil, nil },
		listUserFn:      func(ctx context.Context, userID string, at time.Time) ([]domain.Booking, error) { return nil, nil },
		listAllFn:       func(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) { return nil, 0, nil },
	}, handlerFixedClock{now: time.Now().UTC()}, conference.MockClient{}))

	request := withClaims(httptest.NewRequest(http.MethodGet, "/bookings/list?page=0", nil), auth.Claims{Role: "admin", UserID: "admin-1"})
	recorder := httptest.NewRecorder()

	handler.ListAll(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestBookingsHandlerListAllUnauthorizedWithoutClaims(t *testing.T) {
	t.Parallel()

	handler := NewBookingsHandler(service.BookingService{})
	recorder := httptest.NewRecorder()

	handler.ListAll(recorder, httptest.NewRequest(http.MethodGet, "/bookings/list", nil))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}
