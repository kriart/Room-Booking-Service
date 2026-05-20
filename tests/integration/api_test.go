package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/clock"
	"room-booking-service/internal/conference"
	"room-booking-service/internal/domain"
	httptransport "room-booking-service/internal/http"
	"room-booking-service/internal/http/handlers"
	"room-booking-service/internal/repository/postgres"
	"room-booking-service/internal/service"
)

func newServer(t *testing.T) (*httptest.Server, sqlmock.Sqlmock, func()) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New(): %v", err)
	}

	router := httptransport.NewRouter(httptransport.Dependencies{
		JWTSecret: "secret",
		Store:     postgres.NewStore(db),
	})
	server := httptest.NewServer(router)
	cleanup := func() {
		server.Close()
		_ = db.Close()
	}
	return server, mock, cleanup
}

func tokenForRole(t *testing.T, client *http.Client, baseURL, role string) string {
	t.Helper()
	body := bytes.NewBufferString(fmt.Sprintf(`{"role":"%s"}`, role))
	request, err := http.NewRequest(http.MethodPost, baseURL+"/dummyLogin", body)
	if err != nil {
		t.Fatalf("NewRequest(): %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("client.Do(): %v", err)
	}
	defer response.Body.Close()

	var payload struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("Decode(): %v", err)
	}
	return payload.Token
}

func TestCreateRoomScheduleAndBookingFlow(t *testing.T) {
	t.Parallel()

	server, mock, cleanup := newServer(t)
	defer cleanup()
	client := server.Client()

	adminToken := tokenForRole(t, client, server.URL, "admin")
	userToken := tokenForRole(t, client, server.URL, "user")

	today := time.Now().UTC()
	dayStart := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	generatedUntil := dayStart.AddDate(0, 0, 13)
	tomorrow := dayStart.AddDate(0, 0, 1)
	tomorrowEnd := tomorrow.Add(30 * time.Minute)
	createdAt := dayStart.Add(10 * time.Hour)

	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO rooms")).
		WithArgs("Room A", nil, nil).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "description", "capacity", "created_at"}).
			AddRow("room-1", "Room A", nil, nil, createdAt))

	mock.ExpectQuery(regexp.QuoteMeta("SELECT EXISTS (SELECT 1 FROM rooms WHERE id = $1)")).
		WithArgs("room-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO schedules")).
		WithArgs("room-1", "09:00", "10:00", generatedUntil.Format("2006-01-02")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow("schedule-1", createdAt))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schedule_days")).WithArgs("schedule-1", 1).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("WITH schedule_data AS")).
		WithArgs("schedule-1", dayStart.Format("2006-01-02"), generatedUntil.Format("2006-01-02")).
		WillReturnResult(sqlmock.NewResult(0, 4))
	mock.ExpectCommit()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT EXISTS (SELECT 1 FROM rooms WHERE id = $1)")).
		WithArgs("room-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, generated_until_date")).
		WithArgs("room-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "generated_until_date"}).AddRow("schedule-1", generatedUntil))
	mock.ExpectCommit()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT s.id, s.room_id, s.start_time, s.end_time, s.created_at")).
		WithArgs("room-1", tomorrow, tomorrow.AddDate(0, 0, 1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "room_id", "start_time", "end_time", "created_at"}).
			AddRow("slot-1", "room-1", tomorrow, tomorrowEnd, createdAt))

	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, room_id, start_time, end_time, created_at")).
		WithArgs("slot-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "room_id", "start_time", "end_time", "created_at"}).
			AddRow("slot-1", "room-1", tomorrow, tomorrowEnd, createdAt))
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO bookings")).
		WithArgs("slot-1", "22222222-2222-2222-2222-222222222222", nil).
		WillReturnRows(sqlmock.NewRows([]string{"id", "slot_id", "user_id", "status", "conference_link", "created_at", "cancelled_at"}).
			AddRow("booking-1", "slot-1", "22222222-2222-2222-2222-222222222222", "active", nil, createdAt, nil))

	createRoomReq, _ := http.NewRequest(http.MethodPost, server.URL+"/rooms/create", bytes.NewBufferString(`{"name":"Room A"}`))
	createRoomReq.Header.Set("Authorization", "Bearer "+adminToken)
	createRoomReq.Header.Set("Content-Type", "application/json")
	createRoomResp, err := client.Do(createRoomReq)
	if err != nil || createRoomResp.StatusCode != http.StatusCreated {
		t.Fatalf("create room failed: err=%v status=%v", err, createRoomResp.StatusCode)
	}
	createRoomResp.Body.Close()

	scheduleBody := `{"roomId":"room-1","daysOfWeek":[1],"startTime":"09:00","endTime":"10:00"}`
	createScheduleReq, _ := http.NewRequest(http.MethodPost, server.URL+"/rooms/room-1/schedule/create", bytes.NewBufferString(scheduleBody))
	createScheduleReq.Header.Set("Authorization", "Bearer "+adminToken)
	createScheduleReq.Header.Set("Content-Type", "application/json")
	createScheduleResp, err := client.Do(createScheduleReq)
	if err != nil || createScheduleResp.StatusCode != http.StatusCreated {
		t.Fatalf("create schedule failed: err=%v status=%v", err, createScheduleResp.StatusCode)
	}
	createScheduleResp.Body.Close()

	slotsReq, _ := http.NewRequest(http.MethodGet, server.URL+"/rooms/room-1/slots/list?date="+tomorrow.Format("2006-01-02"), nil)
	slotsReq.Header.Set("Authorization", "Bearer "+userToken)
	slotsResp, err := client.Do(slotsReq)
	if err != nil || slotsResp.StatusCode != http.StatusOK {
		t.Fatalf("list slots failed: err=%v status=%v", err, slotsResp.StatusCode)
	}
	var slotsPayload struct {
		Slots []struct {
			ID string `json:"id"`
		} `json:"slots"`
	}
	if err := json.NewDecoder(slotsResp.Body).Decode(&slotsPayload); err != nil {
		t.Fatalf("Decode slots: %v", err)
	}
	slotsResp.Body.Close()
	if len(slotsPayload.Slots) != 1 || slotsPayload.Slots[0].ID != "slot-1" {
		t.Fatalf("unexpected slots payload: %#v", slotsPayload)
	}

	createBookingReq, _ := http.NewRequest(http.MethodPost, server.URL+"/bookings/create", bytes.NewBufferString(`{"slotId":"slot-1"}`))
	createBookingReq.Header.Set("Authorization", "Bearer "+userToken)
	createBookingReq.Header.Set("Content-Type", "application/json")
	createBookingResp, err := client.Do(createBookingReq)
	if err != nil || createBookingResp.StatusCode != http.StatusCreated {
		t.Fatalf("create booking failed: err=%v status=%v", err, createBookingResp.StatusCode)
	}
	createBookingResp.Body.Close()

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("ExpectationsWereMet() = %v", err)
	}
}

type bookingStoreStub struct {
	getBookingFn    func(ctx context.Context, bookingID string) (*domain.Booking, error)
	cancelBookingFn func(ctx context.Context, bookingID string) (*domain.Booking, error)
}

func (s bookingStoreStub) GetSlotByID(ctx context.Context, slotID string) (*domain.Slot, error) {
	return nil, nil
}
func (s bookingStoreStub) CreateBooking(ctx context.Context, params postgres.CreateBookingParams) (domain.Booking, error) {
	return domain.Booking{}, nil
}
func (s bookingStoreStub) GetBookingByID(ctx context.Context, bookingID string) (*domain.Booking, error) {
	return s.getBookingFn(ctx, bookingID)
}
func (s bookingStoreStub) CancelBooking(ctx context.Context, bookingID string) (*domain.Booking, error) {
	return s.cancelBookingFn(ctx, bookingID)
}
func (s bookingStoreStub) ListUserBookings(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) {
	return nil, nil
}
func (s bookingStoreStub) ListBookings(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) {
	return nil, 0, nil
}

func TestCancelBookingHandlerFlow(t *testing.T) {
	t.Parallel()

	bookingService := service.NewBookingService(bookingStoreStub{
		getBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			return &domain.Booking{ID: bookingID, UserID: "22222222-2222-2222-2222-222222222222", Status: "active"}, nil
		},
		cancelBookingFn: func(ctx context.Context, bookingID string) (*domain.Booking, error) {
			createdAt := time.Now().UTC()
			cancelledAt := createdAt.Add(time.Hour)
			return &domain.Booking{ID: bookingID, UserID: "22222222-2222-2222-2222-222222222222", Status: "cancelled", CreatedAt: &createdAt, CancelledAt: &cancelledAt}, nil
		},
	}, clock.SystemClock{}, conference.MockClient{})
	handler := handlers.NewBookingsHandler(bookingService)

	request := httptest.NewRequest(http.MethodPost, "/bookings/booking-1/cancel", nil)
	request.SetPathValue("bookingId", "booking-1")
	request = request.WithContext(auth.WithClaims(request.Context(), auth.Claims{Role: "user", UserID: "22222222-2222-2222-2222-222222222222"}))
	recorder := httptest.NewRecorder()

	handler.Cancel(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var payload struct {
		Booking struct {
			Status string `json:"status"`
		} `json:"booking"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if payload.Booking.Status != "cancelled" {
		t.Fatalf("unexpected booking status: %s", payload.Booking.Status)
	}
}
