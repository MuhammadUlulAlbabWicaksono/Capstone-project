-- Optional: run manually if you want ~1M additional transactions
-- docker compose exec postgres psql -U bank -d bankdb -f /docker-entrypoint-initdb.d/003_seed_large_optional.sql

INSERT INTO transactions (id, user_id, amount, status, created_at, updated_at)
SELECT gen_random_uuid(),
       (1 + floor(random() * 50000))::BIGINT,
       (5000 + floor(random() * 200000))::BIGINT,
       'success',
       now() - (floor(random() * 90) || ' days')::interval,
       now()
FROM generate_series(1, 1000000) AS gs;
