#!/usr/bin/env bash
set -euo pipefail

PROJECT_ROOT="$(dirname "$(realpath "$0")")/../"

start_temp_db() {
  echo "Starting a temp DB..."
  docker run -d --rm --name temp_db -p 5432:5432 -e POSTGRES_PASSWORD=password \
  postgres:18.1 > /dev/null 2>&1

  echo "Waiting for the DB to become ready..."
  until docker exec temp_db pg_isready -U postgres > /dev/null 2>&1; do
    sleep 0.5
  done
}

cleanup() {
  echo "Cleaning up..."
  docker stop temp_db > /dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

start_temp_db

echo "Applying the migrations..."
go tool goose -dir "$PROJECT_ROOT/internal/infra/postgres/migrations" \
postgres 'postgres://postgres:password@localhost:5432/postgres?sslmode=disable' up

echo "Generating a new schema.md..."
export PGPASSWORD=password
npx pg-mermaid \
--host localhost \
--port 5432 \
--dbname postgres \
--username postgres \
--output-path "$PROJECT_ROOT/internal/infra/postgres/schema.md"
