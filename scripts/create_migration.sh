#!/usr/bin/env bash
set -euo pipefail

GO_PROJECT_ROOT="$(dirname "$(realpath "$0")")/../"
MIGRATIONS_DIR="$GO_PROJECT_ROOT/internal/infra/postgres/migrations"

read -rp "Enter migration name (use lowercase and underscores): " NAME

if [[ -z "$NAME" ]]; then
  echo "Migration name cannot be empty"
  exit 1
fi

# Replace spaces with underscores
NAME="${NAME// /_}"

echo
go tool goose -dir "$MIGRATIONS_DIR" -s create "$NAME" sql

echo
echo "Created new migration: $NAME"