package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"room-booking-service/internal/domain"
)

type Store struct {
	db *sql.DB
}

type CreateRoomParams struct {
	Name        string
	Description *string
	Capacity    *int
}

type CreateScheduleParams struct {
	RoomID             string
	DaysOfWeek         []int
	StartTime          string
	EndTime            string
	GeneratedUntilDate time.Time
}

type CreateBookingParams struct {
	SlotID         string
	UserID         string
	ConferenceLink *string
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) CreateRoom(ctx context.Context, params CreateRoomParams) (domain.Room, error) {
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO rooms (name, description, capacity)
		VALUES ($1, $2, $3)
		RETURNING id, name, description, capacity, created_at
	`, params.Name, params.Description, params.Capacity)

	room, err := scanRoom(row)
	if err != nil {
		return domain.Room{}, fmt.Errorf("create room: %w", err)
	}

	return room, nil
}

func (s *Store) ListRooms(ctx context.Context) ([]domain.Room, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, description, capacity, created_at
		FROM rooms
		ORDER BY created_at, id
	`)
	if err != nil {
		return nil, fmt.Errorf("list rooms: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var rooms []domain.Room
	for rows.Next() {
		room, err := scanRoom(rows)
		if err != nil {
			return nil, fmt.Errorf("scan room: %w", err)
		}
		rooms = append(rooms, room)
	}

	return rooms, rows.Err()
}

func (s *Store) ListScheduledRoomIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT room_id
		FROM schedules
		ORDER BY room_id
	`)
	if err != nil {
		return nil, fmt.Errorf("list scheduled room ids: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var roomIDs []string
	for rows.Next() {
		var roomID string
		if err := rows.Scan(&roomID); err != nil {
			return nil, fmt.Errorf("scan scheduled room id: %w", err)
		}
		roomIDs = append(roomIDs, roomID)
	}

	return roomIDs, rows.Err()
}

func (s *Store) RoomExists(ctx context.Context, roomID string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM rooms WHERE id = $1)`, roomID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("room exists: %w", err)
	}
	return exists, nil
}

func (s *Store) CreateScheduleWithSlots(ctx context.Context, params CreateScheduleParams, generateFromDate time.Time) (domain.Schedule, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Schedule{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var scheduleID string
	var createdAt time.Time
	err = tx.QueryRowContext(ctx, `
		INSERT INTO schedules (room_id, start_time, end_time, generated_until_date)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at
	`, params.RoomID, params.StartTime, params.EndTime, params.GeneratedUntilDate.Format("2006-01-02")).Scan(&scheduleID, &createdAt)
	if err != nil {
		if isConstraint(err, "schedules_room_id_key") {
			return domain.Schedule{}, domain.ErrScheduleExists
		}
		return domain.Schedule{}, fmt.Errorf("insert schedule: %w", err)
	}

	for _, day := range params.DaysOfWeek {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO schedule_days (schedule_id, day_of_week)
			VALUES ($1, $2)
		`, scheduleID, day); err != nil {
			return domain.Schedule{}, fmt.Errorf("insert schedule day: %w", err)
		}
	}

	if err := generateSlotsTx(ctx, tx, scheduleID, generateFromDate, params.GeneratedUntilDate); err != nil {
		return domain.Schedule{}, fmt.Errorf("generate slots: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return domain.Schedule{}, fmt.Errorf("commit tx: %w", err)
	}

	return domain.Schedule{
		ID:                 scheduleID,
		RoomID:             params.RoomID,
		DaysOfWeek:         append([]int(nil), params.DaysOfWeek...),
		StartTime:          params.StartTime,
		EndTime:            params.EndTime,
		CreatedAt:          &createdAt,
		GeneratedUntilDate: ptrTime(params.GeneratedUntilDate),
	}, nil
}

func (s *Store) GetScheduleByRoomID(ctx context.Context, roomID string) (*domain.Schedule, error) {
	var schedule domain.Schedule
	var createdAt time.Time
	var generatedUntil sql.NullTime
	err := s.db.QueryRowContext(ctx, `
		SELECT id, room_id, to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI'), created_at, generated_until_date
		FROM schedules
		WHERE room_id = $1
	`, roomID).Scan(&schedule.ID, &schedule.RoomID, &schedule.StartTime, &schedule.EndTime, &createdAt, &generatedUntil)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get schedule: %w", err)
	}

	daysRows, err := s.db.QueryContext(ctx, `
		SELECT day_of_week
		FROM schedule_days
		WHERE schedule_id = $1
		ORDER BY day_of_week
	`, schedule.ID)
	if err != nil {
		return nil, fmt.Errorf("get schedule days: %w", err)
	}
	defer func() {
		_ = daysRows.Close()
	}()

	for daysRows.Next() {
		var day int
		if err := daysRows.Scan(&day); err != nil {
			return nil, fmt.Errorf("scan schedule day: %w", err)
		}
		schedule.DaysOfWeek = append(schedule.DaysOfWeek, day)
	}
	if err := daysRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate schedule days: %w", err)
	}

	schedule.CreatedAt = &createdAt
	if generatedUntil.Valid {
		generatedAt := generatedUntil.Time.UTC()
		schedule.GeneratedUntilDate = &generatedAt
	}

	return &schedule, nil
}

func (s *Store) EnsureSlotsGenerated(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var scheduleID string
	var generatedUntil sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT id, generated_until_date
		FROM schedules
		WHERE room_id = $1
		FOR UPDATE
	`, roomID).Scan(&scheduleID, &generatedUntil)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("lock schedule: %w", err)
	}

	today := normalizeDate(time.Now().UTC())
	ensureUntil := normalizeDate(today.AddDate(0, 0, horizonDays-1))
	if requestedDate.After(ensureUntil) {
		ensureUntil = requestedDate
	}

	if generatedUntil.Valid {
		current := normalizeDate(generatedUntil.Time.UTC())
		if !current.Before(ensureUntil) {
			return tx.Commit()
		}
		startFrom := current.AddDate(0, 0, 1)
		if err := generateSlotsTx(ctx, tx, scheduleID, startFrom, ensureUntil); err != nil {
			return fmt.Errorf("generate slots in tx: %w", err)
		}
	} else {
		if err := generateSlotsTx(ctx, tx, scheduleID, today, ensureUntil); err != nil {
			return fmt.Errorf("generate slots in tx: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE schedules
		SET generated_until_date = $2
		WHERE id = $1
	`, scheduleID, ensureUntil.Format("2006-01-02")); err != nil {
		return fmt.Errorf("update generated_until_date: %w", err)
	}

	return tx.Commit()
}

func (s *Store) ListAvailableSlots(ctx context.Context, roomID string, date time.Time) ([]domain.Slot, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id, s.room_id, s.start_time, s.end_time, s.created_at
		FROM slots s
		LEFT JOIN bookings b
			ON b.slot_id = s.id
			AND b.status = 'active'
		WHERE s.room_id = $1
		  AND s.start_time >= $2
		  AND s.start_time < $3
		  AND b.id IS NULL
		ORDER BY s.start_time
	`, roomID, date, date.AddDate(0, 0, 1))
	if err != nil {
		return nil, fmt.Errorf("list available slots: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var slots []domain.Slot
	for rows.Next() {
		slot, err := scanSlot(rows)
		if err != nil {
			return nil, fmt.Errorf("scan slot: %w", err)
		}
		slots = append(slots, slot)
	}

	return slots, rows.Err()
}

func (s *Store) GetSlotByID(ctx context.Context, slotID string) (*domain.Slot, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, room_id, start_time, end_time, created_at
		FROM slots
		WHERE id = $1
	`, slotID)

	slot, err := scanSlot(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get slot: %w", err)
	}

	return &slot, nil
}

func (s *Store) CreateBooking(ctx context.Context, params CreateBookingParams) (domain.Booking, error) {
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO bookings (slot_id, user_id, status, conference_link)
		VALUES ($1, $2, 'active', $3)
		RETURNING id, slot_id, user_id, status, conference_link, created_at, cancelled_at
	`, params.SlotID, params.UserID, params.ConferenceLink)

	booking, err := scanBooking(row)
	if err != nil {
		if isConstraint(err, "ux_bookings_one_active_per_slot") {
			return domain.Booking{}, domain.ErrSlotAlreadyBooked
		}
		return domain.Booking{}, fmt.Errorf("create booking: %w", err)
	}

	return booking, nil
}

func (s *Store) GetBookingByID(ctx context.Context, bookingID string) (*domain.Booking, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, slot_id, user_id, status, conference_link, created_at, cancelled_at
		FROM bookings
		WHERE id = $1
	`, bookingID)

	booking, err := scanBooking(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get booking: %w", err)
	}

	return &booking, nil
}

func (s *Store) CancelBooking(ctx context.Context, bookingID string) (*domain.Booking, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE bookings
		SET status = 'cancelled',
		    cancelled_at = now()
		WHERE id = $1
		  AND status = 'active'
	`, bookingID)
	if err != nil {
		return nil, fmt.Errorf("cancel booking: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("cancel booking rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return nil, nil
	}

	booking, err := s.GetBookingByID(ctx, bookingID)
	if err != nil {
		return nil, fmt.Errorf("get cancelled booking: %w", err)
	}
	return booking, nil
}

func (s *Store) ListUserBookings(ctx context.Context, userID string, now time.Time) ([]domain.Booking, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, b.slot_id, b.user_id, b.status, b.conference_link, b.created_at, b.cancelled_at
		FROM bookings b
		JOIN slots s ON s.id = b.slot_id
		WHERE b.user_id = $1
		  AND s.start_time >= $2
		ORDER BY s.start_time
	`, userID, now)
	if err != nil {
		return nil, fmt.Errorf("list user bookings: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()
	var bookings []domain.Booking
	for rows.Next() {
		booking, err := scanBooking(rows)
		if err != nil {
			return nil, fmt.Errorf("scan user booking: %w", err)
		}
		bookings = append(bookings, booking)
	}

	return bookings, rows.Err()
}

func (s *Store) ListBookings(ctx context.Context, page, pageSize int) ([]domain.Booking, int, error) {
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM bookings`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count bookings: %w", err)
	}

	offset := (page - 1) * pageSize
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, slot_id, user_id, status, conference_link, created_at, cancelled_at
		FROM bookings
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`, pageSize, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list bookings: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var bookings []domain.Booking
	for rows.Next() {
		booking, err := scanBooking(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan booking: %w", err)
		}
		bookings = append(bookings, booking)
	}

	return bookings, total, rows.Err()
}

func generateSlotsTx(ctx context.Context, tx *sql.Tx, scheduleID string, fromDate, toDate time.Time) error {
	fromDate = normalizeDate(fromDate)
	toDate = normalizeDate(toDate)

	_, err := tx.ExecContext(ctx, `
		WITH schedule_data AS (
			SELECT
				s.id AS schedule_id,
				s.room_id,
				s.start_time,
				s.end_time
			FROM schedules s
			WHERE s.id = $1
		),
		target_days AS (
			SELECT gs::date AS day
			FROM generate_series($2::date, $3::date, interval '1 day') gs
		),
		matched_days AS (
			SELECT
				td.day,
				sd.room_id,
				sd.start_time,
				sd.end_time
			FROM target_days td
			JOIN schedule_data sd ON TRUE
			JOIN schedule_days d
				ON d.schedule_id = sd.schedule_id
			   AND d.day_of_week = EXTRACT(ISODOW FROM td.day)::smallint
		),
		slot_starts AS (
			SELECT
				md.room_id,
				generate_series(
					md.day::timestamp + md.start_time,
					md.day::timestamp + md.end_time - interval '30 minutes',
					interval '30 minutes'
				) AT TIME ZONE 'UTC' AS start_time
			FROM matched_days md
		)
		INSERT INTO slots (room_id, start_time, end_time)
		SELECT
			room_id,
			start_time,
			start_time + interval '30 minutes'
		FROM slot_starts
		ON CONFLICT (room_id, start_time, end_time) DO NOTHING
	`, scheduleID, fromDate.Format("2006-01-02"), toDate.Format("2006-01-02"))
	if err != nil {
		return fmt.Errorf("insert generated slots: %w", err)
	}

	return nil
}

func scanRoom(scanner interface{ Scan(...any) error }) (domain.Room, error) {
	var room domain.Room
	var description sql.NullString
	var capacity sql.NullInt32
	var createdAt time.Time
	err := scanner.Scan(&room.ID, &room.Name, &description, &capacity, &createdAt)
	if err != nil {
		return domain.Room{}, err
	}
	room.Description = nullStringPtr(description)
	room.Capacity = nullIntPtr(capacity)
	room.CreatedAt = &createdAt
	return room, nil
}

func scanSlot(scanner interface{ Scan(...any) error }) (domain.Slot, error) {
	var slot domain.Slot
	err := scanner.Scan(&slot.ID, &slot.RoomID, &slot.Start, &slot.End, &slot.CreatedAt)
	if err != nil {
		return domain.Slot{}, err
	}
	return slot, nil
}

func scanBooking(scanner interface{ Scan(...any) error }) (domain.Booking, error) {
	var booking domain.Booking
	var conferenceLink sql.NullString
	var createdAt time.Time
	var cancelledAt sql.NullTime
	err := scanner.Scan(&booking.ID, &booking.SlotID, &booking.UserID, &booking.Status, &conferenceLink, &createdAt, &cancelledAt)
	if err != nil {
		return domain.Booking{}, err
	}
	booking.ConferenceLink = nullStringPtr(conferenceLink)
	booking.CreatedAt = &createdAt
	if cancelledAt.Valid {
		cancelled := cancelledAt.Time.UTC()
		booking.CancelledAt = &cancelled
	}
	return booking, nil
}

func isConstraint(err error, constraintName string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.ConstraintName == constraintName || strings.Contains(pgErr.Message, constraintName)
}

func nullStringPtr(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func nullIntPtr(value sql.NullInt32) *int {
	if !value.Valid {
		return nil
	}
	result := int(value.Int32)
	return &result
}

func ptrTime(value time.Time) *time.Time {
	result := value.UTC()
	return &result
}

func normalizeDate(value time.Time) time.Time {
	utc := value.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
}

type CreateUserParams struct {
	Email        string
	PasswordHash string
	Role         string
}

func (s *Store) CreateUser(ctx context.Context, params CreateUserParams) (domain.User, error) {
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO users (email, password_hash, role)
		VALUES ($1, $2, $3)
		RETURNING id, email, role, created_at
	`, params.Email, params.PasswordHash, params.Role)

	user, err := scanUser(row)
	if err != nil {
		if isConstraint(err, "users_email_key") {
			return domain.User{}, domain.NewAPIError(400, "INVALID_REQUEST", "email already exists")
		}
		return domain.User{}, fmt.Errorf("create user: %w", err)
	}

	return user, nil
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*domain.User, string, error) {
	var user domain.User
	var passwordHash sql.NullString
	var createdAt time.Time
	err := s.db.QueryRowContext(ctx, `
		SELECT id, email, password_hash, role, created_at
		FROM users
		WHERE email = $1
	`, email).Scan(&user.ID, &user.Email, &passwordHash, &user.Role, &createdAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", nil
		}
		return nil, "", fmt.Errorf("get user by email: %w", err)
	}

	user.CreatedAt = &createdAt
	if !passwordHash.Valid {
		return &user, "", nil
	}
	return &user, passwordHash.String, nil
}

func scanUser(scanner interface{ Scan(...any) error }) (domain.User, error) {
	var user domain.User
	var createdAt time.Time
	err := scanner.Scan(&user.ID, &user.Email, &user.Role, &createdAt)
	if err != nil {
		return domain.User{}, err
	}
	user.CreatedAt = &createdAt
	return user, nil
}
