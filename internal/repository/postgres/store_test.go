package postgres

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"

	"room-booking-service/internal/domain"
)

func newMockStore(t *testing.T) (*Store, sqlmock.Sqlmock, func()) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New(): %v", err)
	}

	return NewStore(db), mock, func() {
		_ = db.Close()
	}
}

func TestCreateRoom(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO rooms")).
		WithArgs("Room A", nil, nil).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "description", "capacity", "created_at"}).
			AddRow("room-1", "Room A", nil, nil, createdAt))

	room, err := store.CreateRoom(context.Background(), CreateRoomParams{Name: "Room A"})
	if err != nil {
		t.Fatalf("CreateRoom() error = %v", err)
	}
	if room.ID != "room-1" {
		t.Fatalf("unexpected room id: %s", room.ID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("ExpectationsWereMet() = %v", err)
	}
}

func TestCreateScheduleWithSlots(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	generatedUntil := time.Date(2026, 4, 18, 0, 0, 0, 0, time.UTC)
	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO schedules")).
		WithArgs("room-1", "09:00", "10:00", "2026-04-18").
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow("schedule-1", createdAt))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schedule_days")).WithArgs("schedule-1", 1).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schedule_days")).WithArgs("schedule-1", 3).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("WITH schedule_data AS")).
		WithArgs("schedule-1", "2026-04-05", "2026-04-18").
		WillReturnResult(sqlmock.NewResult(0, 10))
	mock.ExpectCommit()

	schedule, err := store.CreateScheduleWithSlots(context.Background(), CreateScheduleParams{
		RoomID:             "room-1",
		DaysOfWeek:         []int{1, 3},
		StartTime:          "09:00",
		EndTime:            "10:00",
		GeneratedUntilDate: generatedUntil,
	}, time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("CreateScheduleWithSlots() error = %v", err)
	}
	if schedule.ID != "schedule-1" {
		t.Fatalf("unexpected schedule id: %s", schedule.ID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("ExpectationsWereMet() = %v", err)
	}
}

func TestEnsureSlotsGenerated(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	today := normalizeDate(time.Now().UTC())
	requestedDate := today.AddDate(0, 0, 15)
	currentGeneratedUntil := today.AddDate(0, 0, 1)
	expectedStart := currentGeneratedUntil.AddDate(0, 0, 1).Format("2006-01-02")
	expectedEnd := requestedDate.Format("2006-01-02")

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, generated_until_date")).
		WithArgs("room-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "generated_until_date"}).AddRow("schedule-1", currentGeneratedUntil))
	mock.ExpectExec(regexp.QuoteMeta("WITH schedule_data AS")).
		WithArgs("schedule-1", expectedStart, expectedEnd).
		WillReturnResult(sqlmock.NewResult(0, 8))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE schedules")).
		WithArgs("schedule-1", expectedEnd).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := store.EnsureSlotsGenerated(context.Background(), "room-1", requestedDate, 14)
	if err != nil {
		t.Fatalf("EnsureSlotsGenerated() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("ExpectationsWereMet() = %v", err)
	}
}

func TestCreateBookingConflict(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO bookings")).
		WithArgs("slot-1", "user-1", nil).
		WillReturnError(&pgconn.PgError{ConstraintName: "ux_bookings_one_active_per_slot"})

	_, err := store.CreateBooking(context.Background(), CreateBookingParams{SlotID: "slot-1", UserID: "user-1"})
	var apiErr *domain.APIError
	if err == nil || !errors.As(err, &apiErr) || apiErr.Code != domain.ErrSlotAlreadyBooked.Code {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("ExpectationsWereMet() = %v", err)
	}
}

func TestGetUserByEmail(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, email, password_hash, role, created_at")).
		WithArgs("user@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"id", "email", "password_hash", "role", "created_at"}).
			AddRow("user-1", "user@example.com", "$hash", "user", createdAt))

	user, hash, err := store.GetUserByEmail(context.Background(), "user@example.com")
	if err != nil {
		t.Fatalf("GetUserByEmail() error = %v", err)
	}
	if user == nil || hash != "$hash" {
		t.Fatalf("unexpected user/hash result: %#v %q", user, hash)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("ExpectationsWereMet() = %v", err)
	}
}

func TestListRooms(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, name, description, capacity, created_at")).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "description", "capacity", "created_at"}).
			AddRow("room-1", "Room A", "desc", 8, createdAt).
			AddRow("room-2", "Room B", nil, nil, createdAt))

	rooms, err := store.ListRooms(context.Background())
	if err != nil {
		t.Fatalf("ListRooms() error = %v", err)
	}
	if len(rooms) != 2 {
		t.Fatalf("unexpected rooms count: %d", len(rooms))
	}
}

func TestRoomExists(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT EXISTS (SELECT 1 FROM rooms WHERE id = $1)")).
		WithArgs("room-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	exists, err := store.RoomExists(context.Background(), "room-1")
	if err != nil {
		t.Fatalf("RoomExists() error = %v", err)
	}
	if !exists {
		t.Fatal("expected room to exist")
	}
}

func TestCreateUser(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO users")).
		WithArgs("user@example.com", "hash", "user").
		WillReturnRows(sqlmock.NewRows([]string{"id", "email", "role", "created_at"}).
			AddRow("user-1", "user@example.com", "user", createdAt))

	user, err := store.CreateUser(context.Background(), CreateUserParams{
		Email:        "user@example.com",
		PasswordHash: "hash",
		Role:         "user",
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if user.ID != "user-1" {
		t.Fatalf("unexpected user id: %s", user.ID)
	}
}

func TestGetSlotByID(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	start := time.Date(2026, 4, 6, 9, 0, 0, 0, time.UTC)
	end := start.Add(30 * time.Minute)
	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, room_id, start_time, end_time, created_at")).
		WithArgs("slot-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "room_id", "start_time", "end_time", "created_at"}).
			AddRow("slot-1", "room-1", start, end, createdAt))

	slot, err := store.GetSlotByID(context.Background(), "slot-1")
	if err != nil {
		t.Fatalf("GetSlotByID() error = %v", err)
	}
	if slot == nil || slot.ID != "slot-1" {
		t.Fatalf("unexpected slot: %#v", slot)
	}
}

func TestCancelBooking(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	cancelledAt := time.Date(2026, 4, 5, 11, 0, 0, 0, time.UTC)
	mock.ExpectExec(regexp.QuoteMeta("UPDATE bookings")).
		WithArgs("booking-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, slot_id, user_id, status, conference_link, created_at, cancelled_at")).
		WithArgs("booking-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "slot_id", "user_id", "status", "conference_link", "created_at", "cancelled_at"}).
			AddRow("booking-1", "slot-1", "user-1", "cancelled", nil, createdAt, cancelledAt))

	booking, err := store.CancelBooking(context.Background(), "booking-1")
	if err != nil {
		t.Fatalf("CancelBooking() error = %v", err)
	}
	if booking == nil || booking.Status != "cancelled" {
		t.Fatalf("unexpected booking: %#v", booking)
	}
}

func TestListBookings(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM bookings")).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, slot_id, user_id, status, conference_link, created_at, cancelled_at")).
		WithArgs(20, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "slot_id", "user_id", "status", "conference_link", "created_at", "cancelled_at"}).
			AddRow("booking-1", "slot-1", "user-1", "active", nil, createdAt, nil))

	bookings, total, err := store.ListBookings(context.Background(), 1, 20)
	if err != nil {
		t.Fatalf("ListBookings() error = %v", err)
	}
	if total != 1 || len(bookings) != 1 {
		t.Fatalf("unexpected result: total=%d len=%d", total, len(bookings))
	}
}
