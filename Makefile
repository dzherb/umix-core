.PHONY: run-dev
run-dev:
	@./scripts/run_dev.sh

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
lint-sqlc:
	@./scripts/lint_sqlc.sh

.PHONY: lint-sqlc-debug
lint-sqlc-debug:
	@SQLCDEBUG=dumpexplain=1 ./scripts/lint_sqlc.sh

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
gen-schema:
	@./scripts/schema.sh

.PHONY: gen-all
gen-all: gen-mocks gen-schema
	@go generate ./...

.PHONY: migrations
migrations:
	@./scripts/create_migration.sh