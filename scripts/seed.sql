INSERT INTO users (id, email, password_hash, role)
VALUES
    ('33333333-3333-3333-3333-333333333333', 'seed-admin@example.com', NULL, 'admin'),
    ('44444444-4444-4444-4444-444444444444', 'seed-user@example.com', NULL, 'user')
ON CONFLICT (id) DO NOTHING;

INSERT INTO rooms (id, name, description, capacity)
VALUES
    ('55555555-5555-5555-5555-555555555555', 'Seed Room A', 'Primary seeded room', 8),
    ('66666666-6666-6666-6666-666666666666', 'Seed Room B', 'Secondary seeded room', 12)
ON CONFLICT (id) DO NOTHING;

INSERT INTO schedules (id, room_id, start_time, end_time, generated_until_date)
VALUES
    ('77777777-7777-7777-7777-777777777777', '55555555-5555-5555-5555-555555555555', '09:00', '11:00', CURRENT_DATE + INTERVAL '14 days'),
    ('88888888-8888-8888-8888-888888888888', '66666666-6666-6666-6666-666666666666', '13:00', '15:00', CURRENT_DATE + INTERVAL '14 days')
ON CONFLICT (room_id) DO NOTHING;

INSERT INTO schedule_days (schedule_id, day_of_week)
VALUES
    ('77777777-7777-7777-7777-777777777777', 1),
    ('77777777-7777-7777-7777-777777777777', 2),
    ('77777777-7777-7777-7777-777777777777', 3),
    ('77777777-7777-7777-7777-777777777777', 4),
    ('77777777-7777-7777-7777-777777777777', 5),
    ('88888888-8888-8888-8888-888888888888', 1),
    ('88888888-8888-8888-8888-888888888888', 3),
    ('88888888-8888-8888-8888-888888888888', 5)
ON CONFLICT DO NOTHING;

INSERT INTO slots (id, room_id, start_time, end_time)
VALUES
    ('99999999-9999-9999-9999-999999999999', '55555555-5555-5555-5555-555555555555', date_trunc('day', now()) + INTERVAL '1 day 09:00', date_trunc('day', now()) + INTERVAL '1 day 09:30'),
    ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', '55555555-5555-5555-5555-555555555555', date_trunc('day', now()) + INTERVAL '1 day 09:30', date_trunc('day', now()) + INTERVAL '1 day 10:00'),
    ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb', '66666666-6666-6666-6666-666666666666', date_trunc('day', now()) + INTERVAL '1 day 13:00', date_trunc('day', now()) + INTERVAL '1 day 13:30')
ON CONFLICT (room_id, start_time, end_time) DO NOTHING;