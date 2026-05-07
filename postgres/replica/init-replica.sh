#!/bin/bash
set -e

PGDATA=${PGDATA:-/var/lib/postgresql/data}
PRIMARY_HOST=postgres-primary
PRIMARY_PORT=5432
REPL_USER=replicator
REPL_PASS=replicatorpass

echo "==> PGDATA=$PGDATA"
echo "==> Waiting for primary at $PRIMARY_HOST:$PRIMARY_PORT..."

until PGPASSWORD="$POSTGRES_PASSWORD" psql -h "$PRIMARY_HOST" -p "$PRIMARY_PORT" -U "$POSTGRES_USER" -d postgres -c "SELECT 1" > /dev/null 2>&1; do
  echo "    primary not ready, retrying in 2s..."
  sleep 2
done

echo "==> Primary is ready."

if [ -s "$PGDATA/PG_VERSION" ]; then
  echo "==> Data directory already populated, skipping pg_basebackup."
else
  echo "==> Clearing data directory contents..."
  find "$PGDATA" -mindepth 1 -delete 2>/dev/null || true

  echo "==> Running pg_basebackup..."
  PGPASSWORD="$REPL_PASS" pg_basebackup \
    -h "$PRIMARY_HOST" \
    -p "$PRIMARY_PORT" \
    -U "$REPL_USER" \
    -D "$PGDATA" \
    -Fp -Xs -P -R

  echo "==> pg_basebackup done."

  cat >> "$PGDATA/postgresql.auto.conf" << CONF
primary_conninfo = 'host=${PRIMARY_HOST} port=${PRIMARY_PORT} user=${REPL_USER} password=${REPL_PASS} application_name=replica1'
CONF

  echo "==> standby.signal: $(ls $PGDATA/standby.signal 2>/dev/null && echo EXISTS || echo MISSING)"
fi

# Fix ownership so postgres user can read all files
echo "==> Fixing ownership of $PGDATA..."
chown -R postgres:postgres "$PGDATA"
chmod 700 "$PGDATA"

echo "==> Starting PostgreSQL replica..."
exec su-exec postgres postgres -D "$PGDATA"
