#!/usr/bin/env bash
set -Eeuo pipefail

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info()    { echo -e "${BLUE}[INFO]${NC} $*"; }
log_warn()    { echo -e "${YELLOW}[WARN]${NC} $*"; }
log_error()   { echo -e "${RED}[ERROR]${NC} $*"; }
log_success() { echo -e "${GREEN}[OK]${NC} $*"; }

cleanup() {
  [[ "${_cleanup_done:-}" == "1" ]] && return
  readonly _cleanup_done=1

  echo; log_info "Stopping containers..."; echo

  docker compose down
}

trap cleanup EXIT INT TERM

max_attempt=5
sleep_between_attempts=1

log_info "Starting containers..."; echo

docker compose up -d; echo

is_service_healthy() {
  local service=$1
  docker inspect "$(docker compose ps -q "$service")" \
    | jq -r '.[0] | "\(.State.Status):\(.State.Health.Status // "")"' \
    | grep -q -e '^running:$' -e '^running:healthy$'
}

wait_for_service() {
  local service=$1
  local attempt=1

  while true; do
    if is_service_healthy "$service"; then
        log_success "Service $service is healthy"
        return 0
    fi

    if (( attempt >= max_attempt )); then
        log_error "Service $service failed healthcheck"
        exit 1
    fi

    log_warn "Service $service not healthy yet (attempt $attempt)"
    sleep "$sleep_between_attempts"
    ((attempt++))
  done
}

for service in $(docker compose ps --services); do
  wait_for_service "$service"
done

echo; log_success "All containers healthy. Press CTRL+C to shutdown..."

cat >/dev/null
