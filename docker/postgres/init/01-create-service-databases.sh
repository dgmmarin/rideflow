#!/bin/bash
# Create one database per RideFlow service.
#
# Each service owns its schema and runs its own embedded migrations against its
# own database, so identically-named migrations (e.g. every service ships a
# 0001_init.up.sql) never collide in a shared schema_migrations table.
#
# Runs only on first initialization of an empty data directory (the standard
# postgres/postgis entrypoint behavior). To re-run, recreate the volume:
#   docker compose -f docker/docker-compose.yml down -v && ... up
set -euo pipefail

# Services that open a Postgres connection (see depends_on + DATABASE_URL).
SERVICES=(auth user trip payment rating notification)

for svc in "${SERVICES[@]}"; do
  db="rideflow_${svc}"
  echo "init: creating database ${db}"
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
    -c "CREATE DATABASE ${db};"
  # PostGIS available platform-wide; enable per DB for geo-capable services.
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "${db}" \
    -c "CREATE EXTENSION IF NOT EXISTS postgis;"
done
