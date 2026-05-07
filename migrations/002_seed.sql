INSERT INTO users (id, full_name)
SELECT gs, 'User ' || gs
FROM generate_series(1, 50000) AS gs
ON CONFLICT (id) DO NOTHING;

INSERT INTO balances (user_id, balance, updated_at)
SELECT id, (500000 + floor(random() * 2000000))::BIGINT, now()
FROM users
ON CONFLICT (user_id) DO NOTHING;

INSERT INTO transactions (id, user_id, amount, status, created_at, updated_at)
SELECT gen_random_uuid(),
       (1 + floor(random() * 50000))::BIGINT,
       (5000 + floor(random() * 200000))::BIGINT,
       'success',
       now() - (floor(random() * 30) || ' days')::interval,
       now()
FROM generate_series(1, 250000) AS gs;
