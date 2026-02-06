export DEV_PG_URI=postgres://postgres:password@localhost:5432/postgres?sslmode=disable

.PHONY: run-infra
run-infra:
	@./scripts/run_infra_containers.sh

check-infra:
	@if ! docker compose ps --status running -q | grep -q .; then \
		echo "Dev environment is not running. Hint: make run-infra"; \
		exit 1; \
	fi

.PHONY: run-core
run-core: check-infra
	@go tool air -c .air.toml -- --config=./configs/config.dev.json

.PHONY: test-fast
test-fast:
	@go test -short -count=1 ./...

.PHONY: test
test:
	@go test -count=1 ./...

.PHONY: lint
lint:
	@golangci-lint run

.PHONY: lint-sqlc
lint-sqlc: migrate
	@DATABASE_URI=$(DEV_PG_URI) go tool sqlc \
	vet -f ./internal/repository/query/sqlc.lint.yaml

.PHONY: lint-sqlc-debug
lint-sqlc-debug:
	@SQLCDEBUG=dumpexplain=1 make lint-sqlc

.PHONY: lint-openapi
lint-openapi:
	@npx @redocly/cli@latest --config=./redocly.yaml lint ./api/openapi.yaml

.PHONY: fmt
fmt:
	@golangci-lint fmt

.PHONY: gen-mocks
gen-mocks:
	@go generate ./internal/testkit/generate_mocks.go

.PHONY: gen-server
gen-server:
	@go generate ./internal/transport/rest/api

.PHONY: gen-queries
gen-queries:
	@go generate ./internal/repository/query

.PHONY: gen-schema
gen-schema: migrate
	@PGPASSWORD=password npx pg-mermaid \
		--host localhost \
		--port 5432 \
		--dbname postgres \
		--username postgres \
		--output-path "./internal/infra/postgres/schema.md"

.PHONY: gen-all
gen-all: gen-schema
	@go generate ./...

.PHONY: migrations
migrations:
	@./scripts/create_migration.sh

.PHONY: migrate
migrate: check-infra
	@go tool goose -dir "./internal/infra/postgres/migrations" postgres "$(DEV_PG_URI)" up
