-- +goose Up
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT,
    role TEXT NOT NULL CHECK (role IN ('admin', 'user')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE rooms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    description TEXT,
    capacity INTEGER CHECK (capacity IS NULL OR capacity > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE schedules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id UUID NOT NULL UNIQUE REFERENCES rooms(id) ON DELETE CASCADE,
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    generated_until_date DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (start_time < end_time),
    CHECK (
        EXTRACT(MINUTE FROM start_time) IN (0, 30)
        AND EXTRACT(SECOND FROM start_time) = 0
    ),
    CHECK (
        EXTRACT(MINUTE FROM end_time) IN (0, 30)
        AND EXTRACT(SECOND FROM end_time) = 0
    ),
    CHECK (
        (
            EXTRACT(HOUR FROM end_time) * 60 + EXTRACT(MINUTE FROM end_time)
        ) - (
            EXTRACT(HOUR FROM start_time) * 60 + EXTRACT(MINUTE FROM start_time)
        ) >= 30
    ),
    CHECK (
        MOD(
            (
                EXTRACT(HOUR FROM end_time) * 60 + EXTRACT(MINUTE FROM end_time)
            ) - (
                EXTRACT(HOUR FROM start_time) * 60 + EXTRACT(MINUTE FROM start_time)
            ),
            30
        ) = 0
    )
);

CREATE TABLE schedule_days (
    schedule_id UUID NOT NULL REFERENCES schedules(id) ON DELETE CASCADE,
    day_of_week SMALLINT NOT NULL CHECK (day_of_week BETWEEN 1 AND 7),
    PRIMARY KEY (schedule_id, day_of_week)
);

CREATE TABLE slots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id UUID NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
    start_time TIMESTAMPTZ NOT NULL,
    end_time TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (start_time < end_time),
    CHECK (end_time = start_time + INTERVAL '30 minutes'),
    UNIQUE (room_id, start_time, end_time)
);

CREATE TABLE bookings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slot_id UUID NOT NULL REFERENCES slots(id) ON DELETE RESTRICT,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    status TEXT NOT NULL CHECK (status IN ('active', 'cancelled')),
    conference_link TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    cancelled_at TIMESTAMPTZ NULL,
    CHECK (
        (status = 'active' AND cancelled_at IS NULL)
        OR
        (status = 'cancelled' AND cancelled_at IS NOT NULL)
    )
);

-- +goose Down
DROP TABLE IF EXISTS bookings;
DROP TABLE IF EXISTS slots;
DROP TABLE IF EXISTS schedule_days;
DROP TABLE IF EXISTS schedules;
DROP TABLE IF EXISTS rooms;
DROP TABLE IF EXISTS users;
