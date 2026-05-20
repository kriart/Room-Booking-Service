package postgres

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
)

type resultWithError struct{}

func (resultWithError) LastInsertId() (int64, error) { return 0, nil }
func (resultWithError) RowsAffected() (int64, error) { return 0, errors.New("rows affected failed") }

type scannerStub struct {
	scanFn func(dest ...any) error
}

func (s scannerStub) Scan(dest ...any) error {
	return s.scanFn(dest...)
}

func TestListScheduledRoomIDs(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT room_id")).WillReturnRows(
		sqlmock.NewRows([]string{"room_id"}).AddRow("room-1").AddRow("room-2"),
	)

	roomIDs, err := store.ListScheduledRoomIDs(context.Background())
	if err != nil {
		t.Fatalf("ListScheduledRoomIDs() error = %v", err)
	}
	if len(roomIDs) != 2 {
		t.Fatalf("unexpected room count: %d", len(roomIDs))
	}
}

func TestGetScheduleByRoomID(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	generatedUntil := time.Date(2026, 4, 18, 0, 0, 0, 0, time.UTC)

	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, room_id, to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI'), created_at, generated_until_date")).
		WithArgs("room-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "room_id", "start_time", "end_time", "created_at", "generated_until_date"}).
			AddRow("schedule-1", "room-1", "09:00", "18:00", createdAt, generatedUntil))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT day_of_week")).
		WithArgs("schedule-1").
		WillReturnRows(sqlmock.NewRows([]string{"day_of_week"}).AddRow(1).AddRow(3))

	schedule, err := store.GetScheduleByRoomID(context.Background(), "room-1")
	if err != nil {
		t.Fatalf("GetScheduleByRoomID() error = %v", err)
	}
	if schedule == nil || len(schedule.DaysOfWeek) != 2 {
		t.Fatalf("unexpected schedule: %#v", schedule)
	}
}

func TestCreateScheduleWithSlotsDuplicateSchedule(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	generatedUntil := time.Date(2026, 4, 18, 0, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO schedules")).
		WithArgs("room-1", "09:00", "10:00", "2026-04-18").
		WillReturnError(&pgconn.PgError{ConstraintName: "schedules_room_id_key"})
	mock.ExpectRollback()

	_, err := store.CreateScheduleWithSlots(context.Background(), CreateScheduleParams{
		RoomID:             "room-1",
		DaysOfWeek:         []int{1},
		StartTime:          "09:00",
		EndTime:            "10:00",
		GeneratedUntilDate: generatedUntil,
	}, time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestEnsureSlotsGeneratedUpToDate(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	future := normalizeDate(time.Now().UTC()).AddDate(0, 0, 20)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, generated_until_date")).
		WithArgs("room-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "generated_until_date"}).AddRow("schedule-1", future))
	mock.ExpectCommit()

	if err := store.EnsureSlotsGenerated(context.Background(), "room-1", future, 14); err != nil {
		t.Fatalf("EnsureSlotsGenerated() error = %v", err)
	}
}

func TestEnsureSlotsGeneratedWithoutSchedule(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, generated_until_date")).
		WithArgs("room-1").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()

	if err := store.EnsureSlotsGenerated(context.Background(), "room-1", time.Now().UTC(), 14); err != nil {
		t.Fatalf("EnsureSlotsGenerated() error = %v", err)
	}
}

func TestEnsureSlotsGeneratedFromTodayWhenGeneratedUntilNull(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	requestedDate := normalizeDate(time.Now().UTC()).AddDate(0, 0, 2)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, generated_until_date")).
		WithArgs("room-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "generated_until_date"}).AddRow("schedule-1", nil))
	mock.ExpectExec(regexp.QuoteMeta("WITH schedule_data AS")).
		WithArgs("schedule-1", normalizeDate(time.Now().UTC()).Format("2006-01-02"), requestedDate.Format("2006-01-02")).
		WillReturnResult(sqlmock.NewResult(0, 4))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE schedules")).
		WithArgs("schedule-1", requestedDate.Format("2006-01-02")).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := store.EnsureSlotsGenerated(context.Background(), "room-1", requestedDate, 1); err != nil {
		t.Fatalf("EnsureSlotsGenerated() error = %v", err)
	}
}

func TestListAvailableSlots(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	date := time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC)
	start := date.Add(9 * time.Hour)
	end := start.Add(30 * time.Minute)
	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)

	mock.ExpectQuery(regexp.QuoteMeta("SELECT s.id, s.room_id, s.start_time, s.end_time, s.created_at")).
		WithArgs("room-1", date, date.AddDate(0, 0, 1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "room_id", "start_time", "end_time", "created_at"}).
			AddRow("slot-1", "room-1", start, end, createdAt))

	slots, err := store.ListAvailableSlots(context.Background(), "room-1", date)
	if err != nil {
		t.Fatalf("ListAvailableSlots() error = %v", err)
	}
	if len(slots) != 1 || slots[0].ID != "slot-1" {
		t.Fatalf("unexpected slots: %#v", slots)
	}
}

func TestGetBookingByID(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, slot_id, user_id, status, conference_link, created_at, cancelled_at")).
		WithArgs("booking-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "slot_id", "user_id", "status", "conference_link", "created_at", "cancelled_at"}).
			AddRow("booking-1", "slot-1", "user-1", "active", nil, createdAt, nil))

	booking, err := store.GetBookingByID(context.Background(), "booking-1")
	if err != nil {
		t.Fatalf("GetBookingByID() error = %v", err)
	}
	if booking == nil || booking.ID != "booking-1" {
		t.Fatalf("unexpected booking: %#v", booking)
	}
}

func TestCreateBookingSuccess(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO bookings")).
		WithArgs("slot-1", "user-1", nil).
		WillReturnRows(sqlmock.NewRows([]string{"id", "slot_id", "user_id", "status", "conference_link", "created_at", "cancelled_at"}).
			AddRow("booking-1", "slot-1", "user-1", "active", nil, createdAt, nil))

	booking, err := store.CreateBooking(context.Background(), CreateBookingParams{SlotID: "slot-1", UserID: "user-1"})
	if err != nil {
		t.Fatalf("CreateBooking() error = %v", err)
	}
	if booking.ID != "booking-1" {
		t.Fatalf("unexpected booking: %#v", booking)
	}
}

func TestCancelBookingNoRows(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	mock.ExpectExec(regexp.QuoteMeta("UPDATE bookings")).
		WithArgs("booking-1").
		WillReturnResult(sqlmock.NewResult(0, 0))

	booking, err := store.CancelBooking(context.Background(), "booking-1")
	if err != nil {
		t.Fatalf("CancelBooking() error = %v", err)
	}
	if booking != nil {
		t.Fatalf("expected nil booking, got %#v", booking)
	}
}

func TestCancelBookingExecError(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	mock.ExpectExec(regexp.QuoteMeta("UPDATE bookings")).
		WithArgs("booking-1").
		WillReturnError(errors.New("update failed"))

	if _, err := store.CancelBooking(context.Background(), "booking-1"); err == nil {
		t.Fatal("expected error")
	}
}

func TestCancelBookingRowsAffectedError(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	mock.ExpectExec(regexp.QuoteMeta("UPDATE bookings")).
		WithArgs("booking-1").
		WillReturnResult(resultWithError{})

	if _, err := store.CancelBooking(context.Background(), "booking-1"); err == nil {
		t.Fatal("expected error")
	}
}

func TestGetScheduleByRoomIDNotFound(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, room_id, to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI'), created_at, generated_until_date")).
		WithArgs("room-1").
		WillReturnError(sql.ErrNoRows)

	schedule, err := store.GetScheduleByRoomID(context.Background(), "room-1")
	if err != nil {
		t.Fatalf("GetScheduleByRoomID() error = %v", err)
	}
	if schedule != nil {
		t.Fatalf("expected nil schedule, got %#v", schedule)
	}
}

func TestListUserBookings(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	now := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	createdAt := now

	mock.ExpectQuery(regexp.QuoteMeta("SELECT b.id, b.slot_id, b.user_id, b.status, b.conference_link, b.created_at, b.cancelled_at")).
		WithArgs("user-1", now).
		WillReturnRows(sqlmock.NewRows([]string{"id", "slot_id", "user_id", "status", "conference_link", "created_at", "cancelled_at"}).
			AddRow("booking-1", "slot-1", "user-1", "active", nil, createdAt, nil))

	bookings, err := store.ListUserBookings(context.Background(), "user-1", now)
	if err != nil {
		t.Fatalf("ListUserBookings() error = %v", err)
	}
	if len(bookings) != 1 || bookings[0].ID != "booking-1" {
		t.Fatalf("unexpected bookings: %#v", bookings)
	}
}

func TestGetUserByEmailWithoutPasswordHash(t *testing.T) {
	t.Parallel()

	store, mock, cleanup := newMockStore(t)
	defer cleanup()

	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, email, password_hash, role, created_at")).
		WithArgs("user@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"id", "email", "password_hash", "role", "created_at"}).
			AddRow("user-1", "user@example.com", nil, "user", createdAt))

	user, hash, err := store.GetUserByEmail(context.Background(), "user@example.com")
	if err != nil {
		t.Fatalf("GetUserByEmail() error = %v", err)
	}
	if user == nil || hash != "" {
		t.Fatalf("unexpected user/hash result: %#v %q", user, hash)
	}
}

func TestScanUser(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, 4, 5, 10, 0, 0, 0, time.UTC)
	user, err := scanUser(scannerStub{
		scanFn: func(dest ...any) error {
			*(dest[0].(*string)) = "user-1"
			*(dest[1].(*string)) = "user@example.com"
			*(dest[2].(*string)) = "user"
			*(dest[3].(*time.Time)) = createdAt
			return nil
		},
	})
	if err != nil {
		t.Fatalf("scanUser() error = %v", err)
	}
	if user.ID != "user-1" || user.Email != "user@example.com" || user.Role != "user" {
		t.Fatalf("unexpected user: %#v", user)
	}
}
