-- +goose Up
CREATE INDEX idx_slots_room_start_time
    ON slots (room_id, start_time);

CREATE INDEX idx_slots_start_time
    ON slots (start_time);

CREATE UNIQUE INDEX ux_bookings_one_active_per_slot
    ON bookings (slot_id)
    WHERE status = 'active';

CREATE INDEX idx_bookings_user_status_created_at
    ON bookings (user_id, status, created_at DESC);

CREATE INDEX idx_bookings_created_at
    ON bookings (created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_bookings_created_at;
DROP INDEX IF EXISTS idx_bookings_user_status_created_at;
DROP INDEX IF EXISTS ux_bookings_one_active_per_slot;
DROP INDEX IF EXISTS idx_slots_start_time;
DROP INDEX IF EXISTS idx_slots_room_start_time;
