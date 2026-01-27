#!/usr/bin/env bash
set -e
set -u
set -o pipefail

docker-compose up -d

cleanup() {
  docker-compose down
}

# Make sure the containers are cleaned after the run
trap cleanup EXIT INT TERM

# Wait until all the containers are healthy
max_attempt=5
sleep_between_attempts=1
docker compose ps --services | while IFS= read -r service_name; do
    attempt_counter=1
    until \
        docker inspect $(docker-compose ps -q "${service_name}") | jq -r '.[] | [.State.Status, ":", .State.Health.Status] | add' \
        | grep -q -e '^running:$' -e '^running:healthy$'
    do
        sleep ${sleep_between_attempts}
        [[ attempt_counter -ge ${max_attempt} ]] \
        && echo "WARN: Service ${service_name} is still not healthy after #${attempt_counter} attempts." && break 1
        echo "INFO: Service ${service_name} is not (yet) healthy (attempt #${attempt_counter}): Will try again…"
        (( attempt_counter++ ))
    done
    [[ attempt_counter -lt ${max_attempt} ]] \
        && echo "INFO: Service ${service_name} is running healthy." \
        || true
done

# Run the app and hot reload on source code changes
go tool air -c .air.toml -- --config=./configs/config.dev.json
