#!/usr/bin/env bash
set -e
set -u
set -o pipefail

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

DATABASE_URI='postgres://postgres:password@localhost:5432/postgres?sslmode=disable'

echo "Applying the migrations..."
go tool goose -dir "$(dirname "$(realpath "$0")")/..//internal/infra/postgres/migrations" \
postgres $DATABASE_URI up

echo "Linting..."
DATABASE_URI=$DATABASE_URI go tool sqlc vet -f ./internal/repository/query/sqlc.lint.yaml
